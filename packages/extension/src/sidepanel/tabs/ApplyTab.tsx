// Apply: applications queued from a job or through MCP, and
// the batch run that opens them one by one, already filled. The person checks
// each and presses the site's own submit; the run notices and moves on.
//
// Sections: Ready · Needs you · Sent today · Skipped. While a run is going (or
// paused), its progress sits on top with Pause / Resume / Stop.

import { useApplicationTools } from './ApplicationTools'
import { useState } from 'react'
import type { PreparedSummary } from '@lazyhundred/shared'
import { useStore } from '../hooks'
import { useQueue } from '../live'
import { useContent } from '../../i18n'
import * as api from '../../lib/api'
import { legalLinks } from '../../lib/legal'
import { sendMsg } from '../../lib/messaging'
import { APPLY_BATCH_MAX, type ApplyBatchState } from '../../lib/types'
import { Bar, Body, Button, Card, GroupTitle, Lede, Pill, RemoveButton, Row, Rows, TopBar } from '../ui'
import { Mascot } from '../Mascot'
import { ArrowRight, ClipboardCheck, MousePointerClick } from 'lucide-react'
import { Spinner } from '../wizard/shell'
import { showToast } from '../toast'

const isToday = (iso: string) => new Date(iso).toDateString() === new Date().toDateString()

export function ApplyTab({ onBrowseJobs, onGoProfile }: { onBrowseJobs: () => void; onGoProfile: () => void }) {
  const tools = useApplicationTools(onGoProfile)
  const t = useContent('apply')
  const legal = useContent('overlay')
  const [batch] = useStore('applyBatch')
  // Fresh on open, every 15 s while the panel is visible, on focus, and whenever the run moves.
  const queue = useQueue(true)
  const items = queue.items ?? []
  const state: 'loading' | 'ready' | 'error' = queue.items ? 'ready' : queue.failed && !queue.loading ? 'error' : 'loading'
  const [busy, setBusy] = useState(false)

  const byQueue = (a: PreparedSummary, b: PreparedSummary) => (a.queuedAt ?? '').localeCompare(b.queuedAt ?? '')
  const ready = items.filter((i) => i.status === 'ready' || i.status === 'applying').sort(byQueue)
  const needsYou = items.filter((i) => i.status === 'needs_you')
  const sent = items.filter((i) => i.status === 'submitted' && isToday(i.updatedAt))
  const skipped = items.filter((i) => i.status === 'skipped' || i.status === 'failed')
  const startable = ready.filter((i) => i.status === 'ready').slice(0, APPLY_BATCH_MAX)

  const start = async () => {
    setBusy(true)
    try {
      const win = await chrome.windows.getCurrent()
      const res = await sendMsg<{ ok?: true; error?: string }>({
        type: 'batchStart',
        ids: startable.map((i) => i.id),
        windowId: win.id ?? chrome.windows.WINDOW_ID_CURRENT,
      })
      if (res?.error) showToast(runError(t, res.error))
    } catch {
      showToast(t.failed)
    } finally {
      setBusy(false)
    }
  }

  const remove = async (id: string) => {
    queue.update((v) => v.filter((i) => i.id !== id))
    await api.removeQueued(id).catch(() => showToast(t.failed))
    queue.reload()
  }

  const queueAgain = async (item: PreparedSummary) => {
    try {
      const [res] = await api.queueJobs([item.jobId])
      showToast(res && !res.ok ? t.refusals[res.reason] : t.queuedAgain)
    } catch {
      showToast(t.failed)
    }
    queue.reload()
  }

  if (tools.detail) return tools.detail
  const nothing = state === 'ready' && !batch && !ready.length && !needsYou.length

  return (
    <>
      <TopBar title={t.title} right={tools.history} />
      <Body>
        {!batch && tools.current}
        {!batch && (tools.current || startable.length > 0) && (
          <div className="flex flex-wrap items-center justify-center gap-x-2 text-xs text-muted">
            <a href={legalLinks.privacyPolicy} target="_blank" rel="noreferrer" className="hover:underline">{legal.privacyPolicy}</a>
            <span aria-hidden="true">·</span>
            <a href={legalLinks.termsOfUse} target="_blank" rel="noreferrer" className="hover:underline">{legal.termsOfUse}</a>
          </div>
        )}
        {batch && <RunCard batch={batch} />}

        {!batch && startable.length > 0 && (
          <div className="flex flex-col gap-2">
            <Lede>{t.startHint}</Lede>
            <Button size="lg" disabled={busy} onClick={() => void start()}>
              {busy ? t.starting : t.start(startable.length)}
            </Button>
          </div>
        )}

        {state === 'loading' && (
          <p className="m-0 text-[13px] text-muted">
            <Spinner />
            {t.loading}
          </p>
        )}
        {state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p className="m-0 text-[13px] text-muted">{t.error}</p>
            <Button variant="ghost" size="sm" onClick={queue.reload}>
              {t.retry}
            </Button>
          </div>
        )}

        {nothing && <EmptyQueue onBrowseJobs={onBrowseJobs} />}

        {state === 'ready' && ready.length > 0 && (
          <Section title={t.ready}>
            {ready.map((i) => (
              <Row
                key={i.id}
                title={i.title ?? t.untitled}
                sub={i.company ?? undefined}
                right={
                  <>
                    {i.gaps > 0 && <Pill tone="amber">{t.gaps(i.gaps)}</Pill>}
                    {i.status === 'ready' && !batch && <RemoveButton label={t.remove} onClick={() => void remove(i.id)} />}
                  </>
                }
              />
            ))}
          </Section>
        )}

        {state === 'ready' && needsYou.length > 0 && (
          <Section title={t.needsYou}>
            {needsYou.map((i) => (
              <div key={i.id} className="flex flex-col gap-1.5 border-b border-line bg-bg px-3 py-[11px] last:border-b-0">
                <span className="truncate text-[13.5px] font-semibold">{i.title ?? t.untitled}</span>
                <span className="truncate text-[11.5px] text-muted">
                  {[i.company, i.reason ? t.reasons[i.reason] : null].filter(Boolean).join(' · ')}
                </span>
                <div className="flex gap-1.5">
                  <Button variant="ghost" size="sm" onClick={() => void chrome.tabs.create({ url: i.url })}>
                    {t.open}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => void queueAgain(i)}>
                    {t.queueAgain}
                  </Button>
                  <RemoveButton className="ml-auto" label={t.remove} onClick={() => void remove(i.id)} />
                </div>
              </div>
            ))}
          </Section>
        )}

        {state === 'ready' && sent.length > 0 && (
          <Section title={t.doneToday}>
            {sent.map((i) => (
              <Row key={i.id} title={i.title ?? t.untitled} sub={i.company ?? undefined} />
            ))}
          </Section>
        )}

        {state === 'ready' && skipped.length > 0 && (
          <Section title={t.skipped}>
            {skipped.map((i) => (
              <Row
                key={i.id}
                title={i.title ?? t.untitled}
                sub={[i.company, i.reason ? t.reasons[i.reason] : null].filter(Boolean).join(' · ') || undefined}
                right={<RemoveButton label={t.remove} onClick={() => void remove(i.id)} />}
              />
            ))}
          </Section>
        )}
      </Body>
    </>
  )
}

