import { useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useT } from '@/i18n'
import { uid, type EducationEntry, type WorkEntry, type Profile } from '@/types/profile'
import { applySection } from './draft'
import { EducationForm, newestFirst, WorkForm } from './history'
import {
  AboutSection,
  CertificationsSection,
  CoverLetterSection,
  EuropassSection,
  FactsSection,
  HighlightsSection,
  JobSearchFields,
  LanguagesSection,
  LinksSection,
  PersonalSection,
  SkillsSection,
  SummarySection,
  type SectionProps,
} from './sections'

type FieldGroup =
  | 'identity'
  | 'summary'
  | 'skills'
  | 'highlights'
  | 'languages'
  | 'certificates'
  | 'links'
  | 'jobs'
  | 'pay'
  | 'permit'
  | 'hours'
  | 'letter'
  | 'personal'
  | 'europass'
export type Editor = FieldGroup | { work: WorkEntry | undefined } | { education: EducationEntry | undefined }

type Props = SectionProps & { editor: Editor; close: () => void }

/** Work and education edit one entry. All other editors work on a temporary copy until Done. */
export function SectionDialog(props: Props) {
  const { editor, update, close } = props
  const popup = useRef<HTMLDivElement>(null)
  const apply: SectionProps['update'] = (change) => {
    update(change)
    close()
  }
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        ref={popup}
        initialFocus={editor === 'pay' ? popup : undefined}
        className="max-h-[calc(100dvh-2rem)] grid-cols-1 overflow-y-auto scroll-pb-20 sm:max-w-2xl"
      >
        {typeof editor === 'string' ? (
          <FieldEditor {...props} editor={editor} />
        ) : 'work' in editor ? (
          <WorkForm
            initial={editor.work ?? { id: uid(), company: '', title: '', isCurrent: false, skills: [], highlights: [] }}
            isNew={!editor.work}
            onDone={(entry) =>
              apply((d) => ({
                ...d,
                work: newestFirst(
                  editor.work ? d.work.map((w) => (w.id === entry.id ? entry : w)) : [entry, ...d.work],
                ),
              }))
            }
            onRemove={() => apply((d) => ({ ...d, work: d.work.filter((w) => w.id !== editor.work?.id) }))}
          />
        ) : (
          <EducationForm
            initial={editor.education ?? { id: uid(), school: '', degree: '' }}
            isNew={!editor.education}
            onDone={(entry) =>
              apply((d) => ({
                ...d,
                education: editor.education
                  ? d.education.map((e) => (e.id === entry.id ? entry : e))
                  : [...d.education, entry],
              }))
            }
            onRemove={() =>
              apply((d) => ({ ...d, education: d.education.filter((e) => e.id !== editor.education?.id) }))
            }
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

// When adding a section, start with the first row ready to fill.
function startEditing(p: Profile, editor: FieldGroup): Profile {
  if (editor === 'highlights' && !p.highlights.length) return { ...p, highlights: [''] }
  if (editor === 'certificates' && !p.certifications.length) return { ...p, certifications: [{ name: '' }] }
  if (editor === 'languages' && !p.languages.length)
    return { ...p, languages: [{ name: '', langCode: '', proficiency: 'professional_working' }] }
  return p
}

function FieldEditor({ p, update, editor, close }: SectionProps & { editor: FieldGroup; close: () => void }) {
  const { profile: t, common } = useT()
  const [initial] = useState(p)
  const [copy, setCopy] = useState(() => startEditing(p, editor))
  const fields = { p: copy, update: setCopy }
  const { title, description, body } = {
    identity: { title: t.editProfile, description: t.aboutDescription, body: <AboutSection {...fields} /> },
    summary: { title: t.about, description: '', body: <SummarySection {...fields} /> },
    skills: { title: t.skillsTitle, description: t.skillsDescription, body: <SkillsSection {...fields} /> },
    highlights: {
      title: t.highlightsTitle,
      description: t.highlightsDescription,
      body: <HighlightsSection {...fields} />,
    },
    languages: { title: t.languagesTitle, description: t.languagesDescription, body: <LanguagesSection {...fields} /> },
    certificates: {
      title: t.certificationsTitle,
      description: t.certificationsDescription,
      body: <CertificationsSection {...fields} />,
    },
    links: { title: t.linksTitle, description: t.linksDescription, body: <LinksSection {...fields} /> },
    jobs: { title: t.jobsTitle, description: t.jobsDescription, body: <JobSearchFields {...fields} /> },
    pay: { title: t.factsPayTitle, description: t.factsDescription, body: <FactsSection part="pay" {...fields} /> },
    permit: {
      title: t.factsPermitTitle,
      description: t.factsDescription,
      body: <FactsSection part="permit" {...fields} />,
    },
    hours: { title: t.factsJobTitle, description: t.factsDescription, body: <FactsSection part="hours" {...fields} /> },
    letter: {
      title: t.coverLetterTitle,
      description: t.coverLetterDescription,
      body: <CoverLetterSection {...fields} />,
    },
    personal: { title: t.personalTitle, description: t.personalDescription, body: <PersonalSection {...fields} /> },
    europass: { title: t.europassTitle, description: t.europassDescription, body: <EuropassSection {...fields} /> },
  }[editor]
  return (
    <>
      <DialogHeader className="pr-8">
        <DialogTitle>{title}</DialogTitle>
        {description && <DialogDescription>{description}</DialogDescription>}
      </DialogHeader>
      {body}
      <DialogFooter className="sticky -bottom-4 z-10 flex-row justify-end bg-popover">
        <DialogClose render={<Button variant="outline" />}>{common.cancel}</DialogClose>
        <Button
          onClick={() => {
            update((doc) => applySection(doc, initial, copy))
            close()
          }}
        >
          {t.done}
        </Button>
      </DialogFooter>
    </>
  )
}
