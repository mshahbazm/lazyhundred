// Background: message routing, on-demand
// injection for "Fill this page" on non-ATS sites.

import { Msg, PageContext, type ScoreFitPageReply, type TailorAttachReply } from '../lib/messaging'
import * as account from '../lib/account'
import * as api from '../lib/api'
import * as cvs from '../lib/account/cvs'
import * as store from '../lib/store'
import { BankAnswer, PendingQuestion, ResumeVariant, cvUsable, toFailureInfo, uid } from '../lib/types'
import { normalizeQuestion, savedQuestion, needsContext } from '../lib/questions'
import { openPanel } from './panel'
import { panelPage } from '../../manifest'
import { sessionRequest, syncSession } from './session'
import { handleBatchMsg, isBatchMsg } from './batch'

// Page scripts cannot subscribe to private session storage. Refresh visible
// overlays on a plan change. Other tabs refresh when they regain focus.
store.onSessionChange('overlayPro', () => {
  void chrome.tabs.query({ active: true }).then((tabs) => {
    for (const tab of tabs) {
      if (tab.id) void chrome.tabs.sendMessage<Msg>(tab.id, { type: 'overlayAccessChanged' }).catch(() => undefined)
    }
  })
})

api.onSessionExpired(syncSession)
chrome.runtime.onStartup.addListener(syncSession)
chrome.runtime.onInstalled.addListener(() => {
  syncSession()
  // An already open dashboard didn't get the new content script.
  void chrome.tabs.query({}).then((tabs) => {
    for (const tab of tabs) {
      if (!tab.id || tab.incognito || !tab.url?.startsWith(api.APP_URL + '/')) continue
      void chrome.scripting.executeScript({ target: { tabId: tab.id }, files: contentScriptFiles() })
        .catch(() => undefined) // closed or navigated meanwhile
    }
  })
  void store.dropLegacyKeys().catch((e) => console.warn('[shortlisted] legacy keys:', e))
  // Unanswered questions used to show as a count on the toolbar icon. They
  // now live on one tab inside Profile, which is the only place that number
  // means anything. Clear any badge a previous version left behind.
  void chrome.action.setBadgeText({ text: '' })
})

// Use the paths emitted by this build, including Firefox's standalone script.
function contentScriptFiles(): string[] {
  return [...new Set(chrome.runtime.getManifest().content_scripts?.flatMap((cs) => cs.js ?? []))]
}

async function injectContentScript(tabId: number): Promise<void> {
  await chrome.scripting.executeScript({
    target: { tabId, allFrames: true },
    files: contentScriptFiles(),
  })
}

chrome.runtime.onMessage.addListener((msg: Msg, sender, sendResponse) => {
  if (msg.type === 'syncSession' || msg.type === 'signIn' || msg.type === 'signOut') {
    const panel = sender.url === chrome.runtime.getURL(panelPage)
    // Firefox supplies the frame URL but no MessageSender.origin.
    const origin = sender.origin ?? (sender.url && new URL(sender.url).origin)
    const dashboard = sender.frameId === 0 && origin === new URL(api.APP_URL).origin && !sender.tab?.incognito
    if (!panel && !(dashboard && msg.type === 'syncSession')) return false
    sessionRequest(msg).then(sendResponse, (err) => sendResponse({ error: toFailureInfo(err) }))
    return true
  }
  // sidePanel.open() only works while the click's user-gesture token is
  // alive, and that token dies at the first await — so panel-opening
  // messages are handled HERE, synchronously, with the sender's window id.
  if (msg.type === 'openProfile' || msg.type === 'openSidePanel') {
    if (msg.type === 'openProfile') void store.set('pendingNav', 'profile')
    const windowId = sender.tab?.windowId
    if (windowId !== undefined) openPanel(windowId)
    sendResponse({ ok: true })
    return false
  }
  // Batch apply (background/batch.ts) needs to know which tab is asking.
  if (isBatchMsg(msg)) {
    handleBatchMsg(msg, sender)
      .then(sendResponse)
      .catch((err) => sendResponse({ error: String(err) }))
    return true
  }
  handle(msg)
    .then(sendResponse)
    // A failure object, so the page and the panel can word it in the person's language.
    .catch((err) => sendResponse({ error: toFailureInfo(err) }))
  return true // async response
})