function EmptyQueue({ onBrowseJobs }: { onBrowseJobs: () => void }) {
  const t = useContent('apply')
  return (
    <section className="mt-6 shrink-0 rounded-2xl border border-accent/15 bg-linear-to-b from-accent-soft to-bg to-65% px-4 pb-4 min-[400px]:px-6 min-[400px]:pb-6">
      <Mascot className="mx-auto -mt-10 block size-20" />
      <h2 className="text-center text-xl font-semibold tracking-tight">{t.intro}</h2>
      <div className="my-5 space-y-4 text-sm leading-relaxed text-muted">
        <p className="flex gap-3"><MousePointerClick aria-hidden className="mt-1 size-5 shrink-0 text-accent" />{t.chooseJob}</p>
        <p className="flex gap-3"><ClipboardCheck aria-hidden className="mt-1 size-5 shrink-0 text-accent" />{t.review}</p>
      </div>
      <Button wide onClick={onBrowseJobs}>{t.browseJobs}<ArrowRight aria-hidden size={16} /></Button>
    </section>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <GroupTitle>{title}</GroupTitle>
      <Rows>{children}</Rows>
    </div>
  )
}

/** The run in progress: where it is, and Pause / Resume / Stop. */
function RunCard({ batch }: { batch: ApplyBatchState }) {
  const t = useContent('apply')
  const position = Math.min(batch.index + 1, batch.ids.length)
  const total = batch.ids.length
  const sentCount = Object.values(batch.results).filter((r) => r === 'submitted').length
  const send = (type: 'batchPause' | 'batchResume' | 'batchStop') =>
    void sendMsg<{ error?: string }>({ type }).then(
      (res) => res?.error && showToast(runError(t, res.error)),
      () => showToast(t.failed),
    )
  const confirm = (itemId: string, sent: boolean) =>
    void sendMsg<{ error?: string }>({ type: 'batchConfirmSent', itemId, sent }).then(
      (res) => res?.error && showToast(t.failed),
      () => showToast(t.failed),
    )

  return (
    <Card pad="md">
      <div className="flex items-baseline gap-2">
        <span className="text-[14px] font-semibold">
          {batch.paused ? t.continueRun(position, total) : t.running(position, total)}
        </span>
        <span className="ml-auto text-[11.5px] text-muted tabular-nums">{t.sentSoFar(sentCount)}</span>
      </div>
      <Bar percent={(Object.keys(batch.results).length / Math.max(total, 1)) * 100} />
      {batch.paused && batch.pauseReason && !batch.unsure && <Lede>{t.pausedBy[batch.pauseReason]}</Lede>}
      {batch.unsure ? (
        // The apply tab closed right after submit: only the person knows whether it went.
        <div className="flex flex-col gap-2">
          <Lede>{t.didItSend}</Lede>
          <div className="flex flex-wrap gap-1.5">
            <Button size="sm" onClick={() => confirm(batch.unsure!, true)}>
              {t.yesSent}
            </Button>
            <Button variant="ghost" size="sm" onClick={() => confirm(batch.unsure!, false)}>
              {t.notSent}
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex gap-1.5">
          {batch.paused ? (
            <Button size="sm" onClick={() => send('batchResume')}>
              {t.resume}
            </Button>
          ) : (
            <Button variant="ghost" size="sm" onClick={() => send('batchPause')}>
              {t.pause}
            </Button>
          )}
          <Button variant="ghost" size="sm" onClick={() => send('batchStop')}>
            {t.stop}
          </Button>
        </div>
      )}
    </Card>
  )
}

/** A run's Start / Stop / Resume refused: say why, in words. */
function runError(t: { failed: string; cantStop: string; answerFirst: string }, code: string): string {
  if (code === 'NOT_SAVED') return t.cantStop
  if (code === 'UNSURE') return t.answerFirst
  return t.failed
}
