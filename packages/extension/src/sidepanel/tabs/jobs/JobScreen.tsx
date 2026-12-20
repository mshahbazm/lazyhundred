// One job: its facts and description, Apply (opens the company's page), save /
// hide, fit check (our API, stored on the account), a tailored CV, add to the apply queue, and report.

import { ArrowUpRight, Bookmark, EyeOff, ListPlus } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { JobDetail, RatedFit } from '@lazyhundred/shared'
import type { JobListItem } from '../../../lib/types'
import { useAccount } from '../../hooks'
import { useContent } from '../../../i18n'
import { failureText } from '../../../i18n/failure'
import * as account from '../../../lib/account'
import * as api from '../../../lib/api'
import { sendMsg, type TailorAttachReply } from '../../../lib/messaging'
import { Body, Button, Pill, ScreenHead, Sheet } from '../../ui'
import { Spinner } from '../../wizard/shell'
import { refreshQueue, usePlan } from '../../live'
import { showToast } from '../../toast'
import { SignInBanner } from '../../SignIn'
import { FitPanel } from '../FitPanel'
import { TemplatePicker } from '../ResumesTab'
import { type JobsT, useFormat } from './format'

export function JobScreen({
  id,
  country,
  guest,
  onBack,
  onGoProfile,
  onChanged,
}: {
  id: string
  country?: string
  guest: boolean
  onBack: () => void
  onGoProfile?: () => void
  /** The job was saved, unsaved or hidden: how the list should change. */
  onChanged: (edit: (items: JobListItem[]) => JobListItem[]) => void
}) {
  const t = useContent('jobs')
  const { plan } = usePlan()
  const th = useContent('home')
  const ta = useContent('apply')
  const f = useFormat()
  const guestText = useContent('start').guest
  const [profile] = useAccount('profile')
  const [job, setJob] = useState<JobDetail | null>(null)
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState(false)
  const [reporting, setReporting] = useState(false)
  const [fit, setFit] = useState<RatedFit | null>(null)
  const [fitStep, setFitStep] = useState('')
  const [pickingTemplate, setPickingTemplate] = useState(false)
  const [tailoring, setTailoring] = useState(false)

  useEffect(() => {
    let live = true
    api.getJob(id).then((j) => live && setJob(j), () => live && setFailed(true))
    return () => {
      live = false
    }
  }, [id])

  const act = async (task: () => Promise<void>) => {
    setBusy(true)
    try {
      await task()
    } catch (e) {
      showToast(actionError(e, t))
    } finally {
      setBusy(false)
    }
  }

  if (!job) {
    return (
      <>
        <ScreenHead title={t.title} onBack={onBack} backLabel={t.back} />
        <Body screen="job">
          <p className="m-0 text-[13px] text-muted">{failed ? t.error : <><Spinner />{t.loading}</>}</p>
        </Body>
      </>
    )
  }

  /** What the AI reads: the job as the posting puts it. */
  const jobText = [job.title, job.employer.name, job.description].join('\n\n')

  const toggleSave = () =>
    act(async () => {
      if (job.saved) await api.unsaveJob(job.id)
      else await api.markJob({ url: job.url, jobId: job.id, title: job.title, company: job.employer.name, status: 'saved' })
      const saved = !job.saved
      setJob({ ...job, saved })
      onChanged((items) => items.map((j) => ('id' in j && j.id === job.id ? { ...j, saved } : j)))
    })

  const checkFit = async () => {
    if (profile.work.length === 0) return showToast(th.fillProfileFirst)
    setFitStep(t.checkingFit)
    try {
      setFit(await api.scoreJobFit(job.id, 'full'))
    } catch (e) {
      showToast(failureText(th, e))
    } finally {
      setFitStep('')
    }
  }

  const tailor = async (templateId: string) => {
    setPickingTemplate(false)
    setTailoring(true)
    try {
      // The background's tailor-and-save, the same one the on-page panel uses.
      const res = await sendMsg<TailorAttachReply | undefined>({ type: 'tailorAttach', jobText, templateId })
      showToast(!res ? t.failed : 'label' in res ? t.cvMade(res.label) : failureText(t, res.error))
    } catch {
      showToast(t.failed)
    } finally {
      setTailoring(false)
    }
  }

  const addToQueue = () =>
    act(async () => {
      const [result] = await api.queueJobs([job.id])
      if (result?.ok) refreshQueue()
      showToast(!result ? t.failed : result.ok ? t.queued : ta.refusals[result.reason])
    })

  if (fit && plan?.limits.dailyFits) {
    return (
      <>
        <ScreenHead title={th.yourFit} onBack={() => setFit(null)} backLabel={job.title} />
        <Body screen="fit">
          <FitPanel
            t={th}
            result={fit}
            job={job}
            onResult={setFit}
            disabled={profile.work.length === 0}
            run={() => api.scoreJobFit(job.id, 'full')}
            onUpdateProfile={() => onGoProfile?.()}
            work={profile.work.map((w) => ({ id: w.id, title: w.title, company: w.company }))}
            addEvidence={async (gap, said, where) => void (await account.addEvidence({ gap, said, where }))}
            onSaveJob={() => {
              if (!job.saved) void toggleSave()
              setFit(null)
            }}
          />
        </Body>
      </>
    )
  }

  const who = f.whoCanApply(job.applicantLocations, country)
  const facts = [
    job.earlyAccessDays && t.earlyAccess,
    f.workplace(job.workplaceType),
    f.salary(job.salary),
    ...job.employmentType.map((e) => t.types[e]),
    job.workHours,
    who,
  ].filter(Boolean) as string[]
  const kind = job.employer.kind === 'agency' || job.employer.kind === 'staffing' || job.employer.kind === 'marketplace' ? t[job.employer.kind] : null

  return (
    <>
      <ScreenHead title={t.title} onBack={onBack} backLabel={t.back} />
      <Body screen="job">
        <div className="flex flex-col gap-1">
          <h1 className="m-0 text-[19px] leading-tight font-bold tracking-[-0.015em]">{job.title}</h1>
          <p className="m-0 text-[13px] text-muted">
            {[job.employer.name, kind, job.hiringFor && t.hiringFor(job.hiringFor)].filter(Boolean).join(' · ')}
          </p>
        </div>
        {facts.length > 0 && (
          <div className="flex flex-wrap gap-1">
            {facts.map((x) => <Pill key={x}>{x}</Pill>)}
          </div>
        )}
        {job.status === 'closed' && <p className="m-0 rounded-card bg-warn-bg px-3 py-2 text-[12.5px] text-warn">{t.closed}</p>}

        {guest ? (
          <SignInBanner>{guestText.jobsBanner}</SignInBanner>
        ) : (
        <div className="flex flex-col gap-2">
          <Button size="lg" disabled={job.status === 'closed'} onClick={() => void chrome.tabs.create({ url: job.applyUrl ?? job.url })}>
            {t.apply}<ArrowUpRight aria-hidden size={17} />
          </Button>
          <Button variant="ghost" wide disabled={busy || job.status === 'closed'} onClick={() => void addToQueue()}>
            <ListPlus aria-hidden size={17} />{t.addToQueue}
          </Button>
          <p className="mb-1 text-center text-xs leading-relaxed text-muted">{t.applyNote}</p>
          <div className="grid grid-cols-2 gap-2">
            <Button variant="ghost" disabled={busy} onClick={() => void toggleSave()}>
              <Bookmark aria-hidden size={16} className={job.saved ? 'fill-accent text-accent' : ''} />
              {job.saved ? t.unsave : t.save}
            </Button>
            <Button
              variant="ghost"
              disabled={busy}
              onClick={() =>
                act(async () => {
                  await api.markJob({ url: job.url, jobId: job.id, title: job.title, company: job.employer.name, status: 'dismissed' })
                  onChanged((items) => items.filter((j) => !('id' in j) || j.id !== job.id))
                  showToast(t.hidden)
                  onBack()
                })
              }
            >
              <EyeOff aria-hidden size={16} />{t.hide}
            </Button>
          </div>
          {!!plan?.limits.dailyFits && <Button variant="ghost" wide disabled={!!fitStep} onClick={() => void checkFit()}>
            {fitStep ? <><Spinner />{fitStep}</> : t.checkFit}
          </Button>}
          {!!plan?.limits.dailyCvs && <Button variant="ghost" wide disabled={tailoring} onClick={() => setPickingTemplate(true)}>
            {tailoring ? <><Spinner />{t.tailoring}</> : t.tailorCv}
          </Button>}

        </div>
        )}

        <section className="flex flex-col gap-2">
          <h2 className="m-0 text-sm font-semibold text-fg">{t.about}</h2>
          <Description text={job.description} />
        </section>
        {!guest && <Button variant="link" className="self-start text-muted" onClick={() => setReporting(true)}>{t.report}</Button>}
      </Body>
      {pickingTemplate && !!plan?.limits.dailyCvs && (
        <TemplatePicker profile={profile} onPick={(templateId) => void tailor(templateId)} onCancel={() => setPickingTemplate(false)} />
      )}
      {reporting && (
        <Sheet title={t.report} onClose={() => setReporting(false)} closeLabel={t.back}>
          {(Object.keys(t.reportReasons) as (keyof typeof t.reportReasons)[]).map((reason) => (
            <Button
              key={reason}
              variant="ghost"
              wide
              onClick={() =>
                act(async () => {
                  await api.reportJob(job.id, { reason })
                  setReporting(false)
                  showToast(t.reported)
                })
              }
            >
              {t.reportReasons[reason]}
            </Button>
          ))}
        </Sheet>
      )}
    </>
  )
}

