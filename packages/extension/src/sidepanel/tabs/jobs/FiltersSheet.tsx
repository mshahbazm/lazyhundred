// The jobs filters: every active one as a removable chip (so none is ever
// hidden), and the Filters sheet with every choice.

import { useMemo } from 'react'
import { resolveLocale, useContent } from '../../../i18n'
import { useStore } from '../../hooks'
import {
  EMPLOYMENT_LIST,
  JOB_CATEGORY_LIST,
  type JobFilterPrefs,
  type JobSearch,
  MAX_EXPERIENCE,
  POSTED_WITHIN,
  REGION_LIST,
  REMOTE_LOCATION,
  SENIORITY_LIST,
  WORKPLACE_LIST,
  defaultJobFilters,
  normalizeJobFilters,
} from '../../../lib/types'
import { activeCategories, activeRole } from '../../../lib/jobQuery'
import { countryList, languageList, type Named } from '../../../lib/places'
import { Button, Checkbox, FilterSection, Segments, Select, Sheet, ToggleChips } from '../../ui'
import { type Format, type JobsT, useFormat } from './format'
import { PayFilter, type SetPrefs, payLabel } from './PayFilter'

type Prefs = JobFilterPrefs

/** A Job location choice in words: Remote, a region or a country. */
function locationName(l: string, t: JobsT, fmt: Format): string {
  if (l === REMOTE_LOCATION) return t.locationRemote
  return (REGION_LIST as string[]).includes(l) ? t.regions[l as keyof JobsT['regions']] : fmt.regionName(l)
}

// Active filters as chips: every filter that's on, so none is ever hidden.

type ActiveChip = { key: string; label: string; remove: (p: Prefs) => Prefs }

export function activeChips(search: JobSearch | undefined, prefs: Prefs, t: JobsT, fmt: Format): ActiveChip[] {
  const chips: ActiveChip[] = []
  const categories = activeCategories(search, prefs)
  for (const c of categories) {
    chips.push({ key: `cat:${c}`, label: t.categories[c], remove: (p) => ({ ...p, categories: categories.filter((x) => x !== c) }) })
  }
  const role = activeRole(search, prefs)

  for (const w of prefs.workplace) {
    chips.push({ key: `wp:${w}`, label: fmt.workplace(w)!, remove: (p) => ({ ...p, workplace: p.workplace.filter((x) => x !== w) }) })
  }
  if (prefs.applicants === 'mine' && search?.country) {
    chips.push({ key: 'mine', label: t.liveIn(fmt.regionName(search.country)), remove: (p) => ({ ...p, applicants: 'any' }) })
  }
  for (const l of prefs.locations) {
    chips.push({
      key: `loc:${l}`,
      label: l === REMOTE_LOCATION ? t.remoteJobsChip : t.jobIn(locationName(l, t, fmt)),
      remove: (p) => ({ ...p, locations: p.locations.filter((x) => x !== l) }),
    })
  }
  const pay = payLabel(search, prefs, t, fmt)
  if (pay) chips.push({ key: 'pay', label: pay, remove: (p) => ({ ...p, hasPay: false, minPay: null }) })
  for (const s of prefs.seniority) {
    chips.push({ key: `sn:${s}`, label: t.seniorities[s], remove: (p) => ({ ...p, seniority: p.seniority.filter((x) => x !== s) }) })
  }
  for (const e of prefs.employmentType) {
    chips.push({ key: `et:${e}`, label: t.types[e], remove: (p) => ({ ...p, employmentType: p.employmentType.filter((x) => x !== e) }) })
  }
  if (prefs.postedWithinDays) {
    chips.push({ key: 'posted', label: t.postedWithin(prefs.postedWithinDays), remove: (p) => ({ ...p, postedWithinDays: null }) })
  }
  if (prefs.visa) chips.push({ key: 'visa', label: t.visaChip, remove: (p) => ({ ...p, visa: false }) })
  if (prefs.maxExperienceYears !== null) {
    chips.push({ key: 'exp', label: t.experienceMax(prefs.maxExperienceYears), remove: (p) => ({ ...p, maxExperienceYears: null }) })
  }
  for (const l of prefs.languages) {
    chips.push({ key: `lang:${l}`, label: fmt.languageName(l), remove: (p) => ({ ...p, languages: p.languages.filter((x) => x !== l) }) })
  }
  if (prefs.hideAgencies) chips.push({ key: 'agencies', label: t.hideAgenciesChip, remove: (p) => ({ ...p, hideAgencies: false }) })
  if (prefs.includeMarketplaces) {
    chips.push({ key: 'marketplaces', label: t.includeMarketplacesChip, remove: (p) => ({ ...p, includeMarketplaces: false }) })
  }
  if (prefs.sort === 'newest') chips.push({ key: 'sort', label: t.sorts.newest, remove: (p) => ({ ...p, sort: 'forYou' }) })
  if (prefs.sort === 'posted') chips.push({ key: 'sort', label: t.sortChip, remove: (p) => ({ ...p, sort: 'forYou' }) })
  if (prefs.sort === 'relevance' && role) chips.push({ key: 'sort', label: t.relevanceChip, remove: (p) => ({ ...p, sort: 'forYou' }) })
  return chips
}

