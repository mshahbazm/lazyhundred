/**
 * "I have this": under a gap in the fit report, a Pro person says in their own words what they did, and our AI
 * adds it to their profile as one bullet (POST /jobs/{job}/fit/evidence, package evidence). They pick the
 * experience it belongs to, or let us choose. The fit is rated again afterwards from the updated profile.
 */
import { router } from '@inertiajs/react'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { useT } from '@/i18n'
import { errorText } from '@/lib/errors'
import { pageHref } from '@/lib/me'

export type WorkChoice = { id: string; title: string; company: string }

const MAX = 1200

/** `gap` is what the job asked for that the profile doesn't show; `onAdded` runs once it is saved. */
export function AddGap({ jobId, gap, work, onAdded }: { jobId: string; gap: string; work: WorkChoice[]; onAdded: () => void }) {
  const f = useT().jobs.fit
  const t = useT()
  const [open, setOpen] = useState(false)
  const [done, setDone] = useState(false)
  const [said, setSaid] = useState('')
  const [where, setWhere] = useState('auto')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  if (done) return <p className="text-sm font-medium text-brand-strong">{f.added}</p>
  if (!open)
    return (
      <Button variant="link" className="h-auto p-0 text-sm text-blue-600 underline underline-offset-2 hover:text-blue-700" onClick={() => setOpen(true)}>
        {f.haveThis}
      </Button>
    )

  const add = () => {
    setBusy(true)
    setError(undefined)
    router.post(
      pageHref(`/jobs/${jobId}/fit/evidence`),
      { gap, said, where },
      {
        preserveScroll: true,
        preserveState: true,
        // The saved profile makes the fit stale: keep showing this report until they ask again.
        only: ['evidence'],
        onSuccess: () => {
          setDone(true)
          onAdded()
        },
        onError: (errors) => setError(Object.values(errors)[0] ?? 'generic'),
        onHttpException: () => setError('generic'),
        onNetworkError: () => setError('OFFLINE'),
        onFinish: () => setBusy(false),
      },
    )
  }

  return (
    <form
      className="mt-2 space-y-2 rounded-xl border bg-muted/40 p-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (said.trim() && !busy) add()
      }}
    >
      <label className="block text-sm font-medium" htmlFor={`gap-${jobId}-${gap.length}`}>
        {f.sayLabel}
      </label>
      <Textarea
        id={`gap-${jobId}-${gap.length}`}
        value={said}
        maxLength={MAX}
        rows={3}
        placeholder={f.sayPlaceholder}
        onChange={(e) => setSaid(e.target.value)}
        disabled={busy}
      />
      <div className="flex flex-wrap items-center gap-2">
        <label className="text-sm text-muted-foreground" htmlFor={`where-${jobId}-${gap.length}`}>
          {f.addTo}
        </label>
        <NativeSelect className="max-w-full" value={where} onChange={(e) => setWhere(e.target.value)} disabled={busy}>
          <NativeSelectOption value="auto">{f.chooseForMe}</NativeSelectOption>
          {work.map((w) => (
            <NativeSelectOption key={w.id} value={w.id}>
              {[w.title, w.company].filter(Boolean).join(' · ')}
            </NativeSelectOption>
          ))}
          <NativeSelectOption value="general">{f.noJob}</NativeSelectOption>
        </NativeSelect>
      </div>
      <p className="text-xs text-muted-foreground">{f.truthNote}</p>
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {errorText(t, error)}
        </p>
      )}
      <div className="flex gap-2">
        <Button type="submit" variant="brand" size="sm" disabled={busy || !said.trim()}>
          {busy ? f.adding : f.add}
        </Button>
        <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={() => setOpen(false)}>
          {f.cancel}
        </Button>
      </div>
    </form>
  )
}
