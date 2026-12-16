/**
 * /oauth/consent: an AI app (Claude, ChatGPT, Codex, Cursor…) asks to use LazyHundred for the person
 * (handlers/connect). The app is named plainly only when its sign-in returns to a known host or to
 * this computer; any other reads "an app calling itself X", not verified.
 * Also shows why a connection can't go on (`error`), when the app can't be sent back.
 */
import { Form } from '@inertiajs/react'
import { ShieldAlertIcon } from 'lucide-react'
import { Logo } from '@/components/app/logo'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'

type Props =
  | { error: string }
  | { error?: undefined; app: string | null; known: boolean; host: string; email: string; query: string }

export default function Connect(props: Props) {
  const t = useT()
  return (
    <main className="flex min-h-dvh flex-col bg-background px-6 py-6 sm:px-10">
      <Logo />
      <div className="mx-auto flex w-full max-w-[26rem] flex-1 flex-col justify-center py-12">
        {props.error !== undefined ? (
          <>
            <h1 className="text-2xl leading-tight font-semibold tracking-[-0.03em]">{t.connect.errorTitle}</h1>
            <p className="mt-3 text-muted-foreground">{t.connect.errorBody}</p>
          </>
        ) : (
          <Consent {...props} />
        )}
      </div>
    </main>
  )
}

function Consent({ app, known, host, email, query }: Exclude<Props, { error: string }>) {
  const t = useT()
  const title = !app ? t.connect.allowNameless : known ? t.connect.allowKnown(app) : t.connect.allowUnknown(app)
  return (
    <>
      <h1 className="text-2xl leading-tight font-semibold tracking-[-0.03em]">{title}</h1>
      {!known && (
        <p className="mt-4 flex gap-2 rounded-xl border border-destructive/40 px-3 py-2.5 text-sm">
          <ShieldAlertIcon className="mt-0.5 size-4 shrink-0 text-destructive" />
          {t.connect.notVerified}
        </p>
      )}
      <p className="mt-4 text-muted-foreground">{t.connect.returnsTo(host || t.connect.thisComputer)}</p>
      <div className="mt-2 flex flex-wrap items-baseline gap-x-2 text-muted-foreground">
        <span>{t.connect.signedInAs(email)}</span>
        <Form action="/oauth/consent/switch" method="post">
          <input type="hidden" name="query" value={query} />
          <button type="submit" className="text-brand-strong underline underline-offset-2">
            {t.connect.notYou}
          </button>
        </Form>
      </div>
      <p className="mt-6 font-medium">{t.connect.canDo}</p>
      <ul className="mt-2 list-disc space-y-1 pl-5 text-sm">
        {t.connect.canDoList.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
      <p className="mt-5 rounded-xl bg-brand-soft px-3 py-2.5 text-sm">{t.connect.youSubmit}</p>
      <p className="mt-3 text-sm text-muted-foreground">{t.connect.limits}</p>
      <Form action="/oauth/consent" method="post" className="mt-6 grid gap-2">
        {({ processing, hasErrors }) => (
          <>
            <input type="hidden" name="query" value={query} />
            <Button type="submit" name="accept" value="true" size="lg" className="h-11" disabled={processing}>
              {t.connect.allow}
            </Button>
            <Button
              type="submit"
              name="accept"
              value="false"
              variant="outline"
              size="lg"
              className="h-11"
              disabled={processing}
            >
              {t.connect.deny}
            </Button>
            {hasErrors && (
              <p role="alert" className="text-sm text-destructive">
                {t.connect.failed}
              </p>
            )}
          </>
        )}
      </Form>
    </>
  )
}
