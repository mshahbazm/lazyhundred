/**
 * /app/profile/answers: the answer bank and the questions waiting for an answer, part of the profile (Profile ›
 * Answers, with tabs between the two). Waiting questions are answered
 * here (the answer joins the bank, the question leaves) or dismissed; saved answers can be searched,
 * edited and deleted. Signed in here, the person sees all of theirs, demographic ones included; AI apps
 * never do (the server's rule). A guest is asked to sign in.
 */
import {
  MessageSquareTextIcon,
  PencilIcon,
  SearchIcon,
  ShieldCheckIcon,
  Trash2Icon,
} from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { Confirm } from '@/components/app/confirm'
import { CheckRow } from '@/components/profile/fields'
import { Flash, flash } from '@/components/app/flash'
import { ShellCrumbs } from '@/components/app/shell-slots'
import { ProfileHeader } from '@/components/profile/profile-header'
import { ProfileTabs, tabHref, type ProfileTab } from '@/components/profile/profile-tabs'
import { router } from '@inertiajs/react'
import { normalizeProfile } from '@/types/profile'
import type { SavedProfile } from '@/types/account'
import { EmptyState, InlineError, SignInEmpty, Spinner } from '@/components/app/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { useLocale, useT } from '@/i18n'
import { errorMessage, useAction } from '@/lib/actions'
import { shortDate } from '@/lib/format'
import { useMaybeMe } from '@/lib/me'
import type { Answer, AnswerType, PendingQuestion } from '@/types/account'

/** "boards.greenhouse.io" from a job page address. */
function host(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, '')
  } catch {
    return url
  }
}

export default function AnswersPage({
  answers,
  pending,
  profile = null,
}: {
  answers: Answer[]
  pending: PendingQuestion[]
  profile?: SavedProfile | null
}) {
  const t = useT().answers
  const guest = !useMaybeMe()
  const doc = useMemo(() => normalizeProfile(profile?.data), [profile])
  return (
    <>
      <ShellCrumbs crumbs={[{ label: t.title }]} />
      {!guest && <ProfileHeader p={doc} onOpen={(tab: ProfileTab) => router.visit(tabHref(tab))} />}
      <ProfileTabs current="answers">
        <div className="mb-4">
          <h2 className="text-base font-semibold tracking-tight">{t.title}</h2>
          <p className="mt-0.5 text-sm text-muted-foreground">{t.description}</p>
        </div>
        {guest ? (
          <SignInEmpty icon={<MessageSquareTextIcon />} title={t.guestTitle} description={t.guestBody} />
        ) : (
          <Answers answers={answers} pending={pending} />
        )}
      </ProfileTabs>
    </>
  )
}

function Answers({ answers, pending }: { answers: Answer[]; pending: PendingQuestion[] }) {
  const t = useT().answers
  // Opens on what needs doing: the waiting questions when there are any.
  const [tab, setTab] = useState<'waiting' | 'saved' | null>(null)
  const current = tab ?? (pending.length > 0 ? 'waiting' : 'saved')
  const count = (n: number) =>
    n ? <Badge className="border-transparent bg-tint text-muted-foreground tabular-nums">{n}</Badge> : null

  return (
    <>
      <Tabs value={current} onValueChange={(v) => setTab(v as 'waiting' | 'saved')} className="gap-6">
        <TabsList>
          <TabsTrigger value="waiting" className="px-3">
            {t.waitingTab}
            {count(pending.length)}
          </TabsTrigger>
          <TabsTrigger value="saved" className="px-3">
            {t.savedTab}
            {count(answers.length)}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="waiting">
          {pending.length === 0 ? (
            <EmptyState mood="excited" title={t.waitingEmpty} description={t.waitingEmptyBody} />
          ) : (
            <ul className="grid gap-4">
              {pending.map((q) => (
                <PendingCard key={q.id} question={q} />
              ))}
            </ul>
          )}
        </TabsContent>
        <TabsContent value="saved">
          <SavedAnswers answers={answers} />
        </TabsContent>
      </Tabs>
      <Flash />
    </>
  )
}

// ── Waiting questions ──

