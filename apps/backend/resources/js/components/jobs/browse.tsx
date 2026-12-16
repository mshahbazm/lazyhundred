import { Link } from '@inertiajs/react'
import { GlobeIcon, LayoutGridIcon } from 'lucide-react'
import { useLocale, useT } from '@/i18n'
import pages from '@/i18n/locales/browse.en.json'
import type { JobCategory, JobWorkplaceType } from '@/types/jobs'
import { useJobFormat } from './format'

export const browsePages = pages
type Page = (typeof pages)[number]

export function BrowseLinks({ current }: { current?: string }) {
  const t = useT().browse
  return (
    <div className="flex flex-col items-start text-sm font-medium text-brand-strong">
      {current !== '/jobs/countries' && (
        <Link
          href="/jobs/countries"
          className="inline-flex min-h-10 items-center gap-2 rounded hover:underline focus-ring"
        >
          <GlobeIcon className="size-4" />
          {t.countries}
        </Link>
      )}
      {current !== '/jobs/categories' && (
        <Link
          href="/jobs/categories"
          className="inline-flex min-h-10 items-center gap-2 rounded hover:underline focus-ring"
        >
          <LayoutGridIcon className="size-4" />
          {t.categories}
        </Link>
      )}
    </div>
  )
}

export function BrowseHeading({ page }: { page: Page }) {
  const { locale } = useLocale()
  const { jobs, nav, browse } = useT()
  const f = useJobFormat()
  const workplace = page.value as JobWorkplaceType
  const label =
    page.filter === 'location'
      ? f.regionName(page.value!)
      : page.filter === 'category'
        ? jobs.categories[page.value as JobCategory]
        : jobs.workplaces[workplace]
  const note =
    page.filter === 'location' ? browse.location : page.filter === 'category' ? browse.category : browse[workplace]
  return (
    <header className="space-y-1">
      <h1 className="text-2xl font-semibold tracking-tight text-balance">
        {locale === 'en' ? page.title : `${nav.jobs} · ${label}`}
      </h1>
      <p className="max-w-prose text-sm text-muted-foreground">{note}</p>
    </header>
  )
}
