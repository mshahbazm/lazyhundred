import { useState } from 'react'
import type { JobDetail, RatedFit } from '@lazyhundred/shared'
import { fitSteps } from '@lazyhundred/shared/fit'
import type { tMerged } from '../../i18n/content'
import { failureText } from '../../i18n/failure'
import { cn } from '../../lib/cn'
import { fitLabel } from '../../lib/fitBands'
import { Button, Textarea } from '../ui'

export type WorkChoice = { id: string; title: string; company: string }

/** "I have this": the person says what they did about a gap, and the backend adds it to their profile. */
function AddGap({ t, gap, work, add }: { t: tMerged<'home'>; gap: string; work: WorkChoice[]; add: (gap: string, said: string, where: string) => Promise<void> }) {
  const [open, setOpen] = useState(false)
  const [done, setDone] = useState(false)
  const [said, setSaid] = useState('')
  const [where, setWhere] = useState('auto')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  if (done) return <p className="text-[13px] font-medium text-accent">{t.evidenceAdded}</p>
  if (!open) return <Button variant="link" className="text-left text-blue-600 underline underline-offset-2 hover:text-blue-700" onClick={() => setOpen(true)}>{t.haveThis}</Button>
  return (
    <div className="mt-2 space-y-2 rounded-xl border border-line p-3 text-ink">
      <p className="text-[13px] font-medium">{t.sayLabel}</p>
      <Textarea rows={3} maxLength={1200} value={said} disabled={busy} placeholder={t.sayPlaceholder} onChange={(e) => setSaid(e.target.value)} />
      <label className="flex flex-wrap items-center gap-2 text-xs text-muted">
        {t.addTo}
        <select className="max-w-full rounded-lg border border-line bg-bg px-2 py-1 text-[13px] text-ink" value={where} disabled={busy} onChange={(e) => setWhere(e.target.value)}>
          <option value="auto">{t.chooseForMe}</option>
          {work.map((w) => <option key={w.id} value={w.id}>{[w.title, w.company].filter(Boolean).join(' · ')}</option>)}
          <option value="general">{t.noJob}</option>
        </select>
      </label>
      <p className="text-xs text-muted">{t.truthNote}</p>
      {err && <p className="text-[13px] text-bad">{err}</p>}
      <div className="grid grid-cols-2 gap-2">
        <Button disabled={busy || !said.trim()} onClick={() => {
          setErr('')
          setBusy(true)
          add(gap, said, where).then(() => setDone(true)).catch((e) => setErr(failureText(t, e))).finally(() => setBusy(false))
        }}>{busy ? t.adding : t.addToProfile}</Button>
        <Button variant="ghost" disabled={busy} onClick={() => setOpen(false)}>{t.cancel}</Button>
      </div>
    </div>
  )
}

