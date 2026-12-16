import { Link, usePage } from '@inertiajs/react'
import { ArrowUpRightIcon, Building2Icon, HouseIcon, LaptopIcon, SearchIcon } from 'lucide-react'
import { useState } from 'react'
import { PageHeader } from '@/components/app/page'
import { BrowseLinks, browsePages } from '@/components/jobs/browse'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useLocale, useT } from '@/i18n'
import { CATEGORIES } from '@/lib/jobs'
import { countryList } from '@/lib/places'
import type { JobWorkplaceType } from '@/types/jobs'

const workplaces = { REMOTE: LaptopIcon, HYBRID: HouseIcon, ONSITE: Building2Icon }

// All choices stay available, including those with no dedicated landing page.
// No counts or directory queries are needed to build either list.
function href(filter: string, value: string) {
  return browsePages.find((page) => page.filter === filter && page.value === value)?.path ?? `/?${filter}=${value}`
}

export default function Browse() {
  const path = usePage().url.split('?')[0]
  const countries = path === '/jobs/countries'
  const { browse, jobs, common } = useT()
  const { locale } = useLocale()
  const [text, setText] = useState('')
  const search = text.trim().toLocaleLowerCase(locale)
  const choices = countries
    ? countryList(locale).filter(
        ({ code, name }) => name.toLocaleLowerCase(locale).includes(search) || code.toLowerCase() === search,
      )
    : CATEGORIES.map((code) => ({ code, name: jobs.categories[code] }))

  return (
    <div className="mx-auto max-w-4xl">
      <PageHeader
        title={countries ? browse.countries : browse.categories}
        description={countries ? browse.countryIntro : browse.categoryIntro}
        actions={<BrowseLinks current={path} />}
      />
      <nav aria-label={jobs.workplaceTitle} className="mb-7 flex flex-wrap gap-2">
        {Object.entries(workplaces).map(([key, Icon]) => (
          <Link key={key} className={buttonVariants({ variant: 'outline' })} href={href('workplaceType', key)}>
            <Icon />
            {jobs.workplaces[key as JobWorkplaceType]}
          </Link>
        ))}
      </nav>
      {countries && (
        <label className="relative mb-5 block">
          <SearchIcon className="absolute top-3 left-3 size-4 text-muted-foreground" />
          <Input
            type="search"
            className="h-10 pl-10"
            placeholder={browse.findCountry}
            aria-label={browse.findCountry}
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
        </label>
      )}
      {choices.length ? (
        <ul className="grid gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
          {choices.map(({ code, name }) => (
            <li key={code} className="border-b">
              <Link
                href={href(countries ? 'location' : 'category', code)}
                className="group flex h-full items-center justify-between gap-3 rounded py-3.5 text-sm font-medium hover:text-brand-strong focus-ring"
              >
                {name}
                <ArrowUpRightIcon className="size-4 shrink-0 text-muted-foreground group-hover:text-brand-strong" />
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <p role="status" className="text-sm text-muted-foreground">
          {common.nothingFound}
        </p>
      )}
    </div>
  )
}
