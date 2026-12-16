/**
 * The profile's sections, each a card of fields over the same draft. Every section edits the draft
 * through `update` (nothing is saved until the page's Save); optional text that is emptied is removed
 * from the document rather than kept as "".
 */
import {
  WORK_KINDS,
  type ContractType,
  type LanguageProficiency,
  type Profile as ProfileDoc,
  type ProfileFacts,
  type ProfileLinks,
  type WorkKind,
} from '@/types/profile'
import {
  CalculatorIcon,
  ClipboardListIcon,
  CodeIcon,
  HandshakeIcon,
  HeadsetIcon,
  ImageIcon,
  MegaphoneIcon,
  PencilIcon,
  PencilLineIcon,
  PlusIcon,
  WrenchIcon,
} from 'lucide-react'
import { useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { Flag } from '@/components/app/flag'
import { Section } from '@/components/app/page'
import { PickOne } from '@/components/app/pick'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useLocale, useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { currencyOfCountry } from '@/lib/currency'
import { countryList, englishLanguageName, languageList } from '@/lib/places'
import {
  AddButton,
  CheckRow,
  CheckTile,
  ChoiceSelect,
  Field,
  LineList,
  NumberField,
  PickField,
  RemoveButton,
  SelectField,
  TagInput,
  TextAreaField,
  TextField,
} from './fields'

export type Update = (fn: (p: ProfileDoc) => ProfileDoc) => void
export type SectionProps = { p: ProfileDoc; update: Update }

/** Emptied optional text leaves the document. */
export const opt = (v: string) => (v.trim() ? v : undefined)

export const CONTRACT_TYPES: ContractType[] = [
  'full_time',
  'part_time',
  'contract',
  'freelance',
  'internship',
  'temporary',
]
const LEVELS: LanguageProficiency[] = [
  'elementary',
  'limited_working',
  'professional_working',
  'full_professional',
  'native_bilingual',
]

function Grid({ children, wide }: { children: React.ReactNode; wide?: boolean }) {
  return (
    <div className={cn('grid gap-x-4 gap-y-3.5 sm:grid-cols-2', wide && 'xl:grid-cols-4')}>{children}</div>
  )
}

export type Fold = {
  /** Whether the person has put anything in it: a filled one opens by itself. */
  filled: boolean
  /** What it holds, in a few words, for the closed row. */
  summary?: string
}

/**
 * One section of the profile, drawn straight on the page: its title and a line saying what it is, then its
 * fields. No card of its own (a list or a dialog inside would make a box in a box); the page puts a rule
 * between sections. With `fold`, what the person hasn't filled in starts as one quiet row ("Add"), so a
 * page of optional parts doesn't read as a wall of forms; a filled one opens, with Done to fold it away.
 */
export function ProfileCard({
  id,
  title,
  description,
  fold,
  children,
}: {
  id: string
  title: string
  description?: string
  fold?: Fold
  children: React.ReactNode
}) {
  const t = useT().profile
  const [open, setOpen] = useState(!fold || fold.filled)
  if (fold && !open)
    return (
      <div id={id} className="scroll-mt-20">
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="flex w-full items-center justify-between gap-4 rounded-xl border px-4 py-3 text-left outline-none transition-colors hover:border-brand/40 hover:bg-brand-wash focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          <span className="min-w-0">
            <span className="block font-medium">{title}</span>
            {(fold.summary || (!fold.filled && description)) && (
              <span className="block truncate text-sm text-muted-foreground">{fold.summary || description}</span>
            )}
          </span>
          <span className="inline-flex shrink-0 items-center gap-1 text-sm font-medium text-brand-strong">
            {fold.filled ? <PencilIcon className="size-3.5" /> : <PlusIcon className="size-3.5" />}
            {fold.filled ? t.edit : t.addLabel}
          </span>
        </button>
      </div>
    )
  return (
    <section id={id} className="my-4 scroll-mt-20">
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
          <h2 className="text-base font-semibold tracking-tight">{title}</h2>
          {description && <p className="text-sm text-muted-foreground">{description}</p>}
        </div>
        {fold && (
          <Button type="button" variant="ghost" size="sm" onClick={() => setOpen(false)}>
            {t.done}
          </Button>
        )}
      </div>
      {children}
    </section>
  )
}

/** Every currency the browser knows, the common three first, each as "USD · US dollar" in the reader's language. */
export function useCurrencyChoices() {
  const { locale } = useLocale()
  return useMemo(() => {
    const names = new Intl.DisplayNames([locale], { type: 'currency' })
    const first = ['USD', 'EUR', 'GBP']
    const rest = Intl.supportedValuesOf('currency').filter((c) => !first.includes(c))
    return [...first, ...rest].map((code) => ({ value: code, label: `${code} · ${names.of(code) ?? code}` }))
  }, [locale])
}

export function useCountryChoices() {
  const { locale } = useLocale()
  return useMemo(
    () => countryList(locale).map((c) => ({ value: c.code, label: c.name, icon: <Flag code={c.code} /> })),
    [locale],
  )
}

// ── About you ──

export function AboutSection({ p, update }: SectionProps) {
  const t = useT().profile
  const [more, setMore] = useState(Boolean(p.identity.city || p.identity.pronouns))
  const countries = useCountryChoices()
  const setIdentity = (patch: Partial<ProfileDoc['identity']>) =>
    update((d) => ({ ...d, identity: { ...d.identity, ...patch } }))
  return (
    <ProfileCard id="about" title={t.aboutTitle} description={t.aboutDescription}>
      <div className="grid gap-3.5">
        <Grid wide>
          <TextField label={t.firstName} value={p.identity.firstName} onChange={(v) => setIdentity({ firstName: v })} />
          <TextField label={t.lastName} value={p.identity.lastName} onChange={(v) => setIdentity({ lastName: v })} />
          <TextField
            label={t.email}
            type="email"
            value={p.identity.email}
            onChange={(v) => setIdentity({ email: v })}
          />
          <TextField
            label={t.phone}
            type="tel"
            value={p.identity.phone}
            placeholder="+92 300 1234567"
            onChange={(v) => setIdentity({ phone: v })}
          />
          <TextField
            label={t.location}
            value={p.identity.location}
            placeholder={t.locationPlaceholder}
            onChange={(v) => setIdentity({ location: v })}
          />
          <PickField
            label={t.country}
            value={p.identity.country ?? ''}
            choices={countries}
            placeholder={t.pickOne}
            onChange={(v) => setIdentity({ country: opt(v) })}
          />
          {more && (
            <>
              <TextField label={t.city} value={p.identity.city} onChange={(v) => setIdentity({ city: opt(v) })} />
              <TextField
                label={t.pronouns}
                value={p.identity.pronouns}
                onChange={(v) => setIdentity({ pronouns: opt(v) })}
              />
            </>
          )}
        </Grid>
        {!more && (
          <button
            type="button"
            onClick={() => setMore(true)}
            className="justify-self-start text-sm font-medium text-brand-strong underline-offset-4 outline-none hover:underline focus-visible:underline"
          >
            + {t.moreDetails}
          </button>
        )}
        <TextField
          label={t.headline}
          value={p.headline}
          placeholder={t.headlinePlaceholder}
          onChange={(v) => update((d) => ({ ...d, headline: v }))}
        />
        <TextAreaField
          label={t.summary}
          value={p.summary}
          placeholder={t.summaryPlaceholder}
          onChange={(v) => update((d) => ({ ...d, summary: v }))}
        />
      </div>
    </ProfileCard>
  )
}

// ── Personal details (Europass-style CVs only) ──

export function PersonalSection({ p, update }: SectionProps) {
  const t = useT().profile
  const setIdentity = (patch: Partial<ProfileDoc['identity']>) =>
    update((d) => ({ ...d, identity: { ...d.identity, ...patch } }))
  return (
    <ProfileCard
      id="personal"
      title={t.personalTitle}
      description={t.personalDescription}
      fold={{
        filled: Boolean(
          p.identity.photo || p.identity.dateOfBirth || p.identity.nationality || p.identity.sex || p.identity.drivingLicence,
        ),
      }}
    >
      <div className="grid gap-5">
        <PhotoField photo={p.identity.photo} onChange={(photo) => setIdentity({ photo: photo || undefined })} />
        <Grid>
          <TextField
            label={t.dateOfBirth}
            value={p.identity.dateOfBirth}
            placeholder="1995-04-23"
            onChange={(v) => setIdentity({ dateOfBirth: opt(v) })}
          />
          <TextField
            label={t.nationality}
            value={p.identity.nationality}
            onChange={(v) => setIdentity({ nationality: opt(v) })}
          />
          <SelectField
            label={t.sex}
            value={p.identity.sex ?? ''}
            placeholder={t.pickOne}
            choices={[
              { value: 'Male', label: t.sexMale },
              { value: 'Female', label: t.sexFemale },
              { value: 'Other', label: t.sexOther },
            ]}
            onChange={(v) => setIdentity({ sex: opt(v) })}
          />
          <TextField
            label={t.drivingLicence}
            value={p.identity.drivingLicence}
            placeholder="B"
            onChange={(v) => setIdentity({ drivingLicence: opt(v) })}
          />
        </Grid>
      </div>
    </ProfileCard>
  )
}

/** The photo the CV formats embed: a small JPEG, kept in the profile as a data URL (as the extension does). */
export async function toProfilePhoto(file: File, maxEdge = 600, quality = 0.82): Promise<string> {
  const bitmap = await createImageBitmap(file)
  try {
    const scale = Math.min(1, maxEdge / Math.max(bitmap.width, bitmap.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(bitmap.width * scale))
    canvas.height = Math.max(1, Math.round(bitmap.height * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('No canvas')
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/jpeg', quality)
  } finally {
    bitmap.close()
  }
}

function PhotoField({ photo, onChange }: { photo?: string; onChange: (photo: string) => void }) {
  const t = useT().profile
  const input = useRef<HTMLInputElement>(null)
  const [failed, setFailed] = useState(false)
  return (
    <div className="flex items-center gap-4">
      {photo ? (
        <img src={photo} alt="" className="size-16 rounded-xl border object-cover" />
      ) : (
        <div className="grid size-16 place-items-center rounded-xl border border-dashed text-muted-foreground">
          <ImageIcon className="size-5" aria-hidden="true" />
        </div>
      )}
      <div className="space-y-1.5">
        <p className="text-sm font-medium">{t.photo}</p>
        <div className="flex gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => input.current?.click()}>
            {photo ? t.changePhoto : t.addPhoto}
          </Button>
          {photo && (
            <Button type="button" variant="ghost" size="sm" onClick={() => onChange('')}>
              {t.remove}
            </Button>
          )}
        </div>
        <p className={failed ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
          {failed ? t.photoFailed : t.photoHint}
        </p>
      </div>
      <input
        ref={input}
        type="file"
        accept="image/*"
        className="hidden"
        onChange={async (e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          if (!file) return
          try {
            onChange(await toProfilePhoto(file))
            setFailed(false)
          } catch {
            setFailed(true)
          }
        }}
      />
    </div>
  )
}

// ── Jobs you want ──

const KIND_ICONS: Record<WorkKind, ReactNode> = {
  sales: <HandshakeIcon />,
  marketing: <MegaphoneIcon />,
  support: <HeadsetIcon />,
  finance: <CalculatorIcon />,
  admin: <ClipboardListIcon />,
  tech: <CodeIcon />,
  engineering: <WrenchIcon />,
}

/**
 * Kinds of work, "something else" in their words, and the country they live in (`jobSearch`).
 * `tiles` draws the kinds as tiles with icons (the first-run steps) instead of rows.
 */
export function JobSearchFields({ p, update, tiles }: SectionProps & { tiles?: boolean }) {
  const t = useT().profile
  const countries = useCountryChoices()
  const search = p.jobSearch ?? { categories: [] }
  const [other, setOther] = useState(Boolean(search.role))
  const countryId = useId()
  const setSearch = (patch: Partial<NonNullable<ProfileDoc['jobSearch']>>) =>
    update((d) => ({ ...d, jobSearch: { categories: [], ...d.jobSearch, ...patch } }))
  const choice = (key: string, icon: ReactNode, label: string, checked: boolean, onChange: (on: boolean) => void) =>
    tiles ? (
      <CheckTile key={key} icon={icon} checked={checked} onChange={onChange}>
        {label}
      </CheckTile>
    ) : (
      <CheckRow key={key} checked={checked} onChange={onChange}>
        {label}
      </CheckRow>
    )
  return (
    <div className={cn('grid', tiles ? 'gap-4' : 'gap-5')}>
      <div className={cn('grid gap-2', tiles ? 'grid-cols-2 sm:grid-cols-4' : 'sm:grid-cols-2')}>
        {WORK_KINDS.map((kind) =>
          choice(kind, KIND_ICONS[kind], t.kinds[kind], search.categories.includes(kind), (on) =>
            setSearch({ categories: on ? [...search.categories, kind] : search.categories.filter((k) => k !== kind) }),
          ),
        )}
        {choice('other', <PencilLineIcon />, t.somethingElse, other, (on) => {
          setOther(on)
          if (!on) setSearch({ role: undefined })
        })}
      </div>
      {other && (
        <Input
          aria-label={t.somethingElse}
          autoFocus
          maxLength={200}
          value={search.role ?? ''}
          placeholder={t.rolePlaceholder}
          onChange={(e) => setSearch({ role: opt(e.target.value) })}
        />
      )}
      {tiles ? (
        // The one answer they must give, so it gets a panel of its own.
        <div className="flex flex-col gap-3 rounded-xl border bg-muted/60 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
          <div className="grid gap-1">
            <Label htmlFor={countryId}>{t.liveIn}</Label>
            <p className="text-sm text-muted-foreground">{t.liveInHint}</p>
          </div>
          <PickOne
            id={countryId}
            className="h-11 shrink-0 bg-background sm:w-60"
            options={countries}
            value={search.country}
            placeholder={t.pickOne}
            onChange={(v) => setSearch({ country: v })}
          />
        </div>
      ) : (
        <PickField
          label={t.liveIn}
          hint={t.liveInHint}
          className="sm:max-w-xs"
          value={search.country ?? ''}
          choices={countries}
          placeholder={t.pickOne}
          onChange={(v) => setSearch({ country: opt(v) })}
        />
      )}
    </div>
  )
}

export function JobsSection(props: SectionProps) {
  const t = useT().profile
  const search = props.p.jobSearch
  const picked = [...(search?.categories ?? []).map((k) => t.kinds[k]), search?.role].filter(Boolean) as string[]
  return (
    <ProfileCard
      id="jobs"
      title={t.jobsTitle}
      description={t.jobsDescription}
      fold={{ filled: picked.length > 0, summary: picked.join(', ') }}
    >
      <JobSearchFields {...props} />
    </ProfileCard>
  )
}

// ── What employers ask ──

export function FactsSection({ p, update }: SectionProps) {
  const t = useT().profile
  const setFacts = (patch: Partial<ProfileFacts>) => update((d) => ({ ...d, facts: { ...d.facts, ...patch } }))
  // Stored as stable keys, comma-joined ("full_time, contract"), like the extension.
  const jobTypes = (p.facts.jobType ?? '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  const setJobTypes = (keys: string[]) => setFacts({ jobType: keys.length ? keys.join(', ') : undefined })
  const f = p.facts
  const currencies = useCurrencyChoices()
  // New rates start in the local currency. Don't guess the currency of old rates.
  const currency = f.salaryCurrency || (f.salaryHourly != null || f.salaryMonthly != null
    ? undefined
    : currencyOfCountry(p.identity.country) ?? 'USD')
  const setPay = (patch: Partial<ProfileFacts>) => setFacts({ salaryCurrency: currency, ...patch })
  const fold = (values: unknown[]): Fold => {
    const n = values.filter((v) => v !== undefined && v !== null && v !== '').length
    return { filled: false, summary: n ? t.filledOf(n, values.length) : undefined }
  }
  return (
    <>
      <ProfileCard
        id="facts-pay"
        title={t.factsPayTitle}
        fold={fold([f.salaryHourly, f.salaryMonthly, f.noticeDays])}
      >
        <Grid wide>
          <PickField
            label={t.salaryCurrency}
            value={currency ?? ''}
            choices={currencies}
            placeholder={t.pickOne}
            onChange={(v) => setFacts({ salaryCurrency: opt(v) })}
          />
          <NumberField
            label={t.salaryHourly}
            value={f.salaryHourly}
            onChange={(v) => setPay({ salaryHourly: v })}
          />
          <NumberField
            label={t.salaryMonthly}
            value={f.salaryMonthly}
            onChange={(v) => setPay({ salaryMonthly: v })}
          />
          <NumberField
            label={t.noticeDays}
            hint={t.noticeDaysHint}
            value={f.noticeDays}
            onChange={(v) => setFacts({ noticeDays: v })}
          />
        </Grid>
      </ProfileCard>
      <ProfileCard
        id="facts-permit"
        title={t.factsPermitTitle}
        fold={fold([f.needsSponsorship, f.authorizedCountries, f.relocation])}
      >
        <Grid wide>
          <TextField
            label={t.needsSponsorship}
            value={f.needsSponsorship}
            placeholder={t.sponsorshipPlaceholder}
            onChange={(v) => setFacts({ needsSponsorship: opt(v) })}
          />
          <TextField
            label={t.authorizedCountries}
            value={f.authorizedCountries}
            placeholder={t.authorizedPlaceholder}
            onChange={(v) => setFacts({ authorizedCountries: opt(v) })}
          />
          <TextField label={t.relocation} value={f.relocation} onChange={(v) => setFacts({ relocation: opt(v) })} />
        </Grid>
      </ProfileCard>
      <ProfileCard
        id="facts-job"
        title={t.factsJobTitle}
        fold={fold([f.jobType, f.yearsOfExperience, f.englishLevel, f.timezone, f.hoursOverlap])}
      >
        <div className="grid gap-4">
          <Field label={t.jobType}>
            {() => (
              <div className="grid gap-2 sm:grid-cols-3">
                {CONTRACT_TYPES.map((key) => (
                  <CheckRow
                    key={key}
                    checked={jobTypes.includes(key)}
                    onChange={(on) => setJobTypes(on ? [...jobTypes, key] : jobTypes.filter((k) => k !== key))}
                  >
                    {t.contract[key]}
                  </CheckRow>
                ))}
              </div>
            )}
          </Field>
          <Grid wide>
            <TextField
              label={t.yearsOfExperience}
              value={f.yearsOfExperience}
              placeholder="5"
              onChange={(v) => setFacts({ yearsOfExperience: opt(v) })}
            />
            <TextField
              label={t.englishLevel}
              value={f.englishLevel}
              onChange={(v) => setFacts({ englishLevel: opt(v) })}
            />
            <TextField
              label={t.timezone}
              value={f.timezone}
              placeholder={t.timezonePlaceholder}
              onChange={(v) => setFacts({ timezone: opt(v) })}
            />
            <TextField
              label={t.hoursOverlap}
              value={f.hoursOverlap}
              placeholder={t.hoursPlaceholder}
              onChange={(v) => setFacts({ hoursOverlap: opt(v) })}
            />
          </Grid>
        </div>
      </ProfileCard>
    </>
  )
}

// ── Career highlights ──

export function HighlightsSection({ p, update }: SectionProps) {
  const t = useT().profile
  return (
    <ProfileCard
      id="highlights"
      title={t.highlightsTitle}
      description={t.highlightsDescription}
      fold={{ filled: p.highlights.length > 0, summary: p.highlights[0] }}
    >
      <LineList
        items={p.highlights}
        max={3}
        placeholder={t.highlightPlaceholder}
        addLabel={t.addHighlight}
        removeLabel={t.remove}
        onChange={(highlights) => update((d) => ({ ...d, highlights }))}
      />
    </ProfileCard>
  )
}

// ── Skills ──

export function SkillsSection({ p, update }: SectionProps) {
  const t = useT().profile
  const [showIndustries, setShowIndustries] = useState(p.industries.length > 0)
  return (
    <ProfileCard
      id="skills"
      title={t.skillsTitle}
      description={t.skillsDescription}
      fold={{
        filled: p.skills.length > 0,
        summary: p.skills
          .slice(0, 4)
          .map((x) => x.name)
          .join(', '),
      }}
    >
      <div className="grid gap-5">
        <Field label={t.skillsTitle}>
          {(id) => (
            <TagInput
              id={id}
              items={p.skills.map((s) => s.name)}
              placeholder={t.skillPlaceholder}
              removeLabel={t.removeTag}
              onChange={(names) =>
                update((d) => {
                  // Keep proficiency and category on the skills that stay.
                  const byName = new Map(d.skills.map((s) => [s.name.toLowerCase(), s]))
                  return { ...d, skills: names.map((name) => byName.get(name.toLowerCase()) ?? { name }) }
                })
              }
            />
          )}
        </Field>
        {showIndustries ? (
          <Field label={t.industries}>
            {(id) => (
              <TagInput
                id={id}
                items={p.industries}
                placeholder={t.industryPlaceholder}
                removeLabel={t.removeTag}
                onChange={(industries) => update((d) => ({ ...d, industries }))}
              />
            )}
          </Field>
        ) : (
          <button
            type="button"
            onClick={() => setShowIndustries(true)}
            className="justify-self-start text-sm font-medium text-brand-strong underline-offset-4 outline-none hover:underline focus-visible:underline"
          >
            + {t.industries}
          </button>
        )}
      </div>
    </ProfileCard>
  )
}

// ── Languages ──

export function LanguagesSection({ p, update }: SectionProps) {
  const t = useT().profile
  const { locale } = useLocale()
  const known = useMemo(() => languageList(locale).map((l) => ({ value: l.code, label: l.name })), [locale])
  const setAt = (i: number, patch: Partial<ProfileDoc['languages'][number]>) =>
    update((d) => ({ ...d, languages: d.languages.map((l, j) => (j === i ? { ...l, ...patch } : l)) }))
  return (
    <ProfileCard
      id="languages"
      title={t.languagesTitle}
      description={t.languagesDescription}
      fold={{ filled: p.languages.length > 0, summary: p.languages.map((l) => l.name).join(', ') }}
    >
      <div className="grid gap-3">
        {p.languages.map((l, i) => {
          // A language typed in by hand earlier (not in the list) stays pickable under its own name.
          const choices =
            l.langCode && !known.some((k) => k.value === l.langCode)
              ? [{ value: l.langCode, label: l.name }, ...known]
              : known
          return (
            <div key={i} className="flex items-start gap-2">
              <div className="grid flex-1 gap-2 sm:grid-cols-2">
                <ChoiceSelect
                  ariaLabel={t.language}
                  value={l.langCode}
                  choices={choices}
                  placeholder={l.name || t.language}
                  onChange={(code) => setAt(i, { langCode: code, name: code ? englishLanguageName(code) : '' })}
                />
                <ChoiceSelect
                  required
                  ariaLabel={t.level}
                  value={l.proficiency}
                  choices={LEVELS.map((level) => ({ value: level, label: t.levels[level] }))}
                  placeholder={t.level}
                  onChange={(v) => v && setAt(i, { proficiency: v as LanguageProficiency })}
                />
              </div>
              <RemoveButton
                label={t.remove}
                onClick={() => update((d) => ({ ...d, languages: d.languages.filter((_, j) => j !== i) }))}
              />
            </div>
          )
        })}
        <AddButton
          onClick={() =>
            update((d) => ({
              ...d,
              languages: [...d.languages, { langCode: '', name: '', proficiency: 'professional_working' }],
            }))
          }
        >
          {t.addLanguage}
        </AddButton>
      </div>
    </ProfileCard>
  )
}

// ── Certificates ──

export function CertificationsSection({ p, update }: SectionProps) {
  const t = useT().profile
  const setAt = (i: number, patch: Partial<ProfileDoc['certifications'][number]>) =>
    update((d) => ({ ...d, certifications: d.certifications.map((c, j) => (j === i ? { ...c, ...patch } : c)) }))
  return (
    <ProfileCard
      id="certificates"
      title={t.certificationsTitle}
      description={t.certificationsDescription}
      fold={{ filled: p.certifications.length > 0 }}
    >
      <div className="grid gap-3">
        {p.certifications.map((c, i) => (
          <div key={i} className="flex items-start gap-2">
            <div className="grid flex-1 gap-2 sm:grid-cols-[2fr_2fr_1fr]">
              <Input
                aria-label={t.certName}
                placeholder={t.certName}
                value={c.name}
                onChange={(e) => setAt(i, { name: e.target.value })}
              />
              <Input
                aria-label={t.issuer}
                placeholder={t.issuer}
                value={c.issuingOrganization ?? ''}
                onChange={(e) => setAt(i, { issuingOrganization: opt(e.target.value) })}
              />
              <Input
                aria-label={t.year}
                placeholder={t.year}
                type="number"
                inputMode="numeric"
                value={c.year ?? ''}
                onChange={(e) => setAt(i, { year: Number(e.target.value) || undefined })}
              />
            </div>
            <RemoveButton
              label={t.remove}
              onClick={() => update((d) => ({ ...d, certifications: d.certifications.filter((_, j) => j !== i) }))}
            />
          </div>
        ))}
        <AddButton onClick={() => update((d) => ({ ...d, certifications: [...d.certifications, { name: '' }] }))}>
          {t.addCertification}
        </AddButton>
      </div>
    </ProfileCard>
  )
}

// ── Links ──

export function LinksSection({ p, update }: SectionProps) {
  const t = useT().profile
  const slots: [keyof ProfileLinks, string, string][] = [
    ['linkedin', t.linkedin, 'https://linkedin.com/in/…'],
    ['website', t.website, 'https://'],
    ['portfolio', t.portfolio, 'https://'],
    ['github', t.github, 'https://github.com/…'],
    ['other', t.otherLink, 'https://'],
  ]
  return (
    <ProfileCard
      id="links"
      title={t.linksTitle}
      description={t.linksDescription}
      fold={{ filled: Object.values(p.links).some(Boolean) }}
    >
      <Grid>
        {slots.map(([key, label, placeholder]) => (
          <TextField
            key={key}
            type="url"
            label={label}
            placeholder={placeholder}
            value={p.links[key]}
            onChange={(v) => update((d) => ({ ...d, links: { ...d.links, [key]: opt(v) } }))}
          />
        ))}
      </Grid>
    </ProfileCard>
  )
}

// ── Cover letter ──

export function CoverLetterSection({ p, update }: SectionProps) {
  const t = useT().profile
  const words = (p.coverLetter ?? '').trim().split(/\s+/).filter(Boolean).length
  return (
    <section id="cover-letter" className="grid min-w-0 gap-3">
      <div>
        <h2 className="text-base font-semibold tracking-tight">{t.coverLetterTitle}</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">{t.coverLetterDescription}</p>
      </div>
      <TextAreaField
        label={<span className="sr-only">{t.coverLetterTitle}</span>}
        rows={18}
        value={p.coverLetter}
        placeholder={t.coverLetterPlaceholder}
        onChange={(v) => update((d) => ({ ...d, coverLetter: opt(v) }))}
      />
      <p className="text-xs text-muted-foreground tabular-nums">{t.coverLetterWords(words)}</p>
    </section>
  )
}

export function CoverLetterTips() {
  const t = useT().profile
  return (
    <aside className="h-fit space-y-3 rounded-xl bg-muted/50 p-5 lg:sticky lg:top-20">
      <h3 className="text-sm font-semibold">{t.coverLetterTipsTitle}</h3>
      <ul className="list-disc space-y-2 pl-4 text-sm leading-relaxed text-muted-foreground">
        {t.coverLetterTips.map((tip) => (
          <li key={tip}>{tip}</li>
        ))}
      </ul>
    </aside>
  )
}

// ── Europass extras ──

type Europass = NonNullable<ProfileDoc['europass']>
type DigitalArea = keyof NonNullable<Europass['digitalSkills']>
const DIGITAL_AREAS: DigitalArea[] = [
  'informationProcessing',
  'communication',
  'contentCreation',
  'safety',
  'problemSolving',
  'note',
]

export function EuropassSection({ p, update }: SectionProps) {
  const t = useT().profile
  const e = p.europass ?? {}
  const setEuropass = (patch: Partial<Europass>) => update((d) => ({ ...d, europass: { ...d.europass, ...patch } }))
  const info = e.additionalInformation ?? []
  const setInfo = (next: Europass['additionalInformation']) => setEuropass({ additionalInformation: next })
  return (
    <ProfileCard
      id="europass"
      title={t.europassTitle}
      description={t.europassDescription}
      fold={{
        filled:
          (e.communicationSkills?.length ?? 0) + (e.organisationalSkills?.length ?? 0) + info.length > 0 ||
          Object.values(e.digitalSkills ?? {}).some(Boolean),
      }}
    >
      <div className="grid gap-6">
        <Field label={t.communicationSkills}>
          {() => (
            <LineList
              multiline
              items={e.communicationSkills ?? []}
              addLabel={t.addLine}
              removeLabel={t.remove}
              onChange={(v) => setEuropass({ communicationSkills: v })}
            />
          )}
        </Field>
        <Field label={t.organisationalSkills}>
          {() => (
            <LineList
              multiline
              items={e.organisationalSkills ?? []}
              addLabel={t.addLine}
              removeLabel={t.remove}
              onChange={(v) => setEuropass({ organisationalSkills: v })}
            />
          )}
        </Field>
        <div className="grid gap-3">
          <p className="text-sm font-medium">{t.digitalSkills}</p>
          <Grid>
            {DIGITAL_AREAS.map((area) => (
              <TextField
                key={area}
                label={t.digital[area]}
                value={e.digitalSkills?.[area]}
                onChange={(v) => setEuropass({ digitalSkills: { ...e.digitalSkills, [area]: opt(v) } })}
              />
            ))}
          </Grid>
        </div>
        <div className="grid gap-3">
          <p className="text-sm font-medium">{t.additionalInfo}</p>
          {info.map((item, i) => (
            <div key={i} className="flex items-start gap-2">
              <div className="grid flex-1 gap-2 sm:grid-cols-[1fr_2fr]">
                <Input
                  aria-label={t.additionalLabel}
                  placeholder={t.additionalLabel}
                  value={item.label}
                  onChange={(ev) => setInfo(info.map((x, j) => (j === i ? { ...x, label: ev.target.value } : x)))}
                />
                <Input
                  aria-label={t.additionalValue}
                  placeholder={t.additionalValue}
                  value={item.value}
                  onChange={(ev) => setInfo(info.map((x, j) => (j === i ? { ...x, value: ev.target.value } : x)))}
                />
              </div>
              <RemoveButton label={t.remove} onClick={() => setInfo(info.filter((_, j) => j !== i))} />
            </div>
          ))}
          <AddButton onClick={() => setInfo([...info, { label: '', value: '' }])}>{t.addAdditional}</AddButton>
        </div>
      </div>
    </ProfileCard>
  )
}
