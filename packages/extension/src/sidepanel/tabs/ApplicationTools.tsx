// On the Apply tab, keep the current page and application history separate
// from queue processing. Nothing here submits a form.
import { useEffect, useState } from 'react'
import { useAccount } from '../hooks'
import { usePlan } from '../live'
import { useContent } from '../../i18n'
import { FitPanel } from './FitPanel'
import { cn } from '../../lib/cn'
import { Body, Button, Card, ScreenHead, useStack } from '../ui'
import { PageContext, sendMsg } from '../../lib/messaging'
import * as account from '../../lib/account'
import * as api from '../../lib/api'
import type { RatedFit } from '@lazyhundred/shared'
import { ApplicationRecord, base64ToBytes, profileStarted } from '../../lib/types'
import { showToast } from '../toast'
type FillErrorCode = 'noTab' | 'cannotFill' | 'noForm'
const FILL_ERRORS = { noTab: 'fillNoTab', cannotFill: 'fillCannotFill', noForm: 'fillNoForm' } as const

/** What the panel knows about the tab in front of the user. `null` means no
 *  content script answered — a chrome:// or otherwise restricted page.
 *
 *  Keeping this current is harder than it looks, because there are three ways
 *  the answer can change and only one of them is a page load:
 *
 *    - a full navigation      -> tabs.onUpdated, status 'complete'
 *    - a client-side route    -> tabs.onUpdated, changeInfo.url, NO status
 *    - a form appearing in    -> no event of any kind exists for this
 *      place (modal, wizard
 *      step, lazy render)
 *
 *  Hence listeners for the first two and a gentle poll for the third. The poll
 *  is cheap: the content script caches its scoring per (url, field count), so
 *  a tick on an unchanged page is a message round trip and nothing else. */
const POLL_MS = 1500

/** Whether two readings would render identically. The poll runs on a timer, so
 *  without this every tick would hand React a fresh object and re-render Apply
 *  a couple of times a second for no reason. Returning the previous value from
 *  the setter makes React bail out instead. */
function samePage(a: PageContext | null, b: PageContext | null): boolean {
  if (a === b) return true
  if (!a || !b) return false
  return (
    a.url === b.url &&
    a.title === b.title &&
    a.hasFields === b.hasFields &&
    a.bubbleOpen === b.bubbleOpen &&
    a.isJobPage === b.isJobPage &&
    a.knownAts === b.knownAts &&
    a.fieldCount === b.fieldCount
  )
}

function usePageContext(): { page: PageContext | null; refresh: () => void } {
  const [ctx, setCtx] = useState<PageContext | null>(null)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    let alive = true
    let retry: ReturnType<typeof setTimeout> | undefined

    // The content script registers its listener at document_idle, so a read
    // fired the moment a tab reports 'complete' can land before anything is
    // listening. Treat an early miss as "not ready yet" and try again briefly
    // before concluding the page has nothing for us.
    const read = (attempt = 0) => {
      void sendMsg<PageContext | null>({ type: 'pageContext' })
        .then((c) => {
          if (!alive) return
          if (c) return setCtx((prev) => (samePage(prev, c) ? prev : c))
          if (attempt < 3) retry = setTimeout(() => read(attempt + 1), 200 * (attempt + 1))
          else setCtx(null)
        })
        .catch(() => {
          if (!alive) return
          if (attempt < 3) retry = setTimeout(() => read(attempt + 1), 200 * (attempt + 1))
          else setCtx(null)
        })
    }

    read()

    const onActivated = () => read()
    // `url` without `status` is a client-side route change — the case that
    // used to go completely unnoticed. Only the active tab matters.
    const onUpdated = (tabId: number, change: chrome.tabs.TabChangeInfo) => {
      if (change.status !== 'complete' && !change.url) return
      void chrome.tabs.query({ active: true, currentWindow: true }).then(([tab]) => {
        if (alive && tab?.id === tabId) read()
      })
    }
    chrome.tabs.onActivated.addListener(onActivated)
    chrome.tabs.onUpdated.addListener(onUpdated)

    // Catches everything the events cannot see. No retries on a poll tick: a
    // miss here just means we look again shortly anyway.
    const poll = setInterval(() => {
      if (document.visibilityState === 'visible') read(3)
    }, POLL_MS)

    return () => {
      alive = false
      clearTimeout(retry)
      clearInterval(poll)
      chrome.tabs.onActivated.removeListener(onActivated)
      chrome.tabs.onUpdated.removeListener(onUpdated)
    }
  }, [tick])

  return { page: ctx, refresh: () => setTick((n) => n + 1) }
}


