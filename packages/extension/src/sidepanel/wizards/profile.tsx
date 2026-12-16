// The profile wizard: a first profile, the way the dashboard's profile wizard
// starts one. Upload a CV (our backend reads it into the profile, and `review`
// shows what it found) or fill in the basics by hand; then the quick answers.
// Opened from the "Start with your CV" card's "fill it in by hand" (straight
// onto the basics), and from the Profile tab while the account still asks for
// help with its profile (the App router decides that).

import { useMemo, useRef } from 'react'

import { useContent } from '../../i18n'
import { useAccount } from '../hooks'
import type { ResumeStatus } from '@lazyhundred/shared'
import { BigChoice, Button } from '../ui'
import { StepFrame, Actions, ErrLine, Spinner, WizardShell, useWizard, wizard, type Step } from '../wizard'
import { clearResumeWanted } from '../../lib/types'
import * as account from '../../lib/account'
import { WizCtx, answersStep, reviewStep } from './steps'
import { CvReading, uploadAndRead } from './cv'

interface ProfileState {
  /** Where our backend's reading of the uploaded CV stands. */
  cvStatus?: ResumeStatus
}

interface ProfileCtx extends WizCtx {
  /** Close without marking the help given (the CV is read later). */
  close: () => void
}

const door: Step<ProfileState, ProfileCtx> = {
  view: ({ api, ctx }) => (
    <StepFrame title={ctx.t.buildTitle} lead={ctx.t.buildLead}>
      <div className="flex flex-col gap-2.5">
        <BigChoice title={<>{ctx.t.buildHaveResumeTitle}</>} sub={<>{ctx.t.buildHaveResumeSub}</>} onClick={() => api.goto('upload')} />
        <BigChoice title={<>{ctx.t.buildByHandTitle}</>} sub={<>{ctx.t.buildByHandSub}</>} onClick={() => api.goto('review')} />
      </div>
    </StepFrame>
  ),
}

// Upload the PDF. When it can't be read now (the server has no AI yet) or at
// all, the step says so and lets them go: the profile fills in once it is
// read, or by hand.
const upload: Step<ProfileState, ProfileCtx> = {
  view: ({ api, ctx }) => {
    const fileRef = useRef<HTMLInputElement>(null)
    const read = api.state.cvStatus
    return (
      <StepFrame title={ctx.t.pasteTitle} lead={ctx.t.pasteLead}>
        <BigChoice
          title={<>{api.busy && <Spinner />}{api.busy ? ctx.t.readingCv : ctx.t.uploadPdf}</>}
          sub={<>{api.busy ? ctx.t.readingCloudSub : ctx.t.uploadSubIdle}</>}
          disabled={api.busy}
          onClick={() => fileRef.current?.click()}
        />
        <input
          ref={fileRef}
          type="file"
          accept="application/pdf"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0]
            e.target.value = ''
            if (!f) return
            void api.run(async () => {
              const cvStatus = await uploadAndRead(f)
              if (cvStatus === 'done') api.goto('review')
              return { cvStatus }
            })
          }}
        />
        {!api.busy && <CvReading status={read} className="mt-2.5 text-[13px]" />}
        <ErrLine msg={api.error} />
        {read && read !== 'done' && !api.busy && (
          <Actions>
            <Button onClick={ctx.close}>{ctx.t.continue}</Button>
          </Actions>
        )}
      </StepFrame>
    )
  },
}

const steps = { door, upload, review: reviewStep<ProfileState>('answers'), answers: answersStep<ProfileState>() }

/** `entry`: `door` (CV or by hand) or `review` (straight onto the basics). */
export function ProfileWizard({ entry, onDone }: { entry: 'door' | 'review'; onDone: () => void }) {
  const t = useContent('onboarding')
  // Loaded before the steps draw, so the basics show the saved profile.
  const [, , loaded] = useAccount('profile')

  const ctx: ProfileCtx = {
    t,
    finish: () => {
      // Help delivered: clear the flag so the wizard stops offering itself.
      void account.update('profile', clearResumeWanted)
      onDone()
    },
    close: onDone,
  }

  const wz = useMemo(() => wizard<ProfileState, ProfileCtx>(entry, steps), [entry])
  const { view, canBack, busy, back } = useWizard(wz, ctx, {})
  // Back on the first step leaves the wizard, so it never holds anyone in it.
  return (
    <WizardShell canBack disabled={busy} onBack={canBack ? back : onDone} backLabel={t.back}>
      {loaded && view}
    </WizardShell>
  )
}
