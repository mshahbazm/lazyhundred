import { useRef, useState } from 'react'
import { usePlan } from '../live'
import { useContent } from '../../i18n'
import { failureText } from '../../i18n/failure'
import type { Profile } from '../../lib/types'
import { extractPdfText } from '../../lib/pdfText'
import * as account from '../../lib/account'
import * as api from '../../lib/api'
import { Button, Label, Textarea } from '../ui'

/** Below this, a PDF's text layer is empty or nearly so: a scan, which we don't read. */
const MIN_PDF_TEXT = 100

export function CoverLetterEditor({ profile }: { profile: Profile }) {
  const t = useContent('profile')
  const canDraft = !!usePlan().plan?.limits.dailyLetters
  const [text, setText] = useState(profile.coverLetter ?? '')
  const [savedText, setSavedText] = useState(profile.coverLetter ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const change = (value: string) => { setText(value); setSaved(false) }
  const run = async (action: () => Promise<void>) => {
    setBusy(true); setError(''); setSaved(false)
    try { await action() } catch (e) { setError(failureText(t, e)) }
    finally { setBusy(false) }
  }
  return <>
    <p className="m-0 text-sm leading-normal text-muted">{t.coverLetterHint}</p>
    <Label>{t.coverLetterTitle}
      <Textarea rows={14} value={text} disabled={busy} placeholder={t.coverLetterPlaceholder}
        onChange={(e) => change(e.target.value)} />
    </Label>
    {canDraft && <p className="m-0 text-xs leading-normal text-muted">{t.coverLetterDraftHint}</p>}
    <div className="flex flex-wrap gap-2">
      <Button variant="ghost" disabled={busy} onClick={() => input.current?.click()}>{t.coverLetterUpload}</Button>
      {/* Our backend writes the draft: a general letter, from the saved profile and letter. */}
      {canDraft && <Button variant="ghost" disabled={busy} onClick={() => void run(async () => {
        try {
          const { letter } = await api.writeCoverLetter({})
          if (!letter.trim()) throw new Error(t.coverLetterEmpty)
          change(letter)
        } catch (e) {
          if (e instanceof api.ApiFailure && e.fields?.profile) throw new Error(t.coverLetterNeedProfile)
          throw e
        }
      })}>{busy ? t.coverLetterWorking : t.coverLetterGenerate}</Button>}
    </div>
    <input ref={input} type="file" accept="application/pdf,text/plain,.txt" className="hidden"
      onChange={(e) => {
        const file = e.target.files?.[0]; e.target.value = ''
        if (!file) return
        void run(async () => {
          if (file.size > 5 * 1024 * 1024) throw new Error(t.coverLetterFileLimit)
          // A PDF's own text layer only: a scan has none, and is pasted instead.
          const isPdf = /\.pdf$/i.test(file.name) || file.type === 'application/pdf'
          const value = isPdf ? await extractPdfText(await file.arrayBuffer()) : await file.text()
          if (value.trim().length < (isPdf ? MIN_PDF_TEXT : 1)) throw new Error(t.coverLetterEmpty)
          change(value)
        })
      }} />
    <Button disabled={busy || text === savedText} onClick={() => void run(async () => {
      await account.update('profile', (current) => ({ ...current, coverLetter: text }))
      setSavedText(text); setSaved(true)
    })}>{t.coverLetterSave}</Button>
    <p role="status" className="m-0 text-xs text-muted">{saved ? t.savedToast : text !== savedText ? t.coverLetterUnsaved : ''}</p>
    {error && <p role="alert" className="m-0 text-sm text-bad">{error}</p>}
  </>
}
