import './app.css'
import { useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ChevronLeft,
  ChevronRight,
  X,
  RotateCw,
  Search,
  Bookmark,
  FileText,
  ListChecks,
  MessageCircleQuestion,
} from 'lucide-react'
import { Logo } from '../components/app/logo'
import { messages } from '../i18n/locales/mcp'
import { app, Button, Context, useApp, type Args, type View, type Tool, type Action } from './ui'
import { Jobs, Job, Fit, Saved, JobFilters } from './jobs'
import { Library, CV } from './resumes'
import { Queue, Receipt, Questions, Application } from './applications'

const root = createRoot(document.getElementById('root')!)
let input: Args = {}
let renderID = 0

type Result = Awaited<ReturnType<typeof app.callServerTool>>
function read(name: string, result: Result, args: Args, page = 1): View {
  const text = result.content?.find((c) => c.type === 'text')?.text
  if (result.isError) throw new Error(text || messages().error)
  const data = result.structuredContent ?? (text && JSON.parse(text))
  if (!name || !data || typeof data !== 'object') throw new Error(messages().error)
  return { name, args, data, page } as View
}
function failure(e: unknown) {
  return e instanceof Error && e.message ? e.message : messages().error
}
function showError(e: unknown) {
  root.render(
    <p className="p-4 whitespace-pre-line text-destructive" role="alert">
      {failure(e)}
    </p>,
  )
}
app.ontoolinput = (params) => {
  input = params.arguments ?? {}
}
app.ontoolcancelled = () => showError(null)
app.ontoolresult = (result) => {
  const host = app.getHostContext()
  try {
    const name = result._meta?.['lazyhundred/tool'] ?? host?.toolInfo?.tool.name
    const initial = read(typeof name === 'string' ? name : '', result, input)
    root.render(<Workspace key={++renderID} initial={initial} />)
  } catch (e) {
    showError(e)
  }
}
void app.connect().catch(showError)