/** Shared by the current application and the selected directory job. */
export function FitPanel({
  t,
  result,
  job,
  onResult,
  disabled,
  run,
  onUpdateProfile,
  onSaveJob,
  work = [],
  addEvidence,
}: {
  t: tMerged<'home'>
  result: RatedFit | null
  job?: Pick<JobDetail, 'title' | 'employer'>
  onResult: (r: RatedFit | null) => void
  disabled: boolean
  /** Scores the job (by our API): pasted text, or nothing when the job is already known. */
  run: (jobText: string) => Promise<RatedFit>
  onUpdateProfile: () => void
  onSaveJob: () => void
  /** The person's experiences, to choose where an added bullet goes. */
  work?: WorkChoice[]
  /** Adds what the person said about a gap to their profile (Pro, by our API). */
  addEvidence?: (gap: string, said: string, where: string) => Promise<void>
}) {
  const [changed, setChanged] = useState(false)
  const [jobText, setJobText] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  if (result) {
    return (
      <>
        <div className="divide-y divide-line font-fit text-fit-ink wrap-anywhere">
          <div className="pb-5 text-center">
            {job && (
              <h2 className="mb-3 text-[15px] font-semibold tracking-tight">
                {job.title} <span className="font-normal text-fit-body">· {job.employer.name}</span>
              </h2>
            )}
            <div role="status">
              <p className="text-[64px] leading-none font-medium tracking-[-0.065em]">
                {result.score}<span className="text-[0.46em] font-normal tracking-[-0.055em] text-fit-body">{t.fitOutOf}</span>
              </p>
              <div aria-hidden="true" className="mx-auto my-2 flex w-28 gap-0.5">
                {fitSteps.map((step) => (
                  <span key={step} className={cn('h-1 flex-1 rounded-xs', step <= result.score ? 'bg-accent' : 'bg-fit-track')} />
                ))}
              </div>
              <p className="text-[17px] font-medium tracking-tight">{fitLabel(result.score, t)}</p>
            </div>
            <p className="mt-3 text-left text-sm leading-relaxed text-pretty">{result.verdict}</p>
          </div>
          {[
            { title: t.fitStrengths, items: result.strengths, update: false },
            { title: t.fitGaps, items: result.gaps, update: true },
          ].map(({ title, items, update }) => items.length > 0 && (
            <section key={title} className="space-y-2 py-4 last:pb-0">
              <h3 className="text-[15px] font-semibold tracking-tight">{title}</h3>
              <ul className="list-disc space-y-2 pl-4 text-[13px] leading-relaxed text-fit-body marker:text-faint/60">
                {items.map((item, i) => (
                  <li key={i}>
                    {item}
                    {update && addEvidence && <AddGap t={t} gap={item} work={work} add={(g, s, w) => addEvidence(g, s, w).then(() => setChanged(true))} />}
                  </li>
                ))}
              </ul>
              {update && !addEvidence && (
                <Button variant="link" className="text-left" onClick={onUpdateProfile}>{t.gapsAddPrompt} &rarr;</Button>
              )}
            </section>
          ))}
          {result.requirements.length > 0 && (
            <section className="pt-4">
              <h3 className="text-[15px] font-semibold tracking-tight">{t.howYouMatchUp}</h3>
              <ul className="divide-y divide-line">
                {result.requirements.map((c, i) => (
                  <li key={i} className="flex gap-3 py-3 last:pb-0">
                    <span className="shrink-0 text-base leading-tight font-medium tabular-nums">
                      {c.score}<span className="text-xs font-normal text-fit-body">/5</span>
                    </span>
                    <div className="min-w-0 space-y-1">
                      <p className="text-[13px] font-semibold">{c.requirement}</p>
                      <p className="text-xs text-fit-body">
                        {c.mustHave && <span>{t.fitMustHave} · </span>}
                        {c.notShown ? t.notShown : c.relevance === 'direct' ? t.relDirect : c.relevance === 'transferable' ? t.relTransferable : t.relGap}
                      </p>
                      {!c.notShown && c.commentary && <p className="text-[13px] text-fit-body">{c.commentary}</p>}
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
        {changed && <p className="text-[13px] text-muted">{t.profileChanged}</p>}
        <div className="grid gap-2 min-[360px]:grid-cols-2">
          <Button variant="ghost" onClick={() => onResult(null)}>{changed ? t.checkAgain : t.scoreMyFit}</Button>
          <Button onClick={onSaveJob}>{t.saveTheJob}</Button>
        </div>
      </>
    )
  }

  // No work history: a score would have nothing to go on. Say so and point
  // at the fix, rather than showing a primary button that can't be pressed.
  if (disabled) {
    return (
      <p className="m-0 text-[13px] leading-normal text-muted">
        {t.fitNeedsWork} <Button variant="link" onClick={onUpdateProfile}>{t.updateProfile} &rarr;</Button>
      </p>
    )
  }

  return (
    <>
      <Textarea className={"min-h-[110px] resize-y leading-normal"}
        rows={6}
        placeholder={t.pasteJobPlaceholder}
        value={jobText}
        onChange={(e) => setJobText(e.target.value)}
      />
      <Button size="lg" disabled={busy || jobText.trim().length < 80}
        onClick={() => {
          setErr('')
          setBusy(true)
          run(jobText)
            .then(onResult)
            .catch((e) => setErr(failureText(t, e)))
            .finally(() => setBusy(false))
        }}
      >
        {busy ? t.scoring : t.scoreMyFit}
      </Button>
      {err && <p className="my-1 text-[13px] text-bad">{err}</p>}
    </>
  )
}
