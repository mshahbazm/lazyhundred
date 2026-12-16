/**
 * Admin: every job we hold, filtered from the address (handlers/adminjobs). Open jobs newest first;
 * closed ones by when they closed. The filters are the job directory's own (the Jobs page's panel and
 * chips, read from the address the same way), plus the state, the ATS and a company; the words search
 * titles and descriptions.
 */
import { usePage } from '@inertiajs/react'
import { BriefcaseBusinessIcon, SlidersHorizontalIcon, XIcon } from 'lucide-react'
import { useMemo, useState } from 'react'
import { JobsTable } from '@/components/admin/jobs-table'
import { FilterField, SearchField, SelectFilter } from '@/components/admin/kit'
import { isFiltered, useFilters } from '@/components/admin/filters'
import { ListPage } from '@/components/admin/list-page'
import { PickMany } from '@/components/app/pick'
import { ActiveFilters, activeChips, FilterPanel } from '@/components/jobs/filters'
import { useJobFormat } from '@/components/jobs/format'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useLocale, useT } from '@/i18n'
import { join, readJobsSearch, split, type JobsSearch } from '@/lib/jobs'
import { countryList } from '@/lib/places'
import type { JobFilters, JobRow, ListPage as Page } from '@/types/admin'

/** A job location choice that is a country (not Remote or a region). */
const isCountry = (l: string) => /^[A-Z]{2}$/.test(l)

type Props = {
  filters: JobFilters
  atss: string[]
  /** The company filter's company, to name it. */
  company?: { id: string; name: string }
  rows: Page<JobRow>
}

/** The directory's filters in the address (what the server read too), less the seekers' own. */
function searchOf(url: string): JobsSearch {
  const query = new URLSearchParams(url.split('?')[1] ?? '')
  const { sort: _sort, hideDuplicates: _dupes, ...search } = readJobsSearch(Object.fromEntries(query))
  return search
}

export default function AdminJobs({ filters, atss, company, rows }: Props) {
  const t = useT()
  const j = t.admin.jobs
  const f = useJobFormat()
  const url = usePage().url
  const address = useMemo(() => searchOf(url), [url])
  const [sheet, setSheet] = useState(false)
  const [selected, set] = useFilters<JobsSearch & Partial<JobFilters>>(
    {
      ...address,
      status: filters.status === 'open' ? undefined : filters.status,
      ats: filters.ats || undefined,
      company: filters.company || undefined,
    },
    true,
  )
  const { status, ats, company: companyId, ...search } = selected
  const reset = () => set({ status }, true)

  const chips = activeChips(search, t.jobs, f)
  const locationCountries = split(search.location).filter(isCountry)

  return (
    <>
      <ListPage
        rows={rows}
        filtered={isFiltered({ ...search, ats, company: companyId })}
        empty={{ title: j.empty, body: j.emptyBody, icon: <BriefcaseBusinessIcon /> }}
        filters={
          <>
            <SearchField
              value={search.q}
              onChange={(q) => set({ q })}
              placeholder={t.jobs.searchPlaceholder}
              className="sm:w-80"
            />
            <SelectFilter
              label={j.status}
              value={status ?? 'open'}
              options={[
                { value: 'open', label: t.admin.common.open },
                { value: 'closed', label: t.admin.common.closed },
              ]}
              onChange={(status) => set({ status: status === 'open' ? undefined : status })}
            />
            <SelectFilter
              label={t.admin.companies.ats}
              value={ats}
              anyLabel={t.admin.common.any}
              options={atss.map((v) => ({ value: v, label: v }))}
              onChange={(ats) => set({ ats })}
            />
            {/* The job location's country, when it names one; Remote and regions picked in Filters stay. */}
            <CountrySelect
              value={locationCountries.length === 1 ? locationCountries[0] : undefined}
              onChange={(country) =>
                set({ location: join([...split(search.location).filter((l) => !isCountry(l)), ...(country ? [country] : [])]) })
              }
            />
            <Button variant="outline" onClick={() => setSheet(true)}>
              <SlidersHorizontalIcon />
              {t.jobs.filters}
              {chips.length > 0 && (
                <span className="rounded-full bg-brand px-1.5 text-xs text-brand-foreground tabular-nums">
                  {chips.length}
                </span>
              )}
            </Button>
            {companyId && (
              <span className="inline-flex h-8 items-center gap-1 rounded-lg border bg-brand-wash pr-1 pl-2.5 text-sm">
                {j.onlyCompany(company?.name ?? '…')}
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={t.admin.common.clear}
                  onClick={() => set({ company: undefined })}
                >
                  <XIcon />
                </Button>
              </span>
            )}
          </>
        }
        below={chips.length > 0 && <ActiveFilters chips={chips} set={set} onReset={reset} />}
      >
        {(rows) => <JobsTable rows={rows} hideCompany={!!companyId} />}
      </ListPage>

      <Sheet open={sheet} onOpenChange={setSheet}>
        <SheetContent side="right" className="w-full gap-0 sm:max-w-sm">
          <SheetHeader className="border-b">
            <SheetTitle>{t.jobs.filters}</SheetTitle>
          </SheetHeader>
          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            <FilterPanel search={search} set={set} duplicates={false} />
          </div>
          <SheetFooter className="flex-row border-t">
            {chips.length > 0 && (
              <Button variant="ghost" onClick={reset}>
                {t.jobs.reset}
              </Button>
            )}
            <Button className="flex-1" onClick={() => setSheet(false)}>
              {t.jobs.showJobs}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </>
  )
}

/** Where the job is: countries typed for by name, each pick a chip (the same ones as in the filters panel). */
function CountrySelect({ value, onChange }: { value?: string; onChange: (country: string | undefined) => void }) {
  const t = useT()
  const { locale } = useLocale()
  const countries = useMemo(() => countryList(locale).map((c) => ({ value: c.code, label: c.name })), [locale])
  return (
    <FilterField label={t.admin.companies.country}>
      <PickMany
        label={t.admin.companies.country}
        options={countries}
        value={split(value)}
        onChange={(next) => onChange(join(next))}
        placeholder={t.admin.common.any}
        className="w-auto min-w-48 max-w-md text-foreground"
      />
    </FilterField>
  )
}

AdminJobs.layout = { fill: true }
