import { Link } from '@inertiajs/react'
import {
  ArrowDownIcon,
  CheckCircle2Icon,
  ChevronDownIcon,
  ChevronRightIcon,
  ClipboardListIcon,
  MessageSquareTextIcon,
  PlusIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { ShellBarActions } from '@/components/app/shell-slots'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useLocale, useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import { countryList, languageList } from '@/lib/places'
import type { Profile } from '@/types/profile'
import { ProfileRow, ProfileSection } from './display'
import type { ProfileDraft } from './draft'
import { EducationSection, WorkSection } from './history'
import { ProfileHeader, ProfileLink } from './profile-header'
import { SectionDialog, type Editor } from './section-dialog'

type Action = { label: string; editor: Editor }
type Edit = (editor: Editor) => void

function jumpTo(section: string) {
  const target = document.getElementById(section)
  target?.scrollIntoView({ block: 'start' })
  target?.focus({ preventScroll: true })
}

export function ProfileOverview({ draft }: { draft: ProfileDraft }) {
  const { profile: t, nav } = useT()
  const { locale } = useLocale()
  const [editor, edit] = useState<Editor | null>(null)
  const p = draft.doc
  const links = (['website', 'portfolio', 'linkedin', 'github', 'other'] as const).filter((key) => p.links[key])
  const skills = p.skills.map((skill) => skill.name)
  const languages = languageList(locale)

  // Bookmarks from the tabbed profile still land at the relevant section.
  useEffect(() => {
    const tab = new URLSearchParams(window.location.search).get('tab')
    if (tab === 'letter') edit('letter')
    if (tab === 'experience' || tab === 'application') jumpTo(tab)
  }, [])

  const optional: Action[] = []
  if (!p.highlights.length) optional.push({ label: t.highlightsTitle, editor: 'highlights' })
  if (!p.education.length) optional.push({ label: t.educationTitle, editor: { education: undefined } })
  if (!skills.length && !p.industries.length) optional.push({ label: t.skillsTitle, editor: 'skills' })
  if (!p.languages.length) optional.push({ label: t.languagesTitle, editor: 'languages' })
  if (!p.certifications.length) optional.push({ label: t.certificationsTitle, editor: 'certificates' })
  if (!links.length) optional.push({ label: t.linksTitle, editor: 'links' })

  return (
    <>
      {!draft.dirty && (
        <ShellBarActions>
          <Progress p={p} edit={edit} />
          <Button
            variant="ghost"
            size="sm"
            onClick={() => jumpTo('application')}
            aria-label={t.applicationInfo}
            title={t.applicationInfo}
          >
            <ClipboardListIcon />
            <span className="hidden sm:inline">{t.applicationInfo}</span>
            <ArrowDownIcon className="hidden sm:block" />
          </Button>
          <Button nativeButton={false} render={<Link href={pageHref('/profile/answers')} />} variant="outline">
            <MessageSquareTextIcon />
            {nav.answers}
          </Button>
        </ShellBarActions>
      )}
      <div className="@container space-y-10 pb-10 wrap-anywhere sm:space-y-12" inert={draft.saving}>
        <ProfileHeader p={p} edit={() => edit('identity')} />
        <ProfileSection title={t.about} edit={() => edit('summary')} add={!p.summary.trim() ? t.addLabel : undefined}>
          {p.summary.trim() ? (
            <p className="leading-[1.75] whitespace-pre-line text-muted-foreground">{p.summary}</p>
          ) : (
            <button
              type="button"
              onClick={() => edit('summary')}
              className="rounded text-left text-muted-foreground hover:text-foreground focus-ring"
            >
              {t.summaryPlaceholder}
            </button>
          )}
        </ProfileSection>
        <div id="experience" tabIndex={-1} className="scroll-mt-20 outline-none">
          <WorkSection work={p.work} edit={(work) => edit({ work })} />
        </div>
        {p.highlights.length > 0 && (
          <ProfileSection title={t.highlightsTitle} edit={() => edit('highlights')}>
            <ul className="list-disc space-y-1.5 pl-5 leading-relaxed text-muted-foreground">
              {p.highlights.map((text, i) => (
                <li key={i}>{text}</li>
              ))}
            </ul>
          </ProfileSection>
        )}
        {p.education.length > 0 && (
          <EducationSection education={p.education} edit={(education) => edit({ education })} />
        )}
        {p.certifications.length > 0 && (
          <ProfileSection title={t.certificationsTitle} edit={() => edit('certificates')}>
            <div className="mt-4 space-y-5">
              {p.certifications.map((cert, i) => (
                <ProfileRow key={i} label={cert.year}>
                  <p className="font-medium">{cert.name}</p>
                  {cert.issuingOrganization && <p className="text-muted-foreground">{cert.issuingOrganization}</p>}
                </ProfileRow>
              ))}
            </div>
          </ProfileSection>
        )}
        {(skills.length > 0 || p.industries.length > 0) && (
          <ProfileSection title={t.skillsTitle} edit={() => edit('skills')}>
            <p className="leading-7 text-muted-foreground">{skills.join(' · ')}</p>
            {p.industries.length > 0 && (
              <div className="mt-3">
                <ProfileRow label={t.industries}>{p.industries.join(', ')}</ProfileRow>
              </div>
            )}
          </ProfileSection>
        )}
        {p.languages.length > 0 && (
          <ProfileSection title={t.languagesTitle} edit={() => edit('languages')}>
            <div className="space-y-2">
              {p.languages.map((l, i) => (
                <ProfileRow key={i} label={languages.find((v) => v.code === l.langCode)?.name ?? l.name}>
                  {t.levels[l.proficiency]}
                </ProfileRow>
              ))}
            </div>
          </ProfileSection>
        )}
        {links.length > 0 && (
          <ProfileSection title={t.linksTitle} edit={() => edit('links')}>
            <div className="space-y-2">
              {links.map((key) => (
                <ProfileRow key={key} label={key === 'other' ? t.otherLink : t[key]}>
                  <ProfileLink value={p.links[key]!} />
                </ProfileRow>
              ))}
            </div>
          </ProfileSection>
        )}
        {optional.length > 0 && (
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="outline" />}>
              <PlusIcon />
              {t.addSection}
              <ChevronDownIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-56">
              {optional.map(({ label, editor }) => (
                <DropdownMenuItem key={label} onClick={() => edit(editor)}>
                  {label}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
        <ApplicationInfo p={p} edit={edit} />
      </div>
      {editor && <SectionDialog p={p} editor={editor} update={draft.update} close={() => edit(null)} />}
    </>
  )
}

function Progress({ p, edit }: { p: Profile; edit: Edit }) {
  const t = useT().profile
  const id = p.identity
  const checks: (Action & { done: boolean })[] = [
    { done: !!(id.firstName && id.email && id.phone), label: t.aboutTitle, editor: 'identity' },
    {
      done: !!(p.headline && p.summary),
      label: !p.headline ? t.headline : t.summary,
      editor: !p.headline ? 'identity' : 'summary',
    },
    { done: p.work.length > 0, label: t.workTitle, editor: { work: undefined } },
    { done: p.education.length > 0, label: t.educationTitle, editor: { education: undefined } },
    { done: p.skills.length > 0, label: t.skillsTitle, editor: 'skills' },
    { done: p.languages.length > 0, label: t.languagesTitle, editor: 'languages' },
    { done: !!p.coverLetter?.trim(), label: t.coverLetterTitle, editor: 'letter' },
  ]
  const missing = checks.filter((c) => !c.done)
  const done = checks.length - missing.length
  const progress = t.progressOf(done, checks.length)
  if (!missing.length)
    return (
      <span className="hidden items-center gap-1.5 text-sm text-muted-foreground sm:flex">
        <CheckCircle2Icon className="size-4 text-success" />
        {t.progressDone}
      </span>
    )
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" className="text-muted-foreground" aria-label={progress} />}>
        <svg viewBox="0 0 20 20" aria-hidden="true" className="size-5 -rotate-90" fill="none" strokeWidth={2.5}>
          <circle cx="10" cy="10" r="8" className="stroke-border" />
          <circle
            cx="10"
            cy="10"
            r="8"
            pathLength={checks.length}
            strokeDasharray={`${done} ${checks.length}`}
            className="stroke-brand"
          />
        </svg>
        <span className="hidden lg:inline">{progress}</span>
        <ChevronDownIcon className="size-3" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuGroup>
          <DropdownMenuLabel>
            {t.progressLead} · {progress}
          </DropdownMenuLabel>
          {missing.map(({ label, editor }) => (
            <DropdownMenuItem key={label} onClick={() => edit(editor)}>
              <PlusIcon />
              {label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function ApplicationInfo({ p, edit }: { p: Profile; edit: Edit }) {
  const t = useT().profile
  const { locale } = useLocale()
  const { facts: f, identity: id, jobSearch: search, europass: extra } = p
  const country = countryList(locale).find((c) => c.code === search?.country)?.name
  const jobs = [...(search?.categories ?? []).map((k) => t.kinds[k]), search?.role, country].filter(Boolean)
  const words = p.coverLetter?.trim().split(/\s+/).filter(Boolean).length
  const filled = (...values: unknown[]) => {
    const n = values.filter((v) => v != null && v !== '').length
    return n ? t.filledOf(n, values.length) : undefined
  }
  const rows: (Action & { summary?: string })[] = [
    { label: t.jobsTitle, editor: 'jobs', summary: jobs.join(' · ') },
    { label: t.coverLetterTitle, editor: 'letter', summary: words ? t.coverLetterWords(words) : undefined },
    { label: t.factsPayTitle, editor: 'pay', summary: filled(f.salaryHourly, f.salaryMonthly, f.noticeDays) },
    {
      label: t.factsPermitTitle,
      editor: 'permit',
      summary: filled(f.needsSponsorship, f.authorizedCountries, f.relocation),
    },
    {
      label: t.factsJobTitle,
      editor: 'hours',
      summary: filled(f.jobType, f.yearsOfExperience, f.englishLevel, f.timezone, f.hoursOverlap),
    },
    {
      label: t.personalTitle,
      editor: 'personal',
      summary: filled(id.dateOfBirth, id.nationality, id.sex, id.drivingLicence),
    },
    {
      label: t.europassTitle,
      editor: 'europass',
      summary: filled(
        extra?.communicationSkills?.[0],
        extra?.organisationalSkills?.[0],
        Object.values(extra?.digitalSkills ?? {}).find(Boolean),
        extra?.additionalInformation?.[0],
      ),
    },
  ]
  return (
    <section id="application" tabIndex={-1} className="scroll-mt-20 border-t pt-9 outline-none">
      <h2 className="mb-3 text-lg tracking-tight">{t.applicationInfo}</h2>
      <div className="divide-y">
        {rows.map(({ label, editor, summary }) => (
          <button
            key={label}
            type="button"
            onClick={() => edit(editor)}
            className="group flex w-full items-center gap-3 py-3.5 text-left text-[0.9375rem] hover:text-brand-strong focus-ring"
          >
            <span className="min-w-0">{label}</span>
            <span className="ml-auto max-w-[50%] text-right text-sm text-muted-foreground">
              {summary || t.addLabel}
            </span>
            <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground group-hover:text-brand-strong" />
          </button>
        ))}
      </div>
    </section>
  )
}
