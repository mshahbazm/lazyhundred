/**
 * /app/sign-in: the sign-in form (components/app/sign-in-form.tsx: Google or LinkedIn) on a page of its own.
 * A new person gets an account on the way. The same form is the first step of a guest's profile wizard
 * (/app/profile).
 */
import { Logo } from '@/components/app/logo'
import { SignInForm, type SignInProvider } from '@/components/app/sign-in-form'
import { useT } from '@/i18n'

export default function SignIn({ providers }: { providers: SignInProvider[] }) {
  const t = useT()
  return (
    <main className="flex min-h-dvh flex-col bg-background px-6 py-6 sm:px-10">
      <a href="/" className="self-start rounded-md focus-ring" aria-label={t.auth.home}>
        <Logo />
      </a>
      <div className="mx-auto flex w-full max-w-[22.5rem] flex-1 flex-col justify-center py-12">
        <SignInForm
          providers={providers}
          note={t.auth.newHere}
          heading={
            <>
              <h1 className="text-[1.875rem] leading-tight font-semibold tracking-[-0.03em]">{t.auth.title}</h1>
              <p className="mt-2 text-muted-foreground">{t.auth.description}</p>
            </>
          }
        />
      </div>
    </main>
  )
}
