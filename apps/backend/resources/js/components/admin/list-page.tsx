/**
 * An admin list page, edge to edge in the white panel (the page sets `layout = { fill: true }`, see
 * shell.tsx): a filter bar that stays put on top, and under it the table as the one part that scrolls,
 * both ways, its header row held at the top. The next page loads as the end comes near (Inertia's
 * <InfiniteScroll> over the server's cursor; "Show more" stays for when it doesn't). An empty state for
 * "nothing yet" and one for "nothing matches".
 */
import { InfiniteScroll } from '@inertiajs/react'
import { XIcon } from 'lucide-react'
import { type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import type { ListPage as Page } from '@/types/admin'
import { EmptyState, Spinner } from './kit'
import { clearFilters } from './filters'

/**
 * The table inside the scroll area: its own sideways-scrolling wrapper lets go (one scroll area, so the
 * header can stick to it), and the header cells get the page's background and a rule that travels with
 * them (a collapsed table's borders stay behind when a row sticks).
 */
const STICKY_TABLE =
  '[&_[data-slot=table-container]]:overflow-visible [&_thead]:sticky [&_thead]:top-0 [&_thead]:z-10 [&_thead_tr]:border-b-0 [&_th]:bg-background [&_th]:shadow-[inset_0_-1px_0_var(--color-border)]'

export function ListPage<T>({
  filters,
  below,
  rows,
  filtered,
  empty,
  children,
}: {
  /** The bar's filters: a search box first, then each filter. Leave out for a list with none. */
  filters?: ReactNode
  /** A second line in the bar (the chosen company as a chip); render nothing when it has nothing. */
  below?: ReactNode
  /** The page's `rows` prop (inertia.Scroll on the server). */
  rows: Page<T>
  filtered: boolean
  empty: { title: string; body: string; icon?: ReactNode }
  children: (rows: T[]) => ReactNode
}) {
  const t = useT()
  let body: ReactNode
  if (!rows.data.length)
    body = filtered ? (
      <EmptyState className="m-4" title={t.admin.common.noMatch} description={t.admin.common.noMatchBody} />
    ) : (
      <EmptyState className="m-4" icon={empty.icon} title={empty.title} description={empty.body} />
    )
  else
    body = (
      <InfiniteScroll
        data="rows"
        buffer={400}
        preserveUrl
        onlyNext
        next={({ hasMore, loading, fetch }) => (
          <div className="sticky left-0 flex w-full items-center justify-between gap-3 border-t px-4 py-3 text-xs text-muted-foreground">
            <span className="tabular-nums">{t.admin.common.shown(rows.data.length)}</span>
            {hasMore ? (
              <Button variant="outline" size="sm" onClick={fetch} disabled={loading}>
                {loading && <Spinner className="size-3.5" />}
                {t.admin.common.showMore}
              </Button>
            ) : (
              <span>{t.admin.common.noMore}</span>
            )}
          </div>
        )}
      >
        <div className={STICKY_TABLE}>{children(rows.data)}</div>
      </InfiniteScroll>
    )

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {filters && (
        <div className="shrink-0 space-y-2 border-b px-4 py-2.5">
          {/* One row that wraps on wide screens; on a phone it slides sideways rather than stacking up. */}
          <div className="-my-1 flex items-center gap-x-3 gap-y-2 overflow-x-auto py-1 [scrollbar-width:none] sm:flex-wrap sm:overflow-visible [&>*]:shrink-0">
            {filters}
            {filtered && (
              <Button variant="ghost" size="sm" onClick={clearFilters} className="text-muted-foreground">
                <XIcon />
                {t.admin.common.clear}
              </Button>
            )}
          </div>
          {below}
        </div>
      )}
      <div className="min-h-0 flex-1 overflow-auto overscroll-contain">{body}</div>
    </div>
  )
}