async function handle(msg: Msg): Promise<unknown> {
  switch (msg.type) {
    case 'profileLanguages':
      return (await account.get('profile')).languages.map((language) => language.langCode)
    case 'overlayAccess':
      // Chrome's message serialization turns Infinity into null.
      return Math.min(await store.proAccessUntil(), Number.MAX_SAFE_INTEGER)

    case 'getFillState': {
      const [profile, answerBank, resumes, settings, proUntil] = await Promise.all([
        account.profileForFill(),
        account.get('answerBank'),
        account.get('resumes'),
        store.get('settings'),
        store.proAccessUntil(),
      ])
      return {
        pro: proUntil > Date.now(),
        profile,
        answerBank,
        settings,
        // A CV still being written (or whose writing failed) can't go with an application yet.
        resumes: resumes.filter(cvUsable).map(({ id, label, fileName, isDefault, tags }) => ({ id, label, fileName, isDefault, tags })),
      }
    }

    case 'getResumeData': {
      const resumes = await account.get('resumes')
      const found = resumes.find((x) => x.id === msg.resumeId)
      // A CV our backend wrote is drawn the first time it goes with an application.
      const r = found && cvUsable(found) ? await cvs.withFile(found) : null
      return r ? { base64: r.dataBase64, fileName: r.fileName } : null
    }

    // A CV uploaded straight from the on-page panel (the form asked for one
    // and the bank was empty). First CV in becomes the default.
    case 'saveResume': {
      const entry: ResumeVariant = {
        id: uid(),
        label: msg.fileName.replace(/\.pdf$/i, ''),
        fileName: msg.fileName,
        tags: [],
        isDefault: false,
        createdAt: Date.now(),
        source: 'uploaded',
        dataBase64: msg.base64,
      }
      const saved = await account.add('resumes', (resumes) => ({ ...entry, isDefault: resumes.length === 0 }))
      const list = await account.get('resumes')
      // Our backend reads it into the profile: follow that, so the profile here catches up.
      void account.awaitReading(saved.id).catch((e) => console.warn('[shortlisted] CV reading:', e))
      return {
        id: saved.id,
        resumes: list.map(({ id, label, fileName, isDefault, tags }) => ({ id, label, fileName, isDefault, tags })),
      }
    }

    // "Tailor a new CV for this job" from the on-page panel and the job
    // screen: our backend writes it from the page's job text, it is drawn in
    // the chosen design and saved to the CV list (NOT as default); the id
    // comes back so the panel can attach it.
    case 'tailorAttach': {
      try {
        const saved = await cvs.tailor({ jobText: msg.jobText, templateId: msg.templateId, note: msg.note })
        return { id: saved.id, label: saved.label } satisfies TailorAttachReply
      } catch (e) {
        return { error: toFailureInfo(e) } satisfies TailorAttachReply
      }
    }

    case 'saveAnswer': {
      const norm = normalizeQuestion(msg.questionRaw)
      await account.update('answerBank', (bank) => {
        const existing = bank.find((a) => {
          const raw = savedQuestion(a)
          return raw !== undefined && normalizeQuestion(raw) === norm &&
            (!needsContext(msg.questionRaw) || a.answeredForJobUrl === msg.jobUrl)
        })
        if (existing) {
          if (existing.answer !== msg.answer) existing.polished = undefined // stale polish dies with the old answer
          existing.answeredForJobUrl = msg.jobUrl
          existing.exactQuestion = msg.questionRaw
          existing.questionNorm = norm
          existing.answer = msg.answer
          existing.answerType = msg.answerType
          if (!existing.questionRaw.includes(msg.questionRaw)) existing.questionRaw.push(msg.questionRaw)
          existing.timesUsed += 1
          existing.lastUsedAt = Date.now()
          if (!existing.sourceJobUrls.includes(msg.jobUrl)) existing.sourceJobUrls.push(msg.jobUrl)
          return [...bank]
        }
        const fresh: BankAnswer = {
          id: uid(),
          questionNorm: norm,
          exactQuestion: msg.questionRaw,
          answeredForJobUrl: msg.jobUrl,
          questionRaw: [msg.questionRaw],
          answer: msg.answer,
          answerType: msg.answerType,
          timesUsed: 1,
          lastUsedAt: Date.now(),
          sourceJobUrls: [msg.jobUrl],
        }
        return [...bank, fresh]
      })
      // Our backend polishes free-text answers after the save (answers.polished).
      return { ok: true }
    }

    case 'markAnswerUsed': {
      await account.update('answerBank', (bank) =>
        bank.map((a) =>
          a.id === msg.answerId
            ? {
                ...a,
                timesUsed: a.timesUsed + 1,
                lastUsedAt: Date.now(),
                sourceJobUrls: a.sourceJobUrls.includes(msg.jobUrl) ? a.sourceJobUrls : [...a.sourceJobUrls, msg.jobUrl],
              }
            : a,
        ),
      )
      return { ok: true }
    }

    case 'capturePending': {
      await account.update('pendingQuestions', (pending) => {
        const next = [...pending]
        for (const q of msg.questions) {
          const norm = normalizeQuestion(q.questionRaw)
          const dupe = next.some((p) => normalizeQuestion(p.questionRaw) === norm &&
            (!needsContext(q.questionRaw) || sameJob(p.jobUrl, q.jobUrl)))
          if (!dupe) next.push({ ...q, id: uid(), capturedAt: Date.now() } satisfies PendingQuestion)
        }
        return next
      })
      return { ok: true }
    }

    case 'resolvePending': {
      const norm = normalizeQuestion(msg.questionRaw)
      await account.update('pendingQuestions', (pending) =>
        pending.filter((p) => normalizeQuestion(p.questionRaw) !== norm ||
          (needsContext(msg.questionRaw) && !sameJob(p.jobUrl, msg.jobUrl))),
      )
      return { ok: true }
    }

    case 'recordApplication': {
      await account.update('applications', (apps) => {
        // One record per job URL; re-clicking submit updates the timestamp.
        const existing = apps.find((a) => a.jobUrl === msg.record.jobUrl)
        if (existing) {
          existing.appliedAt = Date.now()
          // A different CV on a re-submit is the one that counts.
          if (msg.record.resumeId) existing.resumeId = msg.record.resumeId
          return [...apps]
        }
        return [...apps, { ...msg.record, id: uid(), appliedAt: Date.now(), status: 'applied' as const }]
      })
      return { ok: true }
    }

    // 'openSidePanel' / 'openProfile' are handled synchronously in the
    // onMessage listener above — sidePanel.open() must run before any await.

    // The on-page "How do I fit?": scored by our API (content scripts can't
    // call it), stored on the account, so the side panel and the dashboard
    // show the same fit. Our AI rates it on the queue; lib/api follows the
    // rating and answers once it is done.
    case 'scoreFitPage': {
      try {
        const fit = await api.scorePageFit({ url: msg.jobUrl, text: msg.jobText, depth: 'quick' })
        return { fit } satisfies ScoreFitPageReply
      } catch (e) {
        return { error: toFailureInfo(e) } satisfies ScoreFitPageReply
      }
    }

    // Failures come back as codes, not sentences — the side panel owns the
    // wording so it can be shown in the user's language.
    case 'fillCurrentTab': {
      const [tab] = await chrome.tabs.query({ active: true, currentWindow: true })
      if (!tab?.id || !tab.url) return { errorCode: 'noTab' }
      if (/^(chrome|edge|about|chrome-extension|moz-extension|devtools|view-source):/.test(tab.url)) {
        return { errorCode: 'cannotFill' }
      }
      try {
        await injectContentScript(tab.id)
      } catch (e) {
        console.error('[shortlisted] inject failed:', e)
        return { errorCode: 'cannotFill' }
      }
      // Injecting is not enough: the script guards against double-loading, so
      // on a page where it was already running the injection is a no-op. The
      // message is what actually opens the panel and starts the fill, and only
      // frames holding a form answer it.
      try {
        const res = await chrome.tabs.sendMessage<Msg, { handled?: boolean }>(tab.id, { type: 'triggerFill' })
        return res?.handled ? { ok: true } : { errorCode: 'noForm' }
      } catch {
        // No frame answered: nothing on this page holds a form.
        return { errorCode: 'noForm' }
      }
    }

    // Read-only sibling of fillCurrentTab, for Home's context slot. It
    // deliberately does NOT inject the content script: asking what is on a page
    // must never be the thing that puts us on it. No content script means no
    // answer, which Home reads as "nothing to offer here" — the right default.
    case 'pageContext': {
      const [tab] = await chrome.tabs.query({ active: true, currentWindow: true })
      if (!tab?.id || !tab.url) return null
      if (/^(chrome|edge|about|chrome-extension|moz-extension|devtools|view-source):/.test(tab.url)) return null
      try {
        return await chrome.tabs.sendMessage<Msg, PageContext>(tab.id, { type: 'getPageContext' })
      } catch {
        return null
      }
    }

    // Our AI's answers for a page's form: content scripts can't call our API (page CORS).
    case 'answerPage': {
      try {
        return await api.answerPage(msg.input)
      } catch (e) {
        return { error: toFailureInfo(e) }
      }
    }
  }
}

function sameJob(a: string, b: string): boolean {
  try {
    const ua = new URL(a)
    const ub = new URL(b)
    return ua.hostname === ub.hostname && ua.pathname.replace(/\/$/, '') === ub.pathname.replace(/\/$/, '')
  } catch {
    return a === b
  }
}
