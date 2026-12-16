import { Link } from '@inertiajs/react'
import { ArrowRightIcon, HeartIcon, SearchCheckIcon, MousePointerClickIcon } from 'lucide-react'
import { Mascot } from '@/components/app/logo'
import { buttonVariants } from '@/components/ui/button'
import { useT } from '@/i18n'
import { pageHref, useMaybeMe } from '@/lib/me'

export default function About() {
  const { about: t, nav } = useT()
  const me = useMaybeMe()
  const steps = [
    { icon: SearchCheckIcon, title: t.match, body: t.matchBody, link: nav.profile, to: '/profile' },
    { icon: MousePointerClickIcon, title: t.apply, body: t.applyBody, link: nav.applications, to: '/applications' },
  ]
  return (
    <div className="mx-auto max-w-3xl sm:pt-6 lg:pt-12">
      <div className="flex flex-col-reverse gap-7 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-3xl leading-[1.12] font-semibold tracking-tight text-balance sm:text-4xl lg:text-[2.75rem]">
            {t.find}
            <span className="block text-brand">{t.send}</span>
          </h1>
          <Link
            href={pageHref('/jobs')}
            className={buttonVariants({ variant: 'brand', size: 'lg', className: 'mt-6 h-10 px-4' })}
          >
            {t.browse}
            <ArrowRightIcon aria-hidden="true" />
          </Link>
        </div>
        <Mascot mood="excited" className="mt-2 ml-1 size-12 sm:mr-9 sm:size-20 lg:size-24" />
      </div>
      <div className="mt-9 grid gap-7 border-t py-8 sm:mt-12 sm:grid-cols-2 sm:gap-12 sm:py-10">
        {steps.map(({ icon: Icon, title, body, link, to }) => (
          <section key={to} className="flex flex-col items-start">
            <Icon className="mb-3 size-6 text-brand" aria-hidden="true" />
            <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
            <p className="mt-2 mb-4 text-[0.9375rem] leading-relaxed text-muted-foreground">{body}</p>
            <Link
              href={pageHref(to)}
              className="mt-auto inline-flex items-center gap-1.5 rounded text-sm font-medium text-brand-strong hover:underline focus-ring"
            >
              {link}
              <ArrowRightIcon className="size-4" aria-hidden="true" />
            </Link>
          </section>
        ))}
      </div>
      {(!me || me.plan === 'free') && (
        <Link
          href={pageHref('/pro')}
          className="flex items-center gap-3 rounded-xl bg-brand-wash px-4 py-3.5 text-sm font-medium text-brand-strong hover:bg-brand-soft focus-ring"
        >
          <HeartIcon className="size-4" aria-hidden="true" />
          {nav.support}
          <ArrowRightIcon className="ml-auto size-4" aria-hidden="true" />
        </Link>
      )}
    </div>
  )
}