/** The crawler's clean text: "## " headings, "- " bullets, blank lines between paragraphs. */
function Description({ text }: { text: string }) {
  const blocks = text.split(/\n{2,}/)
  return (
    <div className="flex flex-col gap-2.5 text-[13px] leading-relaxed">
      {blocks.map((block, i) => {
        const lines = block.split('\n').filter(Boolean)
        if (lines.length === 1 && lines[0]!.startsWith('## ')) {
          return <h3 key={i} className="m-0 mt-1 text-[13.5px] font-semibold">{lines[0]!.slice(3)}</h3>
        }
        if (lines.every((l) => l.startsWith('- '))) {
          return (
            <ul key={i} className="m-0 flex list-disc flex-col gap-1 pl-5">
              {lines.map((l, j) => <li key={j}>{l.slice(2)}</li>)}
            </ul>
          )
        }
        return (
          <div key={i} className="flex flex-col gap-1">
            {lines.map((l, j) =>
              l.startsWith('## ') ? (
                <h3 key={j} className="m-0 mt-1 text-[13.5px] font-semibold">{l.slice(3)}</h3>
              ) : l.startsWith('- ') ? (
                <p key={j} className="m-0 pl-3">• {l.slice(2)}</p>
              ) : (
                <p key={j} className="m-0">{l}</p>
              ),
            )}
          </div>
        )
      })}
    </div>
  )
}

/** What went wrong with an action on a job (save, hide, queue, report), in plain words. */
function actionError(e: unknown, t: JobsT): string {
  const code = e instanceof api.ApiFailure ? e.code : null
  if (code === 'RATE_LIMITED') return t.limitToday
  if (code === 'FORBIDDEN') return t.needsPlan
  if (code === 'PLAN_LIMIT') return t.planLimit
  if (code === 'OFFLINE') return t.offline
  return t.failed
}
