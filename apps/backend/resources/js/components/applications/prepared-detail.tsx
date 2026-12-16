/**
 * One prepared application, in the side panel: where it stands and what to do next (queue it, skip it,
 * remove it), then what the extension will put in the form (answers, CV, cover letter), which the person
 * can change while it hasn't been sent. Sending is always in the extension.
 */
import { router } from '@inertiajs/react'
import { ExternalLinkIcon, ListPlusIcon, PaperclipIcon, ShieldIcon, SkipForwardIcon, Trash2Icon } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Confirm } from '@/components/app/confirm'
import { Notice, useNotice } from '@/components/app/notice'
import { InlineError, Spinner } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { SheetDescription, SheetTitle } from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { useT, type Messages } from '@/i18n'
import { ActionError, errorMessage, useAction } from '@/lib/actions'
import { cn } from '@/lib/cn'
import { pageHref } from '@/lib/me'
import type { PlanQuestion, PreparedDetail as Plan, PreparedStatus, QueueRefusal } from '@/types/applying'
import { PreparedBadge } from './status'

/** The server takes changes to answers, the CV and the cover letter only in these states. */
const EDITABLE: PreparedStatus[] = ['preparing', 'ready', 'needs_you']
const QUEUEABLE: PreparedStatus[] = ['preparing', 'needs_you', 'skipped', 'failed']
const SKIPPABLE: PreparedStatus[] = ['ready', 'needs_you']
const REMOVABLE: PreparedStatus[] = ['preparing', 'ready', 'needs_you', 'skipped', 'failed']

export function PreparedDetail({ plan, onGone }: { plan: Plan; onGone: () => void }) {
  const t = useT()
  const editable = EDITABLE.includes(plan.status)
  return (
    <>
      <header className="space-y-3 border-b px-6 pt-6 pb-5">
        <div className="space-y-1 pr-8">
          <SheetTitle className="text-lg font-semibold text-balance">
            {plan.title ?? t.applications.untitled}
          </SheetTitle>
          {plan.company && <SheetDescription>{plan.company}</SheetDescription>}
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <PreparedBadge status={plan.status} />
          <a
            href={plan.url}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
          >
            {t.applications.openJob}
            <ExternalLinkIcon className="size-3.5" aria-hidden="true" />
          </a>
        </div>
      </header>
      <StatusPanel plan={plan} onGone={onGone} />
      {/* Fresh from the server whenever the saved application changes. */}
      <Editor key={plan.updatedAt} plan={plan} editable={editable} />
    </>
  )
}

// ── Where it stands, and what to do ──

/** A refused queueing says why (the reason comes back as the error's code); anything else as usual. */
function queueError(t: Messages, error: unknown): string {
  if (error instanceof ActionError && error.code in t.applications.refusals)
    return t.applications.refusals[error.code as QueueRefusal]
  return errorMessage(t, error)
}

