import { Spinner } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { useAction } from '@/lib/actions'

export function AutoApplySetup() {
  const t = useT().support
  return (
    <a className="inline-flex rounded text-sm font-semibold text-brand-strong underline-offset-4 hover:underline focus-ring"
      href="mailto:hello@lazyhundred.com?subject=LazyHundred%20Ultra%20Auto%20Apply">
      {t.setup}
    </a>
  )
}

export function ManageBilling({ ready, history = false }: { ready: boolean; history?: boolean }) {
  const t = useT().support
  const portal = useAction<void>(() => ({ method: 'post', url: '/support/portal' }))
  if (!ready)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t.portalUnavailable}
      </p>
    )
  return (
    <div>
      <Button size="lg" variant="outline" disabled={portal.isPending} onClick={() => portal.mutate()}>
        {portal.isPending && <Spinner />}
        {history ? t.history : t.manage}
      </Button>
      {portal.error && (
        <p role="alert" className="mt-2 text-sm text-destructive">
          {t.failed}
        </p>
      )}
    </div>
  )
}