// ---------------------------------------------------------------------------
// The Filters sheet: every choice. Changes apply at once.

/** A fixed list of values as toggle options. */
function options<T extends string>(all: readonly T[], label: (v: T) => string) {
  return all.map((v) => ({ value: v, label: label(v) }))
}

export function FiltersSheet({
  search,
  prefs,
  setPrefs,
  onEditSearch,
  onClose,
}: {
  search?: JobSearch
  prefs: Prefs
  setPrefs: SetPrefs
  onEditSearch: () => void
  onClose: () => void
}) {
  const t = useContent('jobs')
  const fmt = useFormat()
  const [settings] = useStore('settings')
  const locale = resolveLocale(settings.locale)
  const countries = useMemo(() => countryList(locale), [locale])
  const languages = useMemo(() => languageList(locale), [locale])

  const categories = activeCategories(search, prefs)
  const role = activeRole(search, prefs)
  // Job location: Remote and the regions as chips, then the countries picked, with every other one to add.
  const placeOptions = [
    ...options([REMOTE_LOCATION, ...REGION_LIST], (l) => locationName(l, t, fmt)),
    ...prefs.locations.filter((l) => /^[A-Z]{2}$/.test(l)).map((l) => ({ value: l, label: fmt.regionName(l) })),
  ]
  const isDefault = JSON.stringify(normalizeJobFilters(prefs)) === JSON.stringify(defaultJobFilters())

  return (
    <Sheet title={t.filters} onClose={onClose} closeLabel={t.showJobs}>
      <div className="-mx-3.5 flex max-h-[62vh] flex-col gap-4 overflow-y-auto px-3.5 pb-1">
        <FilterSection title={t.sortTitle}>
          <Select<Prefs['sort']>
            value={prefs.sort === 'relevance' && !role ? 'forYou' : prefs.sort}
            onChange={(sort) => setPrefs({ ...prefs, sort })}
            options={[
              { value: 'forYou', label: t.forYou },
              { value: 'newest', label: t.sorts.newest },
              { value: 'posted', label: t.sorts.posted },
              ...(role ? [{ value: 'relevance' as const, label: t.sorts.relevance }] : []),
            ]}
          />
        </FilterSection>

        <FilterSection title={t.workplaceTitle}>
          <ToggleChips
            values={prefs.workplace}
            options={options(WORKPLACE_LIST, (w) => fmt.workplace(w)!)}
            onChange={(workplace) => setPrefs({ ...prefs, workplace })}
          />
        </FilterSection>

        <FilterSection title={t.postedTitle}>
          <Select
            value={String(prefs.postedWithinDays ?? 'any')}
            onChange={(v) => setPrefs({ ...prefs, postedWithinDays: v === 'any' ? null : (Number(v) as Prefs['postedWithinDays']) })}
            options={[
              { value: 'any', label: t.postedAny },
              ...POSTED_WITHIN.map((d) => ({ value: String(d), label: t.postedWithin(d) })),
            ]}
          />
        </FilterSection>

        <FilterSection title={t.typeTitle}>
          <ToggleChips
            values={prefs.employmentType}
            options={options(EMPLOYMENT_LIST, (e) => t.types[e])}
            onChange={(employmentType) => setPrefs({ ...prefs, employmentType })}
          />
        </FilterSection>

        <PayFilter search={search} prefs={prefs} setPrefs={setPrefs} />

        <FilterSection title={t.seniorityTitle}>
          <ToggleChips
            values={prefs.seniority}
            options={options(SENIORITY_LIST, (s) => t.seniorities[s])}
            onChange={(seniority) => setPrefs({ ...prefs, seniority })}
          />
        </FilterSection>

        <FilterSection title={t.kindTitle}>
          <ToggleChips
            values={categories}
            options={options(JOB_CATEGORY_LIST, (c) => t.categories[c])}
            onChange={(next) => setPrefs({ ...prefs, categories: next })}
          />
        </FilterSection>

        <FilterSection title={t.locationTitle}>
          <ToggleChips values={prefs.locations} options={placeOptions} onChange={(locations) => setPrefs({ ...prefs, locations })} />
          <AddOne
            label={t.addCountry}
            from={countries}
            picked={prefs.locations}
            onAdd={(code) => setPrefs({ ...prefs, locations: [...prefs.locations, code] })}
          />
        </FilterSection>

        <FilterSection title={t.liveInTitle}>
          {search?.country ? (
            <>
              <Segments
                value={prefs.applicants}
                onChange={(applicants) => setPrefs({ ...prefs, applicants })}
                options={[
                  { value: 'mine' as const, label: fmt.regionName(search.country) },
                  { value: 'any' as const, label: t.liveInOff },
                ]}
              />
              <p className="m-0 text-[11.5px] leading-snug text-faint">
                {prefs.applicants === 'mine' ? t.liveInNote(fmt.regionName(search.country)) : t.liveInOffNote}
              </p>
            </>
          ) : (
            <p className="m-0 text-[11.5px] leading-snug text-faint">{t.liveInMissing}</p>
          )}
        </FilterSection>

        <FilterSection title={t.visaTitle}>
          <Checkbox label={t.visaYes} checked={prefs.visa} onChange={(e) => setPrefs({ ...prefs, visa: e.target.checked })} />
        </FilterSection>

        <FilterSection title={t.experienceTitle}>
          <Select
            value={String(prefs.maxExperienceYears ?? 'any')}
            onChange={(v) =>
              setPrefs({ ...prefs, maxExperienceYears: v === 'any' ? null : (Number(v) as Prefs['maxExperienceYears']) })
            }
            options={[
              { value: 'any', label: t.experienceAny },
              ...MAX_EXPERIENCE.map((y) => ({ value: String(y), label: t.experienceMax(y) })),
            ]}
          />
          <p className="m-0 text-[11.5px] leading-snug text-faint">{t.experienceNote}</p>
        </FilterSection>

        <FilterSection title={t.languageTitle}>
          {prefs.languages.length > 0 && (
            <ToggleChips
              values={prefs.languages}
              options={prefs.languages.map((l) => ({ value: l, label: fmt.languageName(l) }))}
              onChange={(next) => setPrefs({ ...prefs, languages: next })}
            />
          )}
          <AddOne
            label={t.addLanguage}
            from={languages}
            picked={prefs.languages}
            onAdd={(code) => setPrefs({ ...prefs, languages: [...prefs.languages, code] })}
          />
        </FilterSection>

        <FilterSection title={t.employerTitle}>
          <Checkbox
            label={t.hideAgencies}
            checked={prefs.hideAgencies}
            onChange={(e) => setPrefs({ ...prefs, hideAgencies: e.target.checked })}
          />
          <Checkbox
            label={t.includeMarketplaces}
            checked={prefs.includeMarketplaces}
            onChange={(e) => setPrefs({ ...prefs, includeMarketplaces: e.target.checked })}
          />
        </FilterSection>
        <Button variant="link" onClick={onEditSearch}>{t.editSearch}</Button>
      </div>
      {!isDefault && (
        <Button variant="ghost" wide onClick={() => setPrefs(defaultJobFilters())}>{t.clearAll}</Button>
      )}
    </Sheet>
  )
}

/** Adds one more from a long list (every country, every language): a picked one shows as a chip above. */
function AddOne({ label, from, picked, onAdd }: { label: string; from: Named[]; picked: string[]; onAdd: (code: string) => void }) {
  return (
    <Select
      aria-label={label}
      value=""
      onChange={(code) => code && onAdd(code)}
      options={[{ value: '', label }, ...from.filter((n) => !picked.includes(n.code)).map((n) => ({ value: n.code, label: n.name }))]}
    />
  )
}