function StatusPanel({ plan, onGone }: { plan: Plan; onGone: () => void }) {
  const t = useT()
  const notice = useNotice()
  const queue = useAction((jobId: string) => ({ method: 'post', url: '/applications/queue', data: { jobId } }))
  const skip = useAction((id: string) => ({ method: 'post', url: `/applications/queue/${id}/skip` }))
  const remove = useAction((id: string) => ({ method: 'delete', url: `/applications/queue/${id}` }))
  const tone =
    plan.status === 'needs_you'
      ? 'border-warning/30 bg-warning-soft'
      : plan.status === 'failed'
        ? 'border-destructive/25 bg-destructive/5'
        : plan.status === 'submitted'
          ? 'border-success/25 bg-success-soft'
          : 'bg-muted/50'

  return (
    <section className={cn('mx-6 mt-5 space-y-3 rounded-xl border px-4 py-3.5', tone)}>
      <div className="space-y-0.5 text-sm">
        {plan.reason && <p className="font-medium">{t.applications.reasons[plan.reason]}</p>}
        <p className={cn(plan.reason && 'text-muted-foreground')}>{t.applications.statusNote[plan.status]}</p>
      </div>
      {(QUEUEABLE.includes(plan.status) || SKIPPABLE.includes(plan.status) || REMOVABLE.includes(plan.status)) && (
        <div className="flex flex-wrap gap-2">
          {QUEUEABLE.includes(plan.status) && (
            <Button
              size="sm"
              disabled={queue.isPending}
              onClick={() => queue.mutate(plan.jobId, { onSuccess: () => notice.show(t.applications.added) })}
            >
              {queue.isPending ? <Spinner /> : <ListPlusIcon />}
              {plan.status === 'preparing' ? t.applications.addToQueue : t.applications.addBack}
            </Button>
          )}
          {SKIPPABLE.includes(plan.status) && (
            <Button
              size="sm"
              variant="outline"
              disabled={skip.isPending}
              onClick={() => skip.mutate(plan.id, { onSuccess: () => notice.show(t.applications.skipped) })}
            >
              {skip.isPending ? <Spinner /> : <SkipForwardIcon />}
              {t.applications.skip}
            </Button>
          )}
          {REMOVABLE.includes(plan.status) && (
            <Confirm
              trigger={
                <Button size="sm" variant="ghost" className="text-muted-foreground">
                  <Trash2Icon />
                  {t.applications.remove}
                </Button>
              }
              title={t.applications.removeTitle}
              description={t.applications.removeBody}
              confirm={t.applications.remove}
              onConfirm={async () => {
                await remove.mutateAsync(plan.id)
                onGone()
              }}
            />
          )}
        </div>
      )}
      <Notice text={notice.text} />
      {queue.error && (
        <p role="alert" className="text-sm text-destructive">
          {queueError(t, queue.error)}
        </p>
      )}
      <InlineError error={skip.error} />
    </section>
  )
}

// ── What goes in the form ──

type Value = string | string[]
const DEFAULT_CV = 'default'

/** An answer as the editor holds it: a multiselect is always a list, anything else text. */
function startValue(q: PlanQuestion): Value {
  const v = q.answer?.value
  if (q.type === 'multiselect') return v === undefined ? [] : Array.isArray(v) ? v : [v]
  return v === undefined ? '' : Array.isArray(v) ? v.join(', ') : v
}
const same = (a: Value, b: Value) => JSON.stringify(a) === JSON.stringify(b)
const blank = (v: Value) => (Array.isArray(v) ? v.length === 0 : v.trim() === '')
/** Questions the person answers on the page, never here: demographic ones and files. */
const leftToPage = (q: PlanQuestion) => q.demographic || q.type === 'file'

