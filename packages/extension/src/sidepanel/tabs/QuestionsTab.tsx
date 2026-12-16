import { useEffect, useState } from 'react'
import { useAccount } from '../hooks'
import { useContent } from '../../i18n'
import { normalizeQuestion, needsContext, savedQuestion } from '../../lib/questions'
import { BankAnswer, uid } from '../../lib/types'
import * as account from '../../lib/account'
import { Button, Rows, Textarea } from '../ui'

// "What I know about you": each entry reads as a statement (the polished
// sentence our backend writes after a save), with the original question as
// small print. The user edits the RAW answer — the truth source — and the
// backend drops the old polish and writes a new one from it.

/** About how long our backend takes to polish a saved answer: the list asks the API again then. */
const POLISH_WAIT_MS = 8000

/** `bank` = what we already know about you. `pending` = what a form asked
 *  that we could not answer. Two different jobs, so Profile shows them as
 *  two tabs rather than one scroll. */
export function QuestionsTab({ view }: { view: 'bank' | 'pending' }) {
  const t = useContent('questions')
  const [pending] = useAccount('pendingQuestions')
  const [bank] = useAccount('answerBank')
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [editing, setEditing] = useState<string | null>(null)
  const [editText, setEditText] = useState('')

  // The polished sentences arrive from the API: fresh on open, and again
  // shortly after a save (the backend polishes in the background).
  useEffect(() => {
    if (view === 'bank') void account.load('answerBank').catch(() => undefined)
  }, [view])
  const reloadSoon = () =>
    void setTimeout(() => void account.load('answerBank').catch(() => undefined), POLISH_WAIT_MS)

  // The background writes this bank constantly (form saves) —
  // every mutation must run against the live list, never this render's copy.
  const answerPending = (id: string) => {
    const q = pending.find((p) => p.id === id)
    const answer = (drafts[id] ?? '').trim()
    if (!q || !answer) return
    const norm = normalizeQuestion(q.questionRaw)
    void account
      .update('answerBank', (b) => {
        const existing = b.find((a) => {
          const raw = savedQuestion(a)
          return raw !== undefined && normalizeQuestion(raw) === norm &&
            (!needsContext(q.questionRaw) || a.answeredForJobUrl === q.jobUrl)
        })
        if (existing) {
          return b.map((a) => (a.id === existing.id ? { ...a, exactQuestion: q.questionRaw, answeredForJobUrl: q.jobUrl, questionNorm: norm, answer, polished: undefined, lastUsedAt: Date.now() } : a))
        }
        const fresh: BankAnswer = {
          id: uid(), exactQuestion: q.questionRaw, answeredForJobUrl: q.jobUrl, questionNorm: norm, questionRaw: [q.questionRaw], answer,
          answerType: 'text', timesUsed: 0, lastUsedAt: Date.now(), sourceJobUrls: [q.jobUrl],
        }
        return [...b, fresh]
      })
      .then(reloadSoon)
    dismissPending(id)
  }

  const dismissPending = (id: string) =>
    void account.update('pendingQuestions', (p) => p.filter((x) => x.id !== id))

  const removeAnswer = (id: string) => void account.update('answerBank', (b) => b.filter((x) => x.id !== id))

  const saveEdit = (a: BankAnswer) => {
    const answer = editText.trim()
    if (!answer) return
    void account.update('answerBank', (b) => b.map((x) => (x.id === a.id ? { ...x, answer, polished: undefined } : x)))
    setEditing(null)
    reloadSoon()
  }

  const lede = 'm-0 text-[12.5px] leading-normal text-muted'
  const card = 'flex flex-col gap-[9px] rounded-card border border-line p-3'
  const blank = 'px-3 py-[26px] text-center text-[13px] text-faint'

  return (
    <>
      <p className={lede}>{view === 'pending' ? t.pendingLede : t.hint}</p>

      {view === 'pending' && pending.length === 0 && <div className={blank}>{t.noPending}</div>}
      {view === 'pending' &&
        pending.map((q) => (
          <div key={q.id} className={card}>
            <div className="text-[11px] text-faint">
              <a href={q.jobUrl} target="_blank" rel="noreferrer" className="text-accent hover:underline">
                {t.fromThisJob}
              </a>
            </div>
            <div className="text-[13.5px] leading-[1.4] font-semibold">{q.questionRaw}</div>
            <Textarea rows={2} className={'resize-y leading-normal'}
              placeholder={t.yourAnswerPlaceholder}
              value={drafts[q.id] ?? ''}
              onChange={(e) => setDrafts({ ...drafts, [q.id]: e.target.value })}
            />
            <div className="flex gap-1.5">
              <Button size="sm" onClick={() => answerPending(q.id)} disabled={!(drafts[q.id] ?? '').trim()}>
                {t.save}
              </Button>
              <Button variant="plain" size="sm" onClick={() => dismissPending(q.id)}>
                {t.dismiss}
              </Button>
            </div>
          </div>
        ))}

      {view === 'bank' && bank.length === 0 && <div className={blank}>{t.emptyState}</div>}

      {view === 'bank' && bank.length > 0 && (
        <Rows>
          {[...bank]
            .sort((a, b) => b.lastUsedAt - a.lastUsedAt)
            .map((a) => (
              <div key={a.id} className="block border-b border-line px-3 py-[11px] last:border-b-0">
                {editing === a.id ? (
                  <div className="flex flex-col gap-[9px]">
                    <div className="text-[11px] text-faint">{t.askedAs(a.questionRaw[0] ?? '')}</div>
                    <Textarea
                      rows={3}
                      autoFocus
                      value={editText}
                      onChange={(e) => setEditText(e.target.value)}
                    />
                    <div className="flex gap-1.5">
                      <Button size="sm" onClick={() => saveEdit(a)} disabled={!editText.trim()}>
                        {t.save}
                      </Button>
                      <Button variant="plain" size="sm" onClick={() => setEditing(null)}>
                        {t.cancel}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <>
                    {/* The polished sentence reads as the answer; the question it
                        came from is small print. */}
                    <div className="text-[13.5px] font-semibold">{a.polished ?? a.answer}</div>
                    <div className="mt-[3px] flex items-baseline gap-2">
                      <span className="flex-1 text-[11.5px] text-muted">{t.askedAs(a.questionRaw[0] ?? '')}</span>
                      {a.timesUsed > 0 && (
                        <span className="rounded-[5px] bg-hover px-[7px] py-[2.5px] text-[11px] whitespace-nowrap text-muted">
                          {t.timesUsed(a.timesUsed)}
                        </span>
                      )}
                      <Button variant="link" onClick={() => { setEditing(a.id); setEditText(a.answer) }}>
                        {t.edit}
                      </Button>
                      <Button variant="link" className="text-faint" onClick={() => removeAnswer(a.id)}>
                        {t.remove}
                      </Button>
                    </div>
                  </>
                )}
              </div>
            ))}
        </Rows>
      )}
    </>
  )
}