export function useApplicationTools(onGoProfile: () => void) {
  const t = useContent('home')
  const nav = useStack()
  const [apps] = useAccount('applications')
  const [profile] = useAccount('profile')
  const [resumes] = useAccount('resumes')
  const { page, refresh: refreshPage } = usePageContext()
  const { plan } = usePlan()
  const [notice, setNotice] = useState('')
  const [fit, setFit] = useState<RatedFit | null>(null)

  const fillCurrent = async () => {
    setNotice('')
    const res = await sendMsg<{ ok?: boolean; errorCode?: FillErrorCode }>({ type: 'fillCurrentTab' })
    setNotice(res?.errorCode ? t[FILL_ERRORS[res.errorCode]] : t.lookForPanel)
    // The fill mounted the on-page bubble, so this card's answer just
    // changed — re-read rather than leaving a stale offer on screen.
    refreshPage()
  }

  const saveCurrentJob = () => {
    if (!page) return
    // Saved jobs live in the API: saving the same page twice is one entry.
    void api
      .markJob({ url: page.url, title: page.title || undefined, company: page.company || undefined, status: 'saved' })
      .then(() => showToast(t.addedJobs(1)))
      .catch(() => showToast(t.saveFailed))
  }


  const current = profileStarted(profile) && page && (
    <>
      <ContextSlot page={page} t={t} onFill={fillCurrent} onFit={plan?.limits.dailyFits ? () => nav.push('fit') : undefined} onSave={saveCurrentJob} />
      {notice && <p className="my-1 text-[13px] text-muted">{notice}</p>}
      {page && !page.hasFields && !page.bubbleOpen && (
        <Button className="self-start" variant="link" onClick={fillCurrent}>{t.fillAnyway}</Button>
      )}
    </>
  )
  const history = apps.length > 0 && (
    <Button variant="link" onClick={() => nav.push('applied')}>{t.seeAllApplied(apps.length)}</Button>
  )
  let detail = null
  if (nav.screen === 'applied') {
    detail = (
      <>
        <ScreenHead title={t.appliedTitle(apps.length)} onBack={nav.back} backLabel={t.back} />
        <Body screen={nav.screen}>
          {apps.length === 0 && <div className="px-3 py-[26px] text-center text-[13px] text-faint">{t.appliedEmpty}</div>}
          {apps.length > 0 && (
            <>
              {/* We filled the form, so we know it was sent. We have no inbox
                  access, so everything past that is the user's to mark. */}
              <div className="rounded-[9px] bg-hover px-3 py-[11px] text-[12.5px] leading-[1.55] text-muted">
                <b>{t.noInbox}</b> {t.noInboxBody}
              </div>
              <div className="flex flex-col gap-2.5">
                {[...apps]
                  .sort((a, b) => b.appliedAt - a.appliedAt)
                  .map((a) => (
                    <AppliedCard key={a.id} app={a} resumes={resumes} t={t} />
                  ))}
              </div>
            </>
          )}
        </Body>
      </>
    )
  }

  if (nav.screen === 'fit' && plan?.limits.dailyFits) {
    detail = (
      <>
        <ScreenHead title={t.yourFit} onBack={nav.back} backLabel={t.back} />
        <Body screen={nav.screen}>
          <FitPanel
            t={t}
            result={fit}
            onResult={setFit}
            disabled={profile.work.length === 0}
            // The job pasted while on this tab: scored as this page's job (a job
            // we list is scored from our copy of it, as everywhere else).
            run={(text) => api.scorePageFit({ url: page && /^https?:/.test(page.url) ? page.url : undefined, text, depth: 'full' })}
            onUpdateProfile={onGoProfile}
            work={profile.work.map((w) => ({ id: w.id, title: w.title, company: w.company }))}
            addEvidence={async (gap, said, where) => void (await account.addEvidence({ gap, said, where }))}
            onSaveJob={saveCurrentJob}
          />
        </Body>
      </>
    )
  }

  return { current, history, detail }
}