function Workspace({ initial }: { initial: View }) {
  const [t] = useState(() => messages(app.getHostContext()?.locale))
  const [stack, setStack] = useState([initial])
  const [revision, setRevision] = useState(0)
  const [review, setReview] = useState(false)
  const view = stack[stack.length - 1]
  const [selected, setSelected] = useState(new Map<string, string>())
  const [queued, setQueued] = useState(new Set<string>())
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const lock = useRef(false)
  const panel = useRef<HTMLDivElement>(null)
  function reset() {
    setError('')
    setReview(false)
    panel.current?.scrollTo(0, 0)
  }
  async function run(work: () => Promise<void>) {
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setError('')
    try {
      await work()
    } catch (e) {
      setError(failure(e))
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  function open(name: Tool, args: Args = {}, mode: 'next' | 'push' | 'replace' | 'filter' = 'push') {
    void run(async () => {
      const result = await app.callServerTool({ name, arguments: args })
      const next = read(name, result, args, mode === 'next' ? view.page + 1 : mode === 'replace' ? view.page : 1)
      if (next.name === 'queue_applications') {
        const accepted = next.data.items.filter((r) => r.ok).map((r) => r.jobId)
        setQueued((old) => new Set([...old, ...accepted]))
        setSelected((old) => new Map([...old].filter(([id]) => !accepted.includes(id))))
      }
      reset()
      if (name === 'save_answers') setRevision((n) => n + 1)
      // A filter change starts a new page sequence. Keep the route back
      // to the overview without making Back undo every filter toggle.
      setStack((old) => {
        const count = mode === 'filter' ? view.page : mode === 'replace' ? 1 : 0
        return [...old.slice(0, old.length - count), next]
      })
    })
  }
  function act(name: Action, id: string, args: Args = {}) {
    void run(async () => {
      const result = await app.callServerTool({ name, arguments: { id, ...args } })
      if (result.isError) throw new Error(result.content?.find((c) => c.type === 'text')?.text || t.error)
      if (
        name === 'remove_from_queue' &&
        (view.name === 'list_queue' || view.name === 'list_applications_needing_answers')
      ) {
        const jobId = view.data.items.find((i) => i.id === id)?.jobId
        setQueued((old) => new Set([...old].filter((x) => x !== jobId)))
      }
      // Removal invalidates an ID cursor. Drop stale list snapshots so the
      // next page and Back cannot repeat a write against a deleted row.
      const list = name === 'remove_from_queue' ? 'list_queue' : 'list_pending_questions'
      // Do not offer a second write if the follow-up read fails.
      setStack((old) =>
        old.map((v) => {
          if (v.name === 'list_pending_questions' && list === v.name)
            return { ...v, data: { ...v.data, items: v.data.items.filter((q) => q.id !== id) } }
          if ((v.name === 'list_queue' || v.name === 'list_applications_needing_answers') && list === 'list_queue')
            return { ...v, data: { ...v.data, items: v.data.items.filter((item) => item.id !== id) } }
          return v
        }),
      )
      const filters = { ...view.args }
      delete filters.cursor
      const updated = read(view.name, await app.callServerTool({ name: view.name, arguments: filters }), filters)
      reset()
      setStack((old) => [...old.filter((v) => v.name !== list && v.name !== view.name), updated])
    })
  }
  function link(url: string) {
    void run(async () => {
      if ((await app.openLink({ url })).isError) throw new Error(t.error)
    })
  }
  const cursor = 'nextCursor' in view.data && view.data.nextCursor
  const selection = view.name === 'search_jobs' && selected.size > 0
  const query = view.name === 'search_jobs' && typeof view.args.q === 'string' ? view.args.q.trim() : ''
  function back() {
    reset()
    setStack(stack.slice(0, -1))
  }
  return (
    <Context.Provider
      value={{
        t,
        open,
        act,
        link,
        selected,
        queued,
        busy,
        error,
        toggle: (job) => {
          const next = new Map(selected)
          if (!next.delete(job.id) && next.size < 20)
            next.set(job.id, [job.title, job.employer.name].filter(Boolean).join(' · '))
          setSelected(next)
          if (!next.size) setReview(false)
        },
      }}
    >
      <fieldset disabled={busy} aria-busy={busy} className="min-w-0 overflow-hidden rounded-2xl border bg-background">
        <header className="flex flex-wrap items-center gap-x-3 gap-y-2 bg-band px-3 py-2.5 min-[460px]:px-4">
          <Logo className="shrink-0 text-lg [&_svg]:size-6" />
          <h2 className="min-w-0 flex-1 basis-28 border-l border-input pl-3 text-sm font-semibold">
            {review
              ? t.review
              : view.name === 'get_application_form' && view.data.status === 'ready'
                ? t.editApplication
                : title(view.name, t)}
            {!review && query && <span className="font-normal text-muted-foreground"> · {query}</span>}
          </h2>
          {busy ? (
            <span className="text-xs text-muted-foreground" role="status">
              {t.loading}
            </span>
          ) : review ? null : view.name === 'search_jobs' ? (
            <JobFilters args={view.args} />
          ) : (
            'items' in view.data &&
            view.name !== 'queue_applications' && (
              <button
                type="button"
                aria-label={t.refresh}
                className="rounded-lg p-1.5 text-muted-foreground hover:bg-background"
                onClick={() => open(view.name, view.args, 'replace')}
              >
                <RotateCw size={15} />
              </button>
            )
          )}
        </header>
        <div ref={panel} hidden={review} className="max-h-[436px] overflow-y-auto overscroll-contain">
          <Content key={stack.length + '-' + view.name + '-' + revision} view={view} previous={stack.at(-2)} />
        </div>
        {review && (
          <ul className="max-h-80 divide-y overflow-y-auto overscroll-contain">
            {[...selected].map(([id, label]) => (
              <li key={id} className="flex items-center justify-between gap-2 px-4 py-2">
                <span>{label}</span>
                <button
                  className="rounded-lg p-2 text-muted-foreground hover:bg-muted hover:text-destructive"
                  aria-label={t.remove + ' ' + label}
                  onClick={() => {
                    const next = new Map(selected)
                    next.delete(id)
                    setSelected(next)
                    if (!next.size) setReview(false)
                  }}
                >
                  <X size={16} />
                </button>
              </li>
            ))}
          </ul>
        )}
        {error && (
          <div
            role="alert"
            className="flex max-h-28 justify-between gap-2 overflow-auto border-t p-3 text-xs whitespace-pre-line text-destructive"
          >
            {error}
            <button aria-label={t.dismiss} onClick={() => setError('')}>
              <X size={16} />
            </button>
          </div>
        )}
        {(stack.length > 1 || selection || cursor) && (
          <footer className="flex flex-wrap items-center gap-2 border-t bg-job-results px-3 py-2.5">
            {stack.length > 1 && !review && (
              <button className="flex items-center gap-0.5 text-[13px] font-medium text-brand-strong" onClick={back}>
                <ChevronLeft size={15} />
                {t.back}
              </button>
            )}
            {selection && (
              <>
                {review && <p className="w-full text-xs text-muted-foreground">{t.explain}</p>}
                <Button
                  primary
                  onClick={() =>
                    review ? open('queue_applications', { jobIds: [...selected.keys()] }) : setReview(true)
                  }
                >
                  {review ? t.add : t.review} · {selected.size}
                  {!review && '/20'}
                </Button>
                <button
                  className="p-2 text-[13px] font-medium text-muted-foreground hover:text-foreground"
                  aria-label={t.cancel}
                  onClick={() => (review ? setReview(false) : setSelected(new Map()))}
                >
                  {review ? t.cancel : <X size={16} />}
                </button>
              </>
            )}
            {!review && (cursor || view.page > 1) && (
              <span className="ml-auto text-xs text-muted-foreground">
                {t.page} {view.page}
              </span>
            )}
            {!review && cursor && (
              <Button onClick={() => open(view.name, { ...view.args, cursor }, 'next')}>
                {t.next}
                <ChevronRight size={14} />
              </Button>
            )}
          </footer>
        )}
      </fieldset>
    </Context.Provider>
  )
}

function title(name: Tool, t: ReturnType<typeof messages>) {
  return {
    show_overview: t.overview,
    search_jobs: t.jobs,
    list_saved_jobs: t.savedJobs,
    get_job: t.job,
    rate_job_fit: t.fit,
    get_job_fit: t.fit,
    list_resumes: t.cvs,
    preview_cv: t.preview,
    tailor_cv: t.tailor,
    list_queue: t.queue,
    queue_applications: t.queue,
    list_applications_needing_answers: t.needs_you,
    list_pending_questions: t.pending,
    get_application_form: t.prepare,
    save_answers: t.saved,
  }[name]
}
function Content({ view: v, previous }: { view: View; previous?: View }) {
  const { t } = useApp()
  switch (v.name) {
    case 'show_overview':
      return <Overview ready={v.data.readyForMatching} />
    case 'search_jobs':
      return <Jobs data={v.data} />
    case 'get_job':
      return <Job job={v.data} />
    case 'list_saved_jobs':
      return <Saved items={v.data.items} />
    case 'rate_job_fit':
    case 'get_job_fit':
      return <Fit fit={v.data} fromJob={previous?.name === 'get_job' && previous.data.id === v.data.jobId} />
    case 'tailor_cv':
    case 'preview_cv':
      return <CV cv={v.data} />
    case 'list_resumes':
      return <Library items={v.data.items} />
    case 'list_queue':
    case 'list_applications_needing_answers':
      return <Queue items={v.data.items} answersOnly={v.name === 'list_applications_needing_answers'} />
    case 'queue_applications':
      return <Receipt items={v.data.items} />
    case 'list_pending_questions':
      return <Questions items={v.data.items} />
    case 'get_application_form':
    case 'save_answers':
      return <Application form={v.data} />
    default:
      return <p className="p-4">{t.error}</p>
  }
}

function Overview({ ready }: { ready: boolean }) {
  const { t, open } = useApp()
  const destinations = [
    ['search_jobs', ready ? t.recommendations : t.search, Search, ready ? { sort: 'forYou' } : {}],
    ['list_saved_jobs', t.savedJobs, Bookmark, { status: 'saved' }],
    ['list_resumes', t.cvs, FileText, {}],
    ['list_queue', t.queue, ListChecks, {}],
    ['list_pending_questions', t.pending, MessageCircleQuestion, {}],
  ] as const
  return (
    <nav aria-label={t.overview} className="divide-y">
      {destinations.map(([name, label, Icon, args]) => (
        <button
          key={name}
          type="button"
          className="flex w-full items-center gap-3 px-4 py-3 text-left font-medium hover:bg-muted"
          onClick={() => open(name, args)}
        >
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-brand-soft text-brand-strong">
            <Icon size={16} />
          </span>
          {label}
          <ChevronRight className="ml-auto text-muted-foreground" size={16} />
        </button>
      ))}
    </nav>
  )
}
