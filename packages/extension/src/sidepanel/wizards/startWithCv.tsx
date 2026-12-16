// "Start with your CV": the card the CVs tab shows while there is no
// profile. Uploading the PDF saves it as the first CV; our backend reads it
// into the profile, and the card follows that reading until the profile is
// there (or says why it isn't yet).
//
// The run lives in this module, not in a component, so there is one per panel:
// switching tabs or clicking again never starts a second upload.

import { useEffect, useRef, useSyncExternalStore } from 'react'
import type { ResumeStatus } from '@lazyhundred/shared'
import { useContent } from '../../i18n'
import { failureText } from '../../i18n/failure'
import { useAccount } from '../hooks'
import { Button } from '../ui'
import * as account from '../../lib/account'
import * as store from '../../lib/store'
import { clearResumeWanted, profileStarted } from '../../lib/types'
import { CvReading, uploadAndRead } from './cv'

type StartState = {
  busy: boolean
  /** Why the last upload failed (worded by failureText), or null. */
  error: unknown
  /** The last CV was read but gave no work, schooling, skills or headline. */
  empty: boolean
  /** Where the last CV's reading stands when it ended without a profile:
   *  pending (read once we have AI), failed, or still being read. */
  status: ResumeStatus | undefined
}

let state: StartState = { busy: false, error: null, empty: false, status: undefined }
/** Bumped on every sign-out, so a run can tell it outlived its person. */
let session = 0
const listeners = new Set<() => void>()

function setState(patch: Partial<StartState>) {
  state = { ...state, ...patch }
  listeners.forEach((l) => l())
}

/** Forget the last run. Called on sign-out, so the next person never sees it. */
export function resetStartWithCv(): void {
  session++
  setState({ busy: false, error: null, empty: false, status: undefined })
}

// The module outlives a sign-out (the panel stays open), so it listens for one.
store.onChange('auth', (auth) => {
  if (!auth) resetStartWithCv()
})

/** Uploads the CV and waits for our backend to read it into the profile. */
export async function startWithCv(file: File): Promise<void> {
  if (state.busy) return
  // A sign-out mid-run bumps `session`. From then on this run belongs to the
  // person who left, so it must not write anything into the next session.
  const mine = session
  const signedOut = () => session !== mine
  setState({ busy: true, error: null, empty: false, status: undefined })
  try {
    const status = await uploadAndRead(file)
    if (signedOut()) return
    if (status !== 'done') return setState({ status })
    // The reading is in the profile now (awaitReading loaded it).
    if (profileStarted(await account.get('profile'))) {
      // The help with a profile has been given: there is one.
      if (!signedOut()) await account.update('profile', clearResumeWanted)
    } else {
      setState({ empty: true })
    }
  } catch (e) {
    if (signedOut()) return
    setState({ error: e })
  } finally {
    // After a sign-out the reset already cleared `busy`, and a new run may
    // have started since; only the current run ends its own busy state.
    if (!signedOut()) setState({ busy: false })
  }
}

const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function useStartWithCv(): StartState {
  return useSyncExternalStore(subscribe, () => state)
}

/** The card. Uploading the CV is the main way (our backend reads it); filling
 *  the profile by hand is the other (the profile wizard's basics). */
export function StartWithCv({
  note,
  onFillByHand,
}: {
  /** An extra line under the button (the CVs tab says what comes after). */
  note?: string
  onFillByHand: () => void
}) {
  const t = useContent('home')
  const [resumes] = useAccount('resumes')
  const run = useStartWithCv()
  const fileRef = useRef<HTMLInputElement>(null)
  // A CV uploaded earlier (here or on the website) may still wait on its reading.
  const waiting = resumes.find((r) => r.source === 'uploaded' && (r.status === 'pending' || r.status === 'learning'))
  const status = run.status ?? waiting?.status

  useEffect(() => {
    void account.followReadings().catch((e) => console.warn('[shortlisted] CV reading:', e))
  }, [])

  return (
    <div className="flex w-full flex-col gap-[3px] rounded-xl border border-line bg-gradient-to-b from-accent-soft to-bg p-3.5">
      <span className="text-base leading-[1.25] font-[650] tracking-[-0.01em]">{t.startTitle}</span>
      <span className="mb-3 text-[12.5px] leading-normal text-muted">{run.busy ? t.startReading : t.startSub}</span>
      <Button size="lg" disabled={run.busy} onClick={() => fileRef.current?.click()}>
        {run.busy ? t.startReadingButton : t.startCta}
      </Button>
      {note && !run.busy && <p className="mt-2 mb-0 text-[12.5px] leading-normal text-muted">{note}</p>}
      {!run.busy && <CvReading status={status} className="my-1 text-[13px]" />}
      {run.error != null && <p className="my-1 text-[13px] text-bad">{failureText(t, run.error)}</p>}
      {run.empty && <p className="my-1 text-[13px] text-muted">{t.startEmpty}</p>}
      {!run.busy && (
        <div className="mt-2 flex flex-wrap items-center justify-center gap-x-4 gap-y-1">
          <Button variant="link" onClick={onFillByHand}>{t.startByHand}</Button>
        </div>
      )}
      <input
        ref={fileRef}
        type="file"
        accept="application/pdf"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0]
          if (f) void startWithCv(f)
          e.target.value = ''
        }}
      />
    </div>
  )
}