/* ---------- context slot ---------- */

/** Four states. The bubble case is the important one: if the on-page panel is
 *  already offering to fill, repeating that offer here is just noise. */
function ContextSlot({
  page,
  t,
  onFill,
  onFit,
  onSave,
}: {
  page: PageContext | null
  t: ReturnType<typeof useContent<'home'>>
  onFill: () => void
  onFit?: () => void
  onSave: () => void
}) {
  // A restricted page (chrome://, extension pages). No slot at all, so the paid
  // actions move up the screen instead of sitting under an empty banner.
  if (!page) return null

  // Two independent questions, and the answers do not imply each other:
  //   is this a job?     -> the detector scored it, or the URL is a known ATS
  //   are there fields?  -> weak on its own; a webmail search box is a field
  // Four combinations, four different things worth saying.
  const isJob = page.isJobPage || page.knownAts

  // The bubble is up: stand back, name the job, offer a way in.
  if (page.bubbleOpen) {
    return (
      <div className="flex flex-col gap-[3px] rounded-xl border border-accent/15 bg-wash p-3.5">
        <div className="mb-[5px] flex items-center gap-[7px] text-xs font-medium text-accent-dark"><span className="size-[7px] shrink-0 rounded-full bg-current motion-safe:animate-[pulse_2.4s_ease-in-out_infinite]" /> {t.onThisPage}</div>
        <div className="text-base leading-[1.25] font-[650] tracking-[-0.01em]">{page.title}</div>
        <div className="mb-[11px] text-[12.5px] text-muted">{page.company}{page.ats ? ` · ${page.ats}` : ''}</div>
        <div className="-mt-[5px] text-[12.5px] leading-normal text-muted">
          {t.bubbleOpenNote} <Button variant="link" onClick={onFill}>{t.bringItHere}</Button>
        </div>
      </div>
    )
  }

  // A job AND something to fill: an application form. The only case where we
  // assert it, and the only case where the page title is a job title.
  if (isJob && page.hasFields) {
    return (
      <div className="flex flex-col gap-[3px] rounded-xl border border-line bg-gradient-to-b from-accent-soft to-bg p-3.5">
        <div className="mb-[5px] flex items-center gap-[7px] text-xs font-medium text-accent-dark"><span className="size-[7px] shrink-0 rounded-full bg-current motion-safe:animate-[pulse_2.4s_ease-in-out_infinite]" /> {t.formOnThisTab}</div>
        <div className="text-base leading-[1.25] font-[650] tracking-[-0.01em]">{page.title}</div>
        <div className="mb-[11px] text-[12.5px] text-muted">
          {page.company}{page.ats ? ` · ${page.ats}` : ''} · {t.fieldCount(page.fieldCount)}
        </div>
        <Button size="lg" onClick={onFill}>{t.fillThisApplication}</Button>
        <div className="mt-[7px] text-center text-[11.5px] text-faint">{t.fillFoot}</div>
      </div>
    )
  }

  // A job with the apply form somewhere else — a description page. Nothing to
  // fill, so the two useful moves are saving it and scoring it.
  if (isJob) {
    return (
      <div className="flex flex-col gap-[3px] rounded-xl border border-line bg-gradient-to-b from-accent-soft to-bg p-3.5">
        <div className="mb-[5px] flex items-center gap-[7px] text-xs font-medium text-accent-dark">{t.jobOnThisPage}</div>
        <div className="text-base leading-[1.25] font-[650] tracking-[-0.01em]">{page.title}</div>
        <div className="mb-[11px] text-[12.5px] text-muted">{page.company}</div>
        <div className="mb-[11px] text-[12.5px] leading-normal text-muted">{t.noFormHere}</div>
        <div className="grid auto-cols-fr grid-flow-col gap-2">
          <Button variant={onFit ? 'ghost' : 'primary'} onClick={onSave}>{t.saveToList}</Button>
          {onFit && <Button onClick={onFit}>{t.checkMyFit}</Button>}
        </div>
      </div>
    )
  }

  // Fields, but nothing saying they belong to an application. Ask rather than
  // announce, and do not dress the page title up as a job title. The offer
  // still stands — quietly, and phrased as the guess it is.
  if (page.hasFields) {
    return (
      <div className="flex flex-col gap-[3px] rounded-xl border border-line bg-bg p-3.5">
        {/* The uncertainty belongs in the headline, not in the button. We are
            unsure whether this is an application; we are not unsure about our
            ability to fill it once the user says it is. */}
        <div className="text-base leading-[1.25] font-[650] tracking-[-0.01em]">{t.applyingHere}</div>
        <div className="mb-[11px] text-[12.5px] text-muted">{hostOf(page.url)} · {t.fieldCount(page.fieldCount)}</div>
        <div className="mb-[11px] text-[12.5px] leading-normal text-muted">{t.notRecognised}</div>
        <Button size="lg" onClick={onFill}>{t.fillThisPage}</Button>
        <div className="mt-[7px] text-center text-[11.5px] text-faint">{t.fillFoot}</div>
      </div>
    )
  }

  return null
}

