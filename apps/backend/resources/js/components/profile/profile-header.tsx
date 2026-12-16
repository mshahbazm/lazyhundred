/**
 * The top of the profile: who it is, how much of it is filled in, and what is still missing (each a jump to
 * the tab that holds it). It shows on every page of the Profile place. The photo is only there when the person
 * has added one (on the Profile page, "Add a photo" does it); the checks only read the document.
 */
import { CameraIcon, PlusIcon } from 'lucide-react'
import { useRef } from 'react'
import { toProfilePhoto } from '@/components/profile/sections'
import type { ProfileTab } from '@/components/profile/profile-tabs'
import { useT } from '@/i18n'
import type { Profile } from '@/types/profile'

export function ProfileHeader({
  p,
  onOpen,
  onPhoto,
}: {
  p: Profile
  onOpen: (tab: ProfileTab) => void
  /** Present where the photo can be changed (the Profile page itself). */
  onPhoto?: (photo: string) => void
}) {
  const t = useT().profile
  const file = useRef<HTMLInputElement>(null)
  const id = p.identity
  const checks: { done: boolean; label: string; tab: ProfileTab }[] = [
    { done: Boolean(id.firstName && id.email && id.phone), label: t.aboutTitle, tab: 'basics' },
    { done: Boolean(p.headline && p.summary), label: `${t.headline} · ${t.summary}`, tab: 'basics' },
    { done: p.languages.length > 0, label: t.languagesTitle, tab: 'basics' },
    { done: p.work.length > 0, label: t.workTitle, tab: 'experience' },
    { done: p.education.length > 0, label: t.educationTitle, tab: 'experience' },
    { done: p.skills.length > 0, label: t.skillsTitle, tab: 'experience' },
    { done: Boolean(p.coverLetter?.trim()), label: t.coverLetterTitle, tab: 'letter' },
  ]
  const done = checks.filter((c) => c.done).length
  const missing = checks.filter((c) => !c.done)
  const name = [id.firstName, id.lastName].filter(Boolean).join(' ')
  const meta = [id.location || id.country, id.email, id.phone].filter(Boolean)

  return (
    <header className="mb-6 grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-3">
        <div className="flex min-w-0 items-center gap-4">
          {id.photo && <img src={id.photo} alt="" className="size-16 shrink-0 rounded-2xl border object-cover" />}
          <div className="min-w-0">
            <h1 className="text-2xl font-semibold tracking-tight">{name || t.title}</h1>
            {p.headline && <p className="mt-0.5">{p.headline}</p>}
            {meta.length > 0 && <p className="mt-0.5 text-sm text-muted-foreground">{meta.join('  ·  ')}</p>}
            {onPhoto && (
              <>
                <button
                  type="button"
                  onClick={() => file.current?.click()}
                  className="mt-1.5 inline-flex items-center gap-1 text-sm font-medium text-brand-strong underline-offset-4 outline-none hover:underline focus-visible:underline"
                >
                  <CameraIcon className="size-3.5" aria-hidden="true" />
                  {id.photo ? t.changePhoto : t.addPhoto}
                </button>
                <input
                  ref={file}
                  type="file"
                  accept="image/*"
                  className="sr-only"
                  tabIndex={-1}
                  onChange={async (e) => {
                    const picked = e.target.files?.[0]
                    e.target.value = ''
                    if (picked) onPhoto(await toProfilePhoto(picked).catch(() => ''))
                  }}
                />
              </>
            )}
          </div>
        </div>
        <div className="flex items-center gap-3 text-sm">
          <div
            role="progressbar"
            aria-valuemin={0}
            aria-valuemax={checks.length}
            aria-valuenow={done}
            className="h-1.5 w-36 overflow-hidden rounded-full bg-muted"
          >
            <div
              className="h-full rounded-full bg-brand transition-[width] duration-500"
              style={{ width: `${(done / checks.length) * 100}%` }}
            />
          </div>
          <span className="text-muted-foreground tabular-nums">
            {missing.length === 0 ? t.progressDone : t.progressOf(done, checks.length)}
          </span>
        </div>
      </div>
      {missing.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-sm text-muted-foreground">{t.progressLead}</span>
          {missing.map((c) => (
            <button
              key={c.label}
              type="button"
              onClick={() => onOpen(c.tab)}
              className="inline-flex items-center gap-1 rounded-full border bg-background px-2.5 py-1 text-xs font-medium text-foreground/80 outline-none transition-colors hover:border-brand hover:text-brand-strong focus-visible:ring-3 focus-visible:ring-ring/50"
            >
              <PlusIcon className="size-3" aria-hidden="true" />
              {c.label}
            </button>
          ))}
        </div>
      )}
    </header>
  )
}