/** What a question's answer is typed as: the API's answer types, from the field it was met on. */
function answerTypeFor(q: PendingQuestion): 'text' | 'select' | 'boolean' | 'number' {
  if (q.type === 'boolean') return 'boolean'
  if (q.type === 'number') return 'number'
  if ((q.type === 'select' || q.type === 'multiselect') && q.options?.length) return 'select'
  return 'text'
}

function PendingCard({ question: q }: { question: PendingQuestion }) {
  const t = useT().answers
  const tAll = useT()
  const id = useId()
  const answer = useAction(
    (input: { id: string; answer: string; answerType: AnswerType; forThisJobOnly?: boolean }) => {
      const { id, ...data } = input
      return { method: 'post' as const, url: `/waiting-questions/${id}/answer`, data }
    },
  )
  const dismiss = useAction((id: string) => ({ method: 'delete' as const, url: `/waiting-questions/${id}` }))
  const [value, setValue] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const [thisJobOnly, setThisJobOnly] = useState(false)
  const type = answerTypeFor(q)
  const multi = q.type === 'multiselect' && Boolean(q.options?.length)
  // Several choices are sent comma-separated, each one's exact label (the server's rule).
  const text = multi ? picked.join(', ') : value

  const choices = type === 'boolean' ? [t.yes, t.no] : (q.options ?? [])

  return (
    <li className="rounded-2xl border bg-card p-5 sm:p-6">
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          answer.mutate(
            { id: q.id, answer: text.trim(), answerType: type, forThisJobOnly: thisJobOnly || undefined },
            { onSuccess: () => flash(t.answered) },
          )
        }}
      >
        <div className="space-y-1">
          <Label htmlFor={id} className="text-base leading-snug font-semibold">
            {q.question}
          </Label>
          {q.jobUrl && (
            <a
              href={q.jobUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="block w-fit text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
            >
              {t.metOn(host(q.jobUrl))}
            </a>
          )}
        </div>
        {multi ? (
          <div className="grid gap-2 sm:grid-cols-2">
            {q.options!.map((option) => (
              <CheckRow
                key={option}
                checked={picked.includes(option)}
                onChange={(on) => setPicked(on ? [...picked, option] : picked.filter((x) => x !== option))}
              >
                {option}
              </CheckRow>
            ))}
          </div>
        ) : type === 'select' || type === 'boolean' ? (
          <Select
            items={choices.map((c) => ({ value: c, label: c }))}
            value={value || null}
            onValueChange={(v) => setValue(typeof v === 'string' ? v : '')}
          >
            <SelectTrigger id={id} className="w-full sm:max-w-sm">
              <SelectValue placeholder={t.yourAnswer} />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false} className="max-h-72">
              {choices.map((c) => (
                <SelectItem key={c} value={c}>
                  {c}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : type === 'number' ? (
          <Input
            id={id}
            type="number"
            inputMode="decimal"
            className="sm:max-w-48"
            value={value}
            placeholder={t.yourAnswer}
            onChange={(e) => setValue(e.target.value)}
          />
        ) : (
          <Textarea
            id={id}
            rows={3}
            value={value}
            placeholder={t.answerPlaceholder}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
        {q.jobUrl && (
          <div className="w-fit">
            <CheckRow checked={thisJobOnly} onChange={setThisJobOnly}>
              {t.onlyThisJob}
            </CheckRow>
          </div>
        )}
        <InlineError error={answer.error ?? dismiss.error} />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="ghost"
            disabled={dismiss.isPending || answer.isPending}
            onClick={() =>
              dismiss.mutate(q.id, {
                onSuccess: () => flash(t.dismissed),
                onError: (e) => flash(errorMessage(tAll, e), { failed: true }),
              })
            }
          >
            {dismiss.isPending && <Spinner />}
            {t.dismiss}
          </Button>
          <Button type="submit" disabled={!text.trim() || answer.isPending || dismiss.isPending}>
            {answer.isPending && <Spinner />}
            {t.saveAnswer}
          </Button>
        </div>
      </form>
    </li>
  )
}

// ── Saved answers ──

function SavedAnswers({ answers }: { answers: Answer[] }) {
  const t = useT().answers
  const [query, setQuery] = useState('')
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return answers
    return answers.filter((a) =>
      [a.question, a.answer, a.polished ?? '', ...a.phrasings].some((s) => s.toLowerCase().includes(q)),
    )
  }, [answers, query])

  if (answers.length === 0)
    return <EmptyState mood="wink" title={t.savedEmpty} description={t.savedEmptyBody} />

  return (
    <div className="grid gap-4">
      <div className="relative sm:max-w-sm">
        <SearchIcon
          className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          aria-label={t.search}
          placeholder={t.search}
          className="pl-8"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
      </div>
      {shown.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">{t.noMatches(query.trim())}</p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-2xl border bg-card">
          {shown.map((a) => (
            <AnswerRow key={a.id} answer={a} />
          ))}
        </ul>
      )}
      <p className="flex items-start gap-2 text-sm text-muted-foreground">
        <ShieldCheckIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        {t.privateNote}
      </p>
    </div>
  )
}

function AnswerRow({ answer: a }: { answer: Answer }) {
  const t = useT().answers
  const { locale } = useLocale()
  const remove = useAction((id: string) => ({ method: 'delete' as const, url: `/answers/${id}` }))
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const meta = [
    t.used(a.timesUsed) + (a.lastUsedAt ? ` (${t.lastUsed(shortDate(locale, a.lastUsedAt))})` : ''),
    a.forJobUrl && t.onlyFor(host(a.forJobUrl)),
  ]
    .filter(Boolean)
    .join('. ')
  return (
    <li className="flex items-start gap-3 px-5 py-4">
      <div className="min-w-0 flex-1 space-y-1">
        <p className="font-medium text-pretty">{a.question}</p>
        <p className="line-clamp-3 text-sm whitespace-pre-wrap text-foreground/80">{a.polished || a.answer}</p>
        <p className="text-xs text-muted-foreground">{meta}</p>
      </div>
      <div className="flex shrink-0 gap-1">
        <Button variant="ghost" size="icon-sm" aria-label={`${t.edit}: ${a.question}`} onClick={() => setEditing(true)}>
          <PencilIcon />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground hover:text-destructive"
          aria-label={`${t.delete}: ${a.question}`}
          onClick={() => setDeleting(true)}
        >
          <Trash2Icon />
        </Button>
      </div>
      <EditAnswer answer={a} open={editing} onOpenChange={setEditing} />
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        title={t.deleteTitle}
        description={t.deleteBody}
        confirm={t.delete}
        onConfirm={async () => {
          await remove.mutateAsync(a.id)
          flash(t.deleted)
        }}
      />
    </li>
  )
}

function EditAnswer({
  answer: a,
  open,
  onOpenChange,
}: {
  answer: Answer
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const words = useT()
  const t = words.answers
  const update = useAction((input: { id: string; answer: string; polished?: string | null }) => {
    const { id, ...data } = input
    return { method: 'patch' as const, url: `/answers/${id}`, data }
  })
  const [text, setText] = useState(a.answer)
  const [polished, setPolished] = useState(a.polished ?? '')
  const changed = text !== a.answer || polished !== (a.polished ?? '')
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        onOpenChange(next)
        if (next) {
          setText(a.answer)
          setPolished(a.polished ?? '')
          update.reset()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            update.mutate(
              // A changed answer drops an untouched cleaner version (the server's rule): it described the old answer.
              { id: a.id, answer: text, ...(polished !== (a.polished ?? '') && { polished: polished.trim() || null }) },
              {
                onSuccess: () => {
                  flash(t.updated)
                  onOpenChange(false)
                },
              },
            )
          }}
        >
          <DialogHeader>
            <DialogTitle>{t.editTitle}</DialogTitle>
            <p className="text-sm text-muted-foreground">{a.question}</p>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor={`answer-${a.id}`}>{t.answerLabel}</Label>
            <Textarea id={`answer-${a.id}`} rows={4} value={text} onChange={(e) => setText(e.target.value)} />
          </div>
          <div className="grid gap-2">
            <Label htmlFor={`polished-${a.id}`}>{t.polishedLabel}</Label>
            <Textarea id={`polished-${a.id}`} rows={3} value={polished} onChange={(e) => setPolished(e.target.value)} />
            <p className="text-xs text-muted-foreground">{t.polishedHint}</p>
          </div>
          <InlineError error={update.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {words.common.cancel}
            </Button>
            <Button type="submit" disabled={update.isPending || !changed}>
              {update.isPending && <Spinner />}
              {t.save}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