/* ---------- pieces ---------- */

function AppliedCard({
  app,
  resumes,
  t,
}: {
  app: ApplicationRecord
  resumes: { id: string; label: string; dataBase64: string }[]
  t: ReturnType<typeof useContent<'home'>>
}) {
  const cv = app.resumeId ? resumes.find((r) => r.id === app.resumeId) : undefined
  const openPdf = () => {
    if (!cv) return
    const blob = new Blob([base64ToBytes(cv.dataBase64) as BlobPart], { type: 'application/pdf' })
    window.open(URL.createObjectURL(blob), '_blank')
  }
  const set = (status: ApplicationRecord['status']) =>
    void account.update('applications', (list) => list.map((x) => (x.id === app.id ? { ...x, status } : x)))

  const options: [ApplicationRecord['status'], string][] = [
    ['applied', t.statusApplied],
    ['interviewing', t.statusInterviewing],
    ['offer', t.statusOffer],
    ['rejected', t.statusRejected],
  ]

  return (
    <Card className="gap-1">
      <div className="text-[13.5px] font-[650]">{app.title || app.company}</div>
      <div className="mb-1.5 text-[11.5px] text-muted">
        {app.company} · {new Date(app.appliedAt).toLocaleDateString()}
        {cv && <> · <Button variant="link" onClick={openPdf}>{t.cvSent}</Button></>}
      </div>
      <div className="flex flex-wrap gap-[5px]">
        {options.map(([value, label]) => (
          <button key={value} className={cn('cursor-pointer rounded-full border px-2.5 py-[5px] text-[11.5px] font-semibold', app.status === value ? 'border-primary bg-primary text-primary-fg' : 'border-line bg-transparent text-muted hover:bg-hover')} onClick={() => set(value)}>
            {label}
          </button>
        ))}
      </div>
    </Card>
  )
}


/** Bare hostname. Used where we know which site we're on but have no
 *  business claiming to know what the page is. */
function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, '')
  } catch {
    return url
  }
}
