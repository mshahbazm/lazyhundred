/**
 * Signing in, the one form for it: Google or LinkedIn, nothing else (no passwords, no emailed codes). A new
 * person gets an account on the way. Used by the sign-in page (pages/SignIn.tsx) and as the first step of a
 * guest's profile wizard (pages/Profile.tsx) and CV page, each with its own heading. `providers` are the ways
 * that are set up (handlers/signin FormProps). `to` is where to go once signed in (a path on this site, which
 * the server checks); without it, the page the person was stopped at, else the dashboard.
 */
import { usePage } from '@inertiajs/react'
import type { ReactNode } from 'react'
import { GoogleMark } from '@/components/app/google-mark'
import { LinkedInMark } from '@/components/app/linkedin-mark'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'

/** A way to sign in, by the name the server gives it. */
export type SignInProvider = 'google' | 'linkedin'

const MARKS: Record<SignInProvider, () => ReactNode> = {
  google: () => <GoogleMark />,
  linkedin: () => <LinkedInMark />,
}

export function SignInForm({
  providers,
  to,
  heading,
  note,
  newTab,
}: {
  providers: SignInProvider[]
  to?: string
  heading: ReactNode
  /** A line under the buttons. */
  note?: ReactNode
  /** Keep a selected PDF in the builder while the provider signs in. */
  newTab?: boolean
}) {
  const t = useT()
  const flash = usePage().flash
  const labels: Record<SignInProvider, string> = {
    google: t.auth.continueWithGoogle,
    linkedin: t.auth.continueWithLinkedIn,
  }
  return (
    <>
      {heading}
      {flash.error === 'noEmail' && (
        <p role="alert" className="mt-3 text-sm text-destructive">
          {t.auth.noEmail}
        </p>
      )}
      <div className={cn('grid gap-3', heading ? 'mt-8' : 'mt-0')}>
        {providers.map((provider) => (
          <Button
            key={provider}
            variant="outline"
            size="lg"
            className="h-11 w-full gap-2.5"
            nativeButton={false}
            // A full page visit: the provider's sign-in is its own site.
            render={
              <a
                target={newTab ? '_blank' : undefined}
                rel={newTab ? 'noopener' : undefined}
                href={`/app/auth/${provider}${to ? '?to=' + encodeURIComponent(to) : ''}`}
              />
            }
          >
            {MARKS[provider]()}
            {labels[provider]}
          </Button>
        ))}
        {providers.length === 0 && <p className="text-sm text-muted-foreground">{t.auth.unavailable}</p>}
      </div>
      {note && <p className="mt-4 text-sm text-muted-foreground">{note}</p>}
    </>
  )
}
