/**
 * /app/profile: the whole profile, the same document the extension edits. Sections of fields over one
 * draft, saved together from the top bar (with the version it was loaded at, so a save from elsewhere is
 * never overwritten unasked). Each save comes back to this page with the saved profile. The page reads like a CV;
 * each editor puts its changes into that draft.
 *
 * It is also where a new person starts: the profile wizard (components/profile/guided-start.tsx). A guest
 * gets its step 1, making the account (Google or LinkedIn), and nothing else: no editor, nothing to
 * save. Signing in there comes back here, where an empty profile goes on with steps 2–5 (the first offers
 * to read their CV) and an account that already has a profile opens the full editor.
 *
 * A CV uploaded in the wizard is watched here (the newest CV comes as `cv`): while we read it, the page asks
 * for `cv` and `profile` again every few seconds, and the profile it filled is taken in under the person's
 * own changes (draft.takeNewer), in the wizard or in the editor if they skipped to it.
 */
import { Link, router } from '@inertiajs/react'
import { useEffect, useState } from 'react'
import { Flash, flash } from '@/components/app/flash'
import { InlineError, Spinner } from '@/components/app/page'
import { AddedBanner } from '@/components/app/cv'
import { ShellBarActions } from '@/components/app/shell-slots'
import { useProfileDraft, type ProfileDraft } from '@/components/profile/draft'
import { ProfileOverview } from '@/components/profile/overview'
import { useReloadWhile } from '@/lib/reload'
import type { SignInProvider } from '@/components/app/sign-in-form'
import { AccountStep, GuidedStart } from '@/components/profile/guided-start'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useT } from '@/i18n'
import { pageHref, useMaybeMe } from '@/lib/me'
import type { SavedProfile as Profile, UploadedResume } from '@/types/account'
import { hasProfileContent } from '@/types/profile'

/**
 * The saved profile and the newest uploaded CV; a guest's page carries the sign-in form's props instead
 * (handlers/signin FormProps), for the wizard's first step.
 */
type Props = { profile: Profile | null; cv?: UploadedResume | null; providers?: SignInProvider[] }

export default function ProfilePage({ profile, cv = null, providers = [] }: Props) {
  if (!useMaybeMe()) return <AccountStep providers={providers} />
  return (
    <>
      <ProfileEditor saved={profile} latestCv={cv} />
      <Flash />
    </>
  )
}

/** Asks before leaving the page (or the tab) with changes not saved. */
function useLeaveWarning(dirty: boolean, warning: string) {
  useEffect(() => {
    if (!dirty) return
    const beforeUnload = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', beforeUnload)
    // Only a visit to another page asks; the page's own saves come back here.
    const stop = router.on('before', (event) => {
      const leaving =
        event.detail.visit.method === 'get' && event.detail.visit.url.pathname !== window.location.pathname
      if (leaving && !window.confirm(warning)) event.preventDefault()
    })
    return () => {
      window.removeEventListener('beforeunload', beforeUnload)
      stop()
    }
  }, [dirty, warning])
}

function ProfileEditor({ saved, latestCv }: { saved: Profile | null; latestCv: UploadedResume | null }) {
  const messages = useT()
  const t = messages.profile
  const cv = new URLSearchParams(window.location.search).get('cv')
  const builder = pageHref('/cvs/new') + (cv && cv !== 'new' ? '?template=' + encodeURIComponent(cv) : '')
  const draft = useProfileDraft(saved)
  // An empty profile starts with the guided steps, until they're done or skipped.
  const [guided, setGuided] = useState(() => !hasProfileContent(draft.doc))

  // The CV uploaded in the wizard, watched while we read it into the profile.
  const [watching, setWatching] = useState<string | null>(null)
  const status = watching && latestCv?.id === watching ? latestCv.status : null
  const { slow } = useReloadWhile(status === 'learning', ['cv', 'profile'])
  useEffect(() => {
    if (watching && saved) draft.takeNewer(saved)
  }, [saved?.version])

  useLeaveWarning(draft.dirty, t.leaveWarning)

  // Return only after React has committed the clean draft and removed its leave warning.
  const [completed, setCompleted] = useState(false)
  useEffect(() => {
    if (completed && !draft.dirty) router.visit(builder)
  }, [completed, draft.dirty, builder])

  const save = async () => {
    if (await draft.save()) flash(t.savedToast)
  }

  return (
    <>
      <ConflictDialog draft={draft} />
      {guided ? (
        <GuidedStart
          draft={draft}
          latestCv={latestCv}
          reading={{ status, slow }}
          onUploaded={setWatching}
          onDone={(completed) => {
            if (cv && completed) setCompleted(true)
            else setGuided(false)
          }}
        />
      ) : (
        <div className="mx-auto max-w-[46rem] sm:pt-4">
          {draft.dirty && (
            <ShellBarActions>
              <SaveBar draft={draft} onSave={save} />
            </ShellBarActions>
          )}
          {cv && !draft.dirty && (
            <Button className="mb-4" render={<Link href={builder} />} nativeButton={false}>
              {messages.cvs.designTitle}
            </Button>
          )}
          <AddedBanner cv={latestCv} />
          <InlineError error={draft.error} />
          <ProfileOverview draft={draft} />
        </div>
      )}
    </>
  )
}

/** In the top bar: whether there is something to save, and the buttons to save or drop it. */
function SaveBar({ draft, onSave }: { draft: ProfileDraft; onSave: () => void }) {
  const t = useT().profile
  return (
    <div className="flex items-center gap-2">
      <span className="hidden items-center gap-1.5 text-sm text-muted-foreground sm:flex">
        <span className="size-1.5 rounded-full bg-warning" aria-hidden="true" />
        {t.unsaved}
      </span>
      <Button size="sm" variant="ghost" disabled={draft.saving} onClick={draft.discard}>
        {t.discard}
      </Button>
      <Button size="sm" onClick={onSave} disabled={draft.saving}>
        {draft.saving && <Spinner />}
        {t.save}
      </Button>
    </div>
  )
}

function ConflictDialog({ draft }: { draft: ProfileDraft }) {
  const t = useT().profile
  const [busy, setBusy] = useState<'mine' | 'newest' | null>(null)
  const [error, setError] = useState<unknown>(null)
  const run = (which: 'mine' | 'newest') => async () => {
    setBusy(which)
    setError(null)
    try {
      if (which === 'mine') {
        await draft.saveOverNewest()
        flash(t.savedToast)
      } else await draft.loadNewest()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(null)
    }
  }
  return (
    <Dialog open={draft.conflict} onOpenChange={(open) => !open && draft.closeConflict()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t.conflictTitle}</DialogTitle>
          <DialogDescription>{t.conflictBody}</DialogDescription>
        </DialogHeader>
        <InlineError error={error} />
        <DialogFooter>
          <Button variant="outline" disabled={busy !== null} onClick={run('newest')}>
            {busy === 'newest' && <Spinner />}
            {t.conflictLoadNewest}
          </Button>
          <Button disabled={busy !== null} onClick={run('mine')}>
            {busy === 'mine' && <Spinner />}
            {t.conflictKeepMine}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
