import { PencilIcon, PlusIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'

export function EditButton({ label, edit }: { label: string; edit: () => void }) {
  const t = useT().profile
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={`${t.edit} · ${label}`}
      title={t.edit}
      className="-mr-1.5 text-muted-foreground hover:text-foreground sm:text-muted-foreground/75"
      onClick={edit}
    >
      <PencilIcon className="size-3.5" />
    </Button>
  )
}

export function ProfileSection({
  title,
  edit,
  add,
  children,
}: {
  title: string
  edit: () => void
  add?: string
  children: ReactNode
}) {
  return (
    <section>
      <div className="mb-2 flex items-center justify-between gap-2">
        <h2 className="text-lg tracking-tight">{title}</h2>
        {add ? (
          <Button
            variant="ghost"
            size="sm"
            className="-mr-2 text-muted-foreground hover:text-foreground"
            onClick={edit}
          >
            <PlusIcon />
            {add}
          </Button>
        ) : (
          <EditButton label={title} edit={edit} />
        )}
      </div>
      {children}
    </section>
  )
}

/** A quieter left column for dates and labels. Stack when the sidebar leaves little room. */
export function ProfileRow({ label, children }: { label?: ReactNode; children: ReactNode }) {
  return (
    <div className="grid items-baseline gap-x-5 gap-y-1 @lg:grid-cols-[8.5rem_minmax(0,1fr)] @2xl:grid-cols-[10rem_minmax(0,1fr)]">
      <div className="text-sm leading-6 text-muted-foreground tabular-nums empty:hidden @lg:empty:block">{label}</div>
      <div className="min-w-0">{children}</div>
    </div>
  )
}
