/**
 * /app/applications: what the person's AI prepared (the apply queue), each one open to check and change,
 * and everything sent (the tracker). Sending happens in the extension; this page says so plainly. The
 * view, the filter and the open item live in the address, so Home can link straight to "Needs you". A guest
 * sees what the page is for and is asked to sign in.
 */
import { router, usePage } from '@inertiajs/react'
import { PuzzleIcon, SendIcon } from 'lucide-react'
import { History } from '@/components/applications/history'
import { Queue } from '@/components/applications/queue'
import { isQueueFilter } from '@/components/applications/status'
import { PageHeader, SignInEmpty } from '@/components/app/page'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useT } from '@/i18n'
import { pageHref, useMaybeMe } from '@/lib/me'
import { usePendingSearch } from '@/lib/pending-search'
import type { Application, ApplicationStatus, PreparedDetail, PreparedSummary } from '@/types/applying'

type Props =
  | {
      view: 'queue'
      open: string | null
      status: null
      queue: PreparedSummary[]
      detail: PreparedDetail | null
    }
  | {
      view: 'sent'
      open: null
      status: ApplicationStatus | null
      sent: Application[]
      more: boolean
    }

/** What the address holds: the view, the queue's filter (client-side), the open item, the sent list's status and length. */
export type ApplicationsSearch = {
  view?: 'sent'
  show?: string
  open?: string
  status?: ApplicationStatus
  shown?: number
}

/** Reads the address, changes some of it, and visits it (the page's props come back for it). */
function useSearch(status: ApplicationStatus | null) {
  const params = new URLSearchParams(usePage().url.split('?')[1])
  const [pending, begin] = usePendingSearch<ApplicationsSearch>()
  const search: ApplicationsSearch = pending ?? {
    view: params.get('view') === 'sent' ? 'sent' : undefined,
    show: params.get('show') ?? undefined,
    open: params.get('open') ?? undefined,
    status: status ?? undefined,
    shown: Number(params.get('shown')) || undefined,
  }
  const setSearch = (next: Partial<ApplicationsSearch>) => {
    const merged = { ...search, ...next }
    const data = Object.fromEntries(Object.entries(merged).filter(([, v]) => v !== undefined && v !== ''))
    router.get(pageHref('/applications'), data, {
      onFinish: begin(merged),
      preserveState: true,
      preserveScroll: true,
      replace: true,
    })
  }
  return { search, setSearch }
}

export default function Applications(props: Props) {
  const t = useT()
  const { search, setSearch } = useSearch(props.status)
  const guest = !useMaybeMe()
  const guidance = (
    <aside className="flex items-start gap-3 text-sm leading-relaxed">
      <PuzzleIcon className="mt-0.5 size-4.5 shrink-0 text-brand" aria-hidden="true" />
      <p className="text-muted-foreground">
        <strong className="font-semibold text-foreground">{t.applications.applyTitle}</strong>{' '}
        {t.applications.applyBody}
      </p>
    </aside>
  )
  if (guest) {
    return (
      <SignInEmpty
        heading="h1"
        icon={<SendIcon />}
        title={t.applications.guestTitle}
        description={t.applications.guestBody}
      >
        {guidance}
      </SignInEmpty>
    )
  }
  return (
    <>
      <PageHeader title={t.applications.title} description={t.applications.description} />
      <div className="space-y-6">
        {props.view === 'queue' && guidance}
        <Lists {...props} search={search} setSearch={setSearch} />
      </div>
    </>
  )
}

/** The queue and the sent list, as tabs. */
function Lists({ search, setSearch, ...props }: Props & Pick<ReturnType<typeof useSearch>, 'search' | 'setSearch'>) {
  const t = useT()
  return (
    <>
      <Tabs
        value={props.view}
        onValueChange={(v) =>
          setSearch({
            view: v === 'sent' ? 'sent' : undefined,
            open: undefined,
            status: undefined,
            shown: undefined,
          })
        }
      >
        <TabsList>
          <TabsTrigger value="queue" className="px-4">
            {t.applications.queueTab}
          </TabsTrigger>
          <TabsTrigger value="sent" className="px-4">
            {t.applications.historyTab}
          </TabsTrigger>
        </TabsList>
      </Tabs>
      {props.view === 'sent' ? (
        <History
          items={props.sent}
          status={search.status}
          more={props.more}
          setStatus={(status) => setSearch({ status, shown: undefined })}
          showMore={() => setSearch({ shown: props.sent.length + 25 })}
        />
      ) : (
        <Queue
          items={props.queue}
          detail={props.detail}
          filter={isQueueFilter(search.show) ? search.show : 'all'}
          open={props.open ?? undefined}
          setSearch={setSearch}
        />
      )}
    </>
  )
}
