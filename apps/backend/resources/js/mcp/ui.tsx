import { App } from '@modelcontextprotocol/ext-apps'
import { createContext, useContext, useEffect, useRef, type ComponentProps } from 'react'
import { cn } from '../lib/cn'
import { buttonVariants } from '../components/ui/button'
import still from '../../../../../packages/shared/mascot/still.webp'
import type { messages } from '../i18n/locales/mcp'
import type { JobDetail, JobSummary, EarlyAccess } from '../../../../../packages/shared/src/contracts/jobs'
import type { SavedJob } from '../../../../../packages/shared/src/contracts/saved-jobs'
import type { JobFit } from '../../../../../packages/shared/src/contracts/fit'
import type { PendingQuestion } from '../../../../../packages/shared/src/contracts/pending-questions'
import type { ApplyPlan, PreparedSummary, QueueResult } from '../../../../../packages/shared/src/contracts/apply'
import type { Resume } from '../../../../../packages/shared/src/contracts/resumes'

export const app = new App({ name: 'LazyHundred', version: '1.1.0' })
export type Form = ApplyPlan & { resumes: Pick<Resume, 'id' | 'label' | 'isDefault'>[]; note: string | null }
export type Preview = Pick<Resume, 'id' | 'label' | 'status'> & {
  text?: string
  truncated?: boolean
  dashboardUrl?: string
  content?: {
    headline: string
    summary: string
    highlights: string[]
    skills: string[]
    work: {
      title: string
      company: string
      startYear?: number
      endYear?: number
      current: boolean
      bullets: string[]
    }[]
    education: { degree: string; fieldOfStudy?: string; school: string; endYear?: number; description?: string }[]
  }
}
type Page<T> = { items: T[]; nextCursor?: string | null }
export type Results = Page<JobSummary> & {
  earlyAccess?: EarlyAccess & { proUrl?: string }
  profileMatches?: number
  moreMatches?: boolean
}
type Outputs = {
  show_overview: { readyForMatching: boolean; sections: string[] }
  search_jobs: Results
  list_saved_jobs: Page<SavedJob>
  get_job: JobDetail
  rate_job_fit: JobFit
  get_job_fit: JobFit
  tailor_cv: Resume
  preview_cv: Preview
  list_resumes: Page<Resume>
  list_queue: Page<PreparedSummary>
  list_applications_needing_answers: Page<PreparedSummary>
  list_pending_questions: Page<PendingQuestion>
  get_application_form: Form
  save_answers: Form
  queue_applications: Page<QueueResult>
}
export type Args = Record<string, unknown>
export type Tool = keyof Outputs
export type View = { [K in Tool]: { name: K; data: Outputs[K]; args: Args; page: number } }[Tool]
export type Action = 'answer_pending_question' | 'dismiss_pending_question' | 'remove_from_queue'
interface Controls {
  t: ReturnType<typeof messages>
  open: (name: Tool, args?: Args, mode?: 'next' | 'replace' | 'push' | 'filter') => void
  act: (name: Action, id: string, args?: Args) => void
  link: (url: string) => void
  selected: Map<string, string>
  toggle: (job: JobSummary) => void
  queued: Set<string>
  busy: boolean
  error: string
}
export const Context = createContext<Controls | null>(null)
export function useApp() {
  const value = useContext(Context)
  if (!value) throw new Error('Missing MCP App context')
  return value
}
export function Button({ primary, className, ...props }: ComponentProps<'button'> & { primary?: boolean }) {
  return (
    <button
      type="button"
      className={cn(
        buttonVariants({ variant: primary ? 'brand' : 'outline', size: 'sm' }),
        'h-auto min-h-8 whitespace-normal',
        className,
      )}
      {...props}
    />
  )
}
export function QueueButton({ id }: { id: string }) {
  const { open, t, queued } = useApp()
  return (
    <Button primary disabled={queued.has(id)} onClick={() => open('queue_applications', { jobIds: [id] })}>
      {queued.has(id) ? t.queued : t.add}
    </Button>
  )
}
export function External({ url, label }: { url: string; label: string }) {
  const { link } = useApp()
  return /^https?:\/\//i.test(url) ? (
    <button type="button" className="text-xs font-medium text-brand-strong hover:underline" onClick={() => link(url)}>
      {label} ↗
    </button>
  ) : null
}
export function Empty() {
  return (
    <div className="grid justify-items-center gap-2 py-7 text-muted-foreground">
      <img src={still} className="size-14" alt="" />
      {useApp().t.empty}
    </div>
  )
}

// Poll only an in-progress result. Never repeat the expensive creation call.
export function Progress({ tool, id }: { tool: 'get_job_fit' | 'preview_cv'; id: string }) {
  const { open, t, busy, error } = useApp()
  const attempts = useRef(0)
  function check() {
    open(tool, tool === 'get_job_fit' ? { fitId: id } : { resumeId: id }, 'replace')
  }
  useEffect(() => {
    if (busy || error || attempts.current >= 12) return
    const timer = setTimeout(
      () => {
        attempts.current++
        check()
      },
      tool === 'get_job_fit' ? 4000 : 8000,
    )
    return () => clearTimeout(timer)
  }, [busy, error, tool, id])
  return (
    <div className="flex items-center justify-between gap-3 p-4">
      <span className="flex items-center gap-2" role="status">
        <img alt="" src={still} className="size-10" />
        {t.loading}
      </span>
      <Button onClick={check}>{t.refresh}</Button>
    </div>
  )
}
