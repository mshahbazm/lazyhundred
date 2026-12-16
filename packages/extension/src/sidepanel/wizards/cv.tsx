// Uploading a CV, the one way every place in the panel does it (the "Start
// with your CV" card, the profile wizard's CV door, Profile's "add from a
// newer CV", the CVs tab): the same API call as the dashboard. Our backend
// then reads it into the profile, and lib/account's awaitReading follows
// that. The extension reads no CV itself.

import type { ResumeStatus } from '@lazyhundred/shared'
import { useContent } from '../../i18n'
import { cn } from '../../lib/cn'
import { bytesToBase64, uid } from '../../lib/types'
import * as account from '../../lib/account'

/** Uploads the PDF as a CV (the default when there is none) and returns the id the API gave it. */
export async function uploadCv(file: File): Promise<string> {
  const dataBase64 = bytesToBase64(await file.arrayBuffer())
  const saved = await account.add('resumes', (resumes) => ({
    id: uid(),
    label: file.name.replace(/\.pdf$/i, ''),
    fileName: file.name,
    tags: [],
    isDefault: resumes.every((r) => !r.isDefault),
    createdAt: Date.now(),
    source: 'uploaded' as const,
    dataBase64,
  }))
  return saved.id
}

/** Uploads a CV and waits while our backend reads it; resolves with where the reading stands. */
export async function uploadAndRead(file: File): Promise<ResumeStatus | undefined> {
  return account.awaitReading(await uploadCv(file))
}

/** One line saying where our reading of an uploaded CV is; nothing once it is done. */
export function CvReading({ status, className }: { status: ResumeStatus | undefined; className?: string }) {
  const t = useContent('resumes')
  if (status === 'learning') {
    return (
      <div className={cn('flex items-center gap-1.5 text-[11.5px] text-muted', className)}>
        <span className="size-3 shrink-0 animate-spin rounded-full border-2 border-line border-t-accent" aria-hidden />
        {t.cvReading}
      </div>
    )
  }
  if (status === 'pending') return <div className={cn('text-[11.5px] text-muted', className)}>{t.cvReadSoon}</div>
  if (status === 'failed') return <div className={cn('text-[11.5px] text-faint', className)}>{t.cvReadFailed}</div>
  return null
}
