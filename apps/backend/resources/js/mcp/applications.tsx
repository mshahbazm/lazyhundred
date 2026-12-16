import { Check, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import type { FormQuestionType, PreparedSummary, QueueResult } from '../../../../../packages/shared/src/contracts/apply'
import type { PendingQuestion } from '../../../../../packages/shared/src/contracts/pending-questions'
import { Button, Empty, External, QueueButton, useApp, type Form } from './ui'

const editable = (status: PreparedSummary['status']) => ['preparing', 'ready', 'needs_you'].includes(status)

export function Queue({ items, answersOnly }: { items: PreparedSummary[]; answersOnly: boolean }) {
  const { t, open, act } = useApp()
  const [removing, setRemoving] = useState('')
  function reason(item: PreparedSummary) {
    if (!item.reason || item.reason === 'gaps') return null
    return item.reason === 'job_closed' ? t.closed : t[item.reason]
  }
  return (
    <div className="divide-y">
      {!answersOnly && items.some((item) => editable(item.status)) && (
        <p className="p-3 text-xs text-muted-foreground">{t.explain}</p>
      )}
      {!items.length && <Empty />}
      {items.map((item) => (
        <article key={item.id} className="space-y-1 px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-1">
            <button
              className="text-left font-semibold hover:text-brand-strong"
              onClick={() => open('get_job', { jobId: item.jobId })}
            >
              {item.title || t.job}
            </button>
            {!answersOnly && (
              <span className="rounded-md bg-brand-soft px-2 py-1 text-xs text-brand-strong">{t[item.status]}</span>
            )}
          </div>
          <p className="text-xs text-muted-foreground">{[item.company, reason(item)].filter(Boolean).join(' · ')}</p>
          {removing === item.id ? (
            <div className="flex flex-wrap items-center gap-2">
              <span>{t.confirm}</span>
              <Button onClick={() => setRemoving('')}>{t.cancel}</Button>
              <Button className="text-destructive" onClick={() => act('remove_from_queue', item.id)}>
                {t.remove}
              </Button>
            </div>
          ) : (
            item.status !== 'submitted' &&
            item.status !== 'applying' && (
              <div className="flex flex-wrap items-center gap-3">
                {editable(item.status) && (
                  <button
                    className="min-h-8 text-[13px] font-medium text-brand-strong hover:underline"
                    onClick={() => open('get_application_form', { jobId: item.jobId })}
                  >
                    {item.gaps
                      ? t.answer + ' (' + item.gaps + ')'
                      : item.status === 'ready'
                        ? t.editApplication
                        : t.prepare}
                  </button>
                )}
                {!answersOnly && editable(item.status) && item.status !== 'ready' && <QueueButton id={item.jobId} />}
                <button
                  className="ml-auto rounded-lg p-2 text-muted-foreground hover:bg-muted hover:text-destructive"
                  title={t.remove}
                  aria-label={[t.remove, item.title, item.company].filter(Boolean).join(' · ')}
                  onClick={() => setRemoving(item.id)}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            )
          )}
        </article>
      ))}
    </div>
  )
}

export function Receipt({ items }: { items: QueueResult[] }) {
  const { t, open, selected } = useApp()
  const refusal = {
    not_found: t.not_found,
    job_closed: t.closed,
    already_applied: t.submitted,
    employer_limit: t.employer_limit,
    daily_limit: t.daily_limit,
  }
  return (
    <section className="space-y-3 p-4">
      <h3 className="font-semibold">
        {t.queued} · {items.filter((r) => r.ok).length}/{items.length}
      </h3>
      {items.map((r, i) => (
        <div key={r.jobId} className="flex flex-wrap justify-between gap-2 border-t pt-2">
          <span>{(r.ok ? r.item.title : selected.get(r.jobId)) || '#' + (i + 1)}</span>
          {r.ok ? (
            <span className="text-success">
              <Check size={17} aria-hidden />
              <span className="sr-only">{t.queued}</span>
            </span>
          ) : (
            <span className="text-destructive">{refusal[r.reason]}</span>
          )}
        </div>
      ))}
      <p className="text-xs text-muted-foreground">{t.explain}</p>
      <Button onClick={() => open('list_queue')}>{t.queue}</Button>
    </section>
  )
}

type Value = string | string[]
function Field({
  label,
  type,
  options,
  value,
  change,
  max,
}: {
  label: string
  type: FormQuestionType | null
  options?: string[] | null
  value: Value
  change: (value: Value) => void
  max?: number | null
}) {
  if (options?.length && type === 'multiselect') {
    const chosen = Array.isArray(value) ? value : []
    return (
      <fieldset className="space-y-2" aria-label={label}>
        {options.map((o, i) => (
          <label key={i} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={chosen.includes(o)}
              onChange={(e) => change(e.target.checked ? [...chosen, o] : chosen.filter((s) => s !== o))}
            />
            {o}
          </label>
        ))}
      </fieldset>
    )
  }
  if (options?.length)
    return (
      <select className="w-full" aria-label={label} value={value} onChange={(e) => change(e.target.value)}>
        <option value="">—</option>
        {options.map((o, i) => (
          <option key={i} value={o}>
            {o}
          </option>
        ))}
      </select>
    )
  return (
    <textarea
      className="w-full resize-y"
      aria-label={label}
      rows={type === 'textarea' ? 4 : 2}
      maxLength={max ?? 20000}
      value={value}
      onChange={(e) => change(e.target.value)}
    />
  )
}

export function Questions({ items }: { items: PendingQuestion[] }) {
  return items.length ? (
    <div className="divide-y">
      {items.map((q) => (
        <Question key={q.id} question={q} />
      ))}
    </div>
  ) : (
    <Empty />
  )
}
function Question({ question: q }: { question: PendingQuestion }) {
  const { t, act } = useApp()
  const [value, setValue] = useState<Value>('')
  const [only, setOnly] = useState(false)
  const answer = Array.isArray(value) ? value.join(', ') : value.trim()
  const answerType = q.type === 'number' || q.type === 'boolean' ? q.type : q.options?.length ? 'select' : 'text'
  return (
    <article className="space-y-2 p-4">
      <h3 className="font-semibold">{q.question}</h3>
      {q.jobUrl && <External url={q.jobUrl} label={t.posting} />}
      {q.type !== 'file' && (
        <>
          <Field type={q.type} label={q.question} options={q.options} value={value} change={setValue} />
          {q.jobUrl && (
            <label className="flex items-center gap-2 text-xs">
              <input type="checkbox" checked={only} onChange={(e) => setOnly(e.target.checked)} />
              {t.only}
            </label>
          )}
        </>
      )}
      <div className="flex flex-wrap gap-2">
        {q.type !== 'file' && (
          <Button
            primary
            disabled={!answer}
            onClick={() => act('answer_pending_question', q.id, { answer, answerType, forThisJobOnly: only })}
          >
            {t.bank}
          </Button>
        )}
        <button
          className="px-2 text-[13px] font-medium text-muted-foreground hover:text-foreground"
          onClick={() => act('dismiss_pending_question', q.id)}
        >
          {t.dismiss}
        </button>
      </div>
    </article>
  )
}

export function Application({ form }: { form: Form }) {
  const { t, open } = useApp()
  const [changes, setChanges] = useState(new Map<string, Value>())
  const [resume, setResume] = useState(form.resume?.id ?? '')
  const [letter, setLetter] = useState(form.coverLetter ?? '')
  const letterQuestion = form.questions.find((q) => q.role === 'cover_letter')
  const [showLetter, setShowLetter] = useState(!!letter || !!letterQuestion)
  const canQueue = editable(form.status) && form.status !== 'ready'
  const dirty = changes.size > 0 || resume !== (form.resume?.id ?? '') || letter !== (form.coverLetter ?? '')
  const questions = form.questions.filter(
    (q) => !q.demographic && q.type !== 'file' && q.role !== 'cover_letter' && q.role !== 'resume',
  )
  function save() {
    const answers = [...changes].map(([questionId, value]) => ({ questionId, value: value.length ? value : null }))
    open(
      'save_answers',
      {
        jobId: form.jobId,
        ...(answers.length ? { answers } : {}),
        ...(resume !== (form.resume?.id ?? '') ? { resumeId: resume || null } : {}),
        ...(letter !== (form.coverLetter ?? '') ? { coverLetter: letter || null } : {}),
      },
      'replace',
    )
  }
  return (
    <section className="space-y-4 p-4">
      <h3 className="font-semibold">{[form.title, form.company].filter(Boolean).join(' · ')}</h3>
      {form.note && <p className="text-muted-foreground">{form.note}</p>}
      <fieldset disabled={!editable(form.status)} className="space-y-4">
        {questions.map((q) => (
          <div className="space-y-1" key={q.id}>
            <p className="font-medium">
              {q.label}
              {q.required ? ' *' : ''}
            </p>
            {q.description && <p className="text-xs text-muted-foreground">{q.description}</p>}
            <Field
              label={q.label}
              type={q.type}
              max={q.maxLength}
              options={q.options?.map((o) => o.label)}
              value={changes.get(q.id) ?? q.answer?.value ?? ''}
              change={(value) => setChanges(new Map(changes).set(q.id, value))}
            />
          </div>
        ))}
        {!!form.resumes.length && (
          <label className="block">
            {t.cvs}
            <select className="mt-1 w-full" value={resume} onChange={(e) => setResume(e.target.value)}>
              <option value="">{t.default}</option>
              {form.resumes.map((cv) => (
                <option value={cv.id} key={cv.id}>
                  {cv.label}
                </option>
              ))}
            </select>
          </label>
        )}
        {showLetter ? (
          <label className="block">
            {t.letter}
            {letterQuestion?.required ? ' *' : ''}
            <textarea
              className="mt-1 w-full"
              rows={4}
              maxLength={20000}
              value={letter}
              onChange={(e) => setLetter(e.target.value)}
            />
          </label>
        ) : (
          editable(form.status) && (
            <button
              className="flex min-h-8 items-center gap-1 text-[13px] font-medium text-brand-strong hover:underline"
              onClick={() => setShowLetter(true)}
            >
              <Plus size={15} />
              {t.letter}
            </button>
          )
        )}
        {dirty ? (
          <Button primary onClick={save}>
            {t.save}
          </Button>
        ) : (
          canQueue && <QueueButton id={form.jobId} />
        )}
      </fieldset>
      {!dirty && canQueue && <p className="text-xs text-muted-foreground">{t.explain}</p>}
    </section>
  )
}
