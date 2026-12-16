/**
 * "What this CV shows": tick jobs and skills in or out of a generated CV (as the extension's editor does).
 * Everything comes from the profile; nothing is written here. Saving draws the CV again and stores the PDF
 * with the new content.
 */
import { Link } from '@inertiajs/react'
import { normalizeProfile } from '@lazyhundred/shared/profile'
import { useState } from 'react'
import { flash } from '@/components/app/flash'
import { InlineError, PageHeader, Spinner } from '@/components/app/page'
import { ShellCrumbs } from '@/components/app/shell-slots'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { drawAndStore, type CvContent } from '@/components/cvs/draw'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { Resume, SavedProfile } from '@/types/account'

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

export default function CvContents({
  resume,
  profile: saved,
  content,
}: {
  resume: Resume
  profile: SavedProfile
  content: CvContent
}) {
  const profile = normalizeProfile(saved.data)
  const t = useT()
  const [draft, setDraft] = useState(content)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<unknown>(null)
  // The profile's skills, then any the CV has that the profile no longer lists.
  const skills = [
    ...profile.skills.map((s) => s.name),
    ...draft.skills.filter((s) => !profile.skills.some((p) => same(p.name, s))),
  ]
  const skillOn = (name: string) => draft.skills.some((s) => same(s, name))
  const jobOn = (id: string) => draft.work.some((w) => w.sourceId === id)

  const toggleJob = (id: string) => {
    if (jobOn(id)) {
      // A CV keeps at least one job.
      if (draft.work.length > 1) setDraft({ ...draft, work: draft.work.filter((w) => w.sourceId !== id) })
      return
    }
    const source = profile.work.find((w) => w.id === id)
    if (!source) return
    const order = new Map(profile.work.map((w, i) => [w.id, i]))
    const work = [...draft.work, { sourceId: id, bullets: source.highlights }].sort(
      (a, b) => (order.get(a.sourceId) ?? 99) - (order.get(b.sourceId) ?? 99),
    )
    setDraft({ ...draft, work })
  }
  const toggleSkill = (name: string) =>
    setDraft({
      ...draft,
      skills: skillOn(name) ? draft.skills.filter((s) => !same(s, name)) : [...draft.skills, name],
    })

  return (
    <div className="mx-auto grid max-w-3xl gap-6">
      <ShellCrumbs crumbs={[{ label: t.cvs.contentsTitle }]} />
      <PageHeader title={t.cvs.contentsTitle} description={t.cvs.contentsHint} className="mb-0" />
      <p className="font-medium">{resume.label || t.cvs.untitled}</p>
      <section className="grid gap-2">
        <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">{t.cvs.contentsJobs}</h3>
        {profile.work.map((w) => (
          <Tick
            key={w.id}
            checked={jobOn(w.id)}
            disabled={jobOn(w.id) && draft.work.length === 1}
            onChange={() => toggleJob(w.id)}
          >
            {[w.title, w.company].filter(Boolean).join(' · ')}
          </Tick>
        ))}
      </section>
      {skills.length > 0 && (
        <section className="grid gap-2">
          <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            {t.cvs.contentsSkills}
          </h3>
          <div className="grid gap-2 sm:grid-cols-2">
            {skills.map((name) => (
              <Tick key={name} checked={skillOn(name)} onChange={() => toggleSkill(name)}>
                {name}
              </Tick>
            ))}
          </div>
        </section>
      )}
      <InlineError error={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" render={<Link href={pageHref('/cvs')} />} nativeButton={false}>
          {t.common.cancel}
        </Button>
        <Button
          disabled={saving}
          onClick={async () => {
            setSaving(true)
            setError(null)
            try {
              await drawAndStore(resume.id, profile, resume.label, draft, resume.templateId)
              flash(t.cvs.contentsSaved)
            } catch (e) {
              setError(e)
            } finally {
              setSaving(false)
            }
          }}
        >
          {saving && <Spinner />}
          {t.cvs.save}
        </Button>
      </div>
    </div>
  )
}

function Tick({
  checked,
  disabled,
  onChange,
  children,
}: {
  checked: boolean
  disabled?: boolean
  onChange: () => void
  children: React.ReactNode
}) {
  return (
    <label className="flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2 text-sm has-disabled:cursor-default">
      <Checkbox checked={checked} disabled={disabled} onCheckedChange={onChange} />
      <span className="min-w-0 truncate">{children}</span>
    </label>
  )
}
