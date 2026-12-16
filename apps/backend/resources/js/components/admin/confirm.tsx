import { router } from '@inertiajs/react'
import { AlertCircleIcon } from 'lucide-react'
import { useState, type ReactElement, type ReactNode } from 'react'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { useT } from '@/i18n'
import { errorText } from '@/lib/errors'
import { Spinner } from './kit'

/**
 * An admin change sent to the server (PUT or DELETE): resolves when it is done and the page has its new
 * props, rejects with the failure's code (a field's error, else `generic`).
 */
export function send(method: 'put' | 'delete', url: string, data: Record<string, unknown> = {}): Promise<void> {
  return new Promise((resolve, reject) => {
    const options = {
      preserveScroll: true,
      onSuccess: () => resolve(),
      onError: (errors: Record<string, string>) => reject(Object.values(errors)[0] ?? 'generic'),
      onHttpException: () => {
        reject('generic')
        return false
      },
      onNetworkError: () => {
        reject('OFFLINE')
        return false
      },
    }
    if (method === 'put') router.put(url, data as never, options)
    else router.delete(url, options)
  })
}

/** A failure's code in words, under a form or in a dialog. */
export function InlineError({ code }: { code: string | null }) {
  const t = useT()
  if (!code) return null
  return (
    <p role="alert" className="flex items-center gap-2 text-sm text-destructive">
      <AlertCircleIcon className="size-4 shrink-0" />
      {errorText(t, code)}
    </p>
  )
}

/**
 * Asks before a change staff may regret. The confirm button names the action ("Revoke"), and the dialog
 * stays open with the error if it fails.
 */
export function Confirm({
  trigger,
  title,
  description,
  confirm,
  onConfirm,
  destructive = true,
}: {
  trigger: ReactElement
  title: ReactNode
  description: ReactNode
  confirm: string
  onConfirm: () => Promise<unknown>
  destructive?: boolean
}) {
  const t = useT()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) setError(null)
      }}
    >
      <AlertDialogTrigger render={trigger} />
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <InlineError code={error} />
        <AlertDialogFooter>
          <AlertDialogCancel>{t.common.cancel}</AlertDialogCancel>
          <AlertDialogAction
            variant={destructive ? 'destructive' : 'default'}
            disabled={busy}
            onClick={async () => {
              setBusy(true)
              try {
                await onConfirm()
                setOpen(false)
              } catch (e) {
                setError(typeof e === 'string' ? e : 'generic')
              } finally {
                setBusy(false)
              }
            }}
          >
            {busy && <Spinner />}
            {confirm}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