function Editor({ plan, editable }: { plan: Plan; editable: boolean }) {
  const t = useT()
  const notice = useNotice()
  const start = Object.fromEntries(plan.questions.map((q) => [q.id, startValue(q)]))
  const startCv = plan.resume?.id ?? DEFAULT_CV
  // The dedicated editor below handles the letter. Keep older explicit
  // per-question answers editable wherever the person already entered one.
  const questions = plan.questions.filter((q) => q.role !== 'cover_letter' || q.answer || leftToPage(q))
  const startLetter = plan.coverLetter ?? ''
  const [draft, setDraft] = useState<Record<string, Value>>(start)
  const [cv, setCv] = useState(startCv)
  const [letter, setLetter] = useState(startLetter)
  const [invalid, setInvalid] = useState<Set<string>>(new Set())
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<ActionError | null>(null)

  const changed = plan.questions.filter((q) => !leftToPage(q) && !same(draft[q.id]!, start[q.id]!))
  const dirty = changed.length > 0 || cv !== startCv || letter !== startLetter

  const reset = () => {
    setDraft(start)
    setCv(startCv)
    setLetter(startLetter)
    setInvalid(new Set())
    setError(null)
  }

  const submit = () => {
    const answers = changed.map((q) => ({ questionId: q.id, value: blank(draft[q.id]!) ? null : draft[q.id]! }))
    const input = {
      answers,
      ...(cv !== startCv && { resumeId: cv === DEFAULT_CV ? null : cv }),
      ...(letter !== startLetter && { coverLetter: letter.trim() || null }),
    }
    setSaving(true)
    setError(null)
    // Every refused answer comes back under its place in the list (answers.3.value): mark those fields.
    router.put(pageHref(`/applications/jobs/${plan.jobId}/answers`), input as never, {
      preserveScroll: true,
      preserveState: true,
      onSuccess: () => notice.show(t.applications.saved),
      onError: (errors) => {
        const fields = Object.keys(errors)
        setInvalid(
          new Set(fields.flatMap((f) => answers[Number(/^answers\.(\d+)\./.exec(f)?.[1] ?? NaN)]?.questionId ?? [])),
        )
        const [field, code] = Object.entries(errors)[0] ?? ['', 'VALIDATION_FAILED']
        setError(new ActionError(String(code), field))
      },
      onFinish: () => setSaving(false),
    })
  }

  const resumeItems = [
    { value: DEFAULT_CV, label: t.applications.cvDefault },
    ...plan.resumes.map((r) => ({
      value: r.id,
      label: r.label + (r.isDefault ? ` (${t.cvs.default})` : ''),
    })),
  ]

  return (
    <form
      className="flex flex-1 flex-col"
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <div className="flex-1 space-y-8 px-6 py-6">
        {!editable && <p className="text-sm text-muted-foreground">{t.applications.readOnly}</p>}
        <Notice text={notice.text} />

        <Block title={t.applications.questionsTitle} hint={editable ? t.applications.questionsHint : undefined}>
          {questions.length === 0 ? (
            <p className="rounded-lg border border-dashed px-4 py-3 text-sm text-muted-foreground">
              {plan.formSource === 'none' ? t.applications.noForm : t.applications.noQuestions}
            </p>
          ) : (
            <ol className="space-y-5">
              {questions.map((q) => (
                <Question
                  key={q.id}
                  q={q}
                  value={draft[q.id]!}
                  edited={!same(draft[q.id]!, start[q.id]!)}
                  invalid={invalid.has(q.id)}
                  disabled={!editable || saving}
                  onChange={(v) => setDraft((d) => ({ ...d, [q.id]: v }))}
                />
              ))}
            </ol>
          )}
        </Block>

        <Block title={t.applications.cvTitle}>
          {plan.resumes.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t.applications.cvNone}</p>
          ) : (
            <Select
              items={resumeItems}
              value={cv}
              onValueChange={(v) => typeof v === 'string' && setCv(v)}
              disabled={!editable || saving}
            >
              <SelectTrigger aria-label={t.applications.cvTitle} className="w-full max-w-sm">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {resumeItems.map((r) => (
                  <SelectItem key={r.value} value={r.value}>
                    {r.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </Block>

        <Block title={t.applications.coverLetterTitle} hint={editable ? t.applications.coverLetterHint : undefined}>
          <Textarea
            aria-label={t.applications.coverLetterTitle}
            value={letter}
            maxLength={20_000}
            rows={8}
            disabled={!editable || saving}
            onChange={(e) => setLetter(e.target.value)}
          />
        </Block>
      </div>

      {editable && dirty && (
        <div className="sticky bottom-0 flex flex-wrap items-center justify-end gap-2 border-t bg-popover/95 px-6 py-3 backdrop-blur">
          <div className="mr-auto min-w-0">
            <InlineError error={error} />
          </div>
          <Button type="button" variant="ghost" onClick={reset} disabled={saving}>
            {t.applications.discard}
          </Button>
          <Button type="submit" disabled={saving}>
            {saving && <Spinner />}
            {t.applications.save}
          </Button>
        </div>
      )}
    </form>
  )
}

function Block({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <section className="space-y-3">
      <div className="space-y-0.5">
        <h3 className="font-semibold">{title}</h3>
        {hint && <p className="text-sm text-muted-foreground">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

function Question({
  q,
  value,
  edited,
  invalid,
  disabled,
  onChange,
}: {
  q: PlanQuestion
  value: Value
  edited: boolean
  invalid: boolean
  disabled: boolean
  onChange: (v: Value) => void
}) {
  const t = useT()
  const fieldId = `q-${q.id}`
  const note = q.demographic ? (
    <PageNote icon={<ShieldIcon />}>{t.applications.demographic}</PageNote>
  ) : q.type === 'file' ? (
    <PageNote icon={<PaperclipIcon />}>
      {q.role === 'resume' ? t.applications.resumeField : t.applications.fileField}
    </PageNote>
  ) : null
  // Who gave the saved answer, until the person changes it here.
  const source = q.answer && !edited ? t.applications.source[q.answer.source] : null
  return (
    <li className="space-y-2">
      <div className="space-y-0.5">
        <Label htmlFor={note ? undefined : fieldId} className="block leading-snug">
          {q.label}
          {q.required && (
            <span className="text-destructive" aria-label={t.applications.required}>
              {' '}
              *
            </span>
          )}
        </Label>
        {q.description && <p className="text-sm text-muted-foreground">{q.description}</p>}
      </div>
      {note ?? <Field id={fieldId} q={q} value={value} invalid={invalid} disabled={disabled} onChange={onChange} />}
      {!note && (source || (!q.answer && !edited)) && (
        <p className="text-xs text-muted-foreground">{source ?? t.applications.empty}</p>
      )}
    </li>
  )
}

function PageNote({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <p className="flex items-start gap-2 rounded-lg bg-muted/60 px-3 py-2 text-sm text-muted-foreground [&_svg]:mt-0.5 [&_svg]:size-4 [&_svg]:shrink-0">
      {icon}
      {children}
    </p>
  )
}

const INPUT_TYPE: Partial<Record<PlanQuestion['type'], string>> = {
  email: 'email',
  url: 'url',
  phone: 'tel',
  date: 'date',
}

function Field({
  id,
  q,
  value,
  invalid,
  disabled,
  onChange,
}: {
  id: string
  q: PlanQuestion
  value: Value
  invalid: boolean
  disabled: boolean
  onChange: (v: Value) => void
}) {
  const t = useT()
  const options = q.options ?? []
  if (q.type === 'multiselect') {
    const picked = Array.isArray(value) ? value : []
    return (
      <div
        id={id}
        role="group"
        aria-invalid={invalid || undefined}
        className={cn('grid gap-2 rounded-lg border p-3 sm:grid-cols-2', invalid && 'border-destructive')}
      >
        {options.map((o) => (
          <label key={o.value} className="flex cursor-pointer items-start gap-2 text-sm">
            <Checkbox
              className="mt-0.5"
              checked={picked.includes(o.label)}
              disabled={disabled}
              onCheckedChange={(on) => onChange(on ? [...picked, o.label] : picked.filter((p) => p !== o.label))}
            />
            {o.label}
          </label>
        ))}
      </div>
    )
  }
  const text = Array.isArray(value) ? value.join(', ') : value
  if ((q.type === 'select' || q.type === 'boolean') && options.length > 0) {
    const items = options.map((o) => ({ value: o.label, label: o.label }))
    return (
      <Select
        items={items}
        value={text || null}
        onValueChange={(v) => onChange(typeof v === 'string' ? v : '')}
        disabled={disabled}
      >
        <SelectTrigger id={id} aria-invalid={invalid || undefined} className="w-full max-w-sm">
          <SelectValue placeholder={t.applications.pickOne} />
        </SelectTrigger>
        <SelectContent>
          {items.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    )
  }
  if (q.type === 'textarea')
    return (
      <Textarea
        id={id}
        value={text}
        rows={4}
        maxLength={q.maxLength ?? undefined}
        aria-invalid={invalid || undefined}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      />
    )
  return (
    <Input
      id={id}
      type={INPUT_TYPE[q.type] ?? 'text'}
      inputMode={q.type === 'number' ? 'decimal' : undefined}
      value={text}
      maxLength={q.maxLength ?? undefined}
      aria-invalid={invalid || undefined}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    />
  )
}
