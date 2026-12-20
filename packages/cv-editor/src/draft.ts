// What the editor changes, as plain functions over one draft: the profile (the
// facts every CV shares) and this CV's content (what it shows and its own
// wording). Nothing here draws or saves; the hosts save what `finish` returns.

import { type EducationEntry, type Profile, type TailoredResume, type WorkEntry, uid } from '@lazyhundred/shared/profile'

/** A CV's content as stored: what it shows, plus a tailoring's gaps (kept, never shown here). */
export type CvContent = TailoredResume & { gaps?: string[] }

export type Draft = {
  profile: Profile
  content: CvContent
  /** A job's lines while it is left off the CV, so putting it back restores them. Not saved. */
  stash: Record<string, string[]>
}

export const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

export function startDraft(profile: Profile, content: CvContent): Draft {
  return { profile, content, stash: {} }
}

export function setIdentity(d: Draft, key: 'firstName' | 'lastName' | 'email' | 'phone' | 'location', value: string): Draft {
  return { ...d, profile: { ...d.profile, identity: { ...d.profile.identity, [key]: value } } }
}

export function setContent(d: Draft, patch: Partial<CvContent>): Draft {
  return { ...d, content: { ...d.content, ...patch } }
}

export function setJob(d: Draft, id: string, patch: Partial<WorkEntry>): Draft {
  return { ...d, profile: { ...d.profile, work: d.profile.work.map((w) => (w.id === id ? { ...w, ...patch } : w)) } }
}

export function setBullets(d: Draft, id: string, bullets: string[]): Draft {
  return setContent(d, { work: d.content.work.map((w) => (w.sourceId === id ? { ...w, bullets } : w)) })
}

/** Jobs on the CV, in the CV's order, with their facts. */
export function shownJobs(d: Draft): { job: WorkEntry; bullets: string[] }[] {
  const byId = new Map(d.profile.work.map((w) => [w.id, w]))
  return d.content.work.flatMap((v) => {
    const job = byId.get(v.sourceId)
    return job ? [{ job, bullets: v.bullets }] : []
  })
}

export const hiddenJobs = (d: Draft) => d.profile.work.filter((w) => !d.content.work.some((v) => v.sourceId === w.id))

export function hideJob(d: Draft, id: string): Draft {
  if (d.content.work.length <= 1) return d
  const line = d.content.work.find((v) => v.sourceId === id)
  return {
    ...setContent(d, { work: d.content.work.filter((v) => v.sourceId !== id) }),
    stash: line ? { ...d.stash, [id]: line.bullets } : d.stash,
  }
}

/** Back on the CV where the profile has it, with the lines it had here (or the profile's). */
export function showJob(d: Draft, id: string): Draft {
  const job = d.profile.work.find((w) => w.id === id)
  if (!job) return d
  const order = new Map(d.profile.work.map((w, i) => [w.id, i]))
  const work = [...d.content.work, { sourceId: id, bullets: d.stash[id] ?? job.highlights }].sort(
    (a, b) => (order.get(a.sourceId) ?? 0) - (order.get(b.sourceId) ?? 0),
  )
  return setContent(d, { work })
}

/** A new job at the top: the newest goes first on a CV. Returns its id to focus it. */
export function addJob(d: Draft): [Draft, string] {
  const id = uid()
  const job: WorkEntry = { id, company: '', title: '', isCurrent: false, skills: [], highlights: [] }
  return [
    {
      ...d,
      profile: { ...d.profile, work: [job, ...d.profile.work] },
      content: { ...d.content, work: [{ sourceId: id, bullets: [''] }, ...d.content.work] },
    },
    id,
  ]
}

export function moveJob(d: Draft, id: string, by: -1 | 1): Draft {
  const work = [...d.content.work]
  const i = work.findIndex((v) => v.sourceId === id)
  const j = i + by
  if (i < 0 || j < 0 || j >= work.length) return d
  ;[work[i], work[j]] = [work[j]!, work[i]!]
  return setContent(d, { work })
}

export function setSchool(d: Draft, id: string, patch: Partial<EducationEntry>): Draft {
  return {
    ...d,
    profile: { ...d.profile, education: d.profile.education.map((e) => (e.id === id ? { ...e, ...patch } : e)) },
  }
}

export function shownSchools(d: Draft): EducationEntry[] {
  const byId = new Map(d.profile.education.map((e) => [e.id, e]))
  return d.content.educationIds.flatMap((id) => byId.get(id) ?? [])
}

export const hiddenSchools = (d: Draft) => d.profile.education.filter((e) => !d.content.educationIds.includes(e.id))

export const hideSchool = (d: Draft, id: string) =>
  setContent(d, { educationIds: d.content.educationIds.filter((x) => x !== id) })

export function showSchool(d: Draft, id: string): Draft {
  const order = new Map(d.profile.education.map((e, i) => [e.id, i]))
  const educationIds = [...d.content.educationIds, id].sort((a, b) => (order.get(a) ?? 0) - (order.get(b) ?? 0))
  return setContent(d, { educationIds })
}

export function addSchool(d: Draft): [Draft, string] {
  const id = uid()
  return [
    {
      ...d,
      profile: { ...d.profile, education: [{ id, school: '', degree: '' }, ...d.profile.education] },
      content: { ...d.content, educationIds: [id, ...d.content.educationIds] },
    },
    id,
  ]
}

/** Profile skills this CV doesn't show: offered to add back. */
export const skillSuggestions = (d: Draft) =>
  d.profile.skills.map((s) => s.name).filter((name) => !d.content.skills.some((s) => same(s, name)))

const lines = (list: string[]) => list.map((s) => s.trim()).filter(Boolean)

/**
 * The draft as it is saved: blank lines and blank new entries dropped, text
 * trimmed, a new job's lines also kept as its profile lines (so the next CV
 * built from the profile has them). `profileChanged` says whether the
 * profile needs saving at all; the content is always saved with the PDF.
 */
export function finish(d: Draft, saved: Profile): { profile: Profile; content: CvContent; profileChanged: boolean } {
  const known = new Set(saved.work.map((w) => w.id))
  const knownSchools = new Set(saved.education.map((e) => e.id))
  const bulletsOf = new Map(d.content.work.map((v) => [v.sourceId, lines(v.bullets)]))
  const work = d.profile.work
    .map((w) => ({ ...w, title: w.title.trim(), company: w.company.trim(), location: w.location?.trim() || undefined }))
    .filter((w) => known.has(w.id) || w.title || w.company)
    .map((w) => (known.has(w.id) ? w : { ...w, highlights: bulletsOf.get(w.id) ?? [] }))
  const education = d.profile.education
    .map((e) => ({ ...e, school: e.school.trim(), degree: e.degree.trim(), fieldOfStudy: e.fieldOfStudy?.trim() || undefined }))
    .filter((e) => knownSchools.has(e.id) || e.school || e.degree)
  const keptJobs = new Set(work.map((w) => w.id))
  const keptSchools = new Set(education.map((e) => e.id))
  const identity = Object.fromEntries(
    Object.entries(d.profile.identity).map(([k, v]) => [k, typeof v === 'string' ? v.trim() : v]),
  ) as Profile['identity']
  const profile: Profile = { ...d.profile, identity, work, education }
  const skills: string[] = []
  for (const s of lines(d.content.skills)) if (!skills.some((x) => same(x, s))) skills.push(s)
  const content: CvContent = {
    ...d.content,
    headline: d.content.headline.trim(),
    summary: d.content.summary.trim(),
    highlights: lines(d.content.highlights),
    skills,
    work: d.content.work.filter((v) => keptJobs.has(v.sourceId)).map((v) => ({ ...v, bullets: lines(v.bullets) })),
    educationIds: d.content.educationIds.filter((id) => keptSchools.has(id)),
  }
  return { profile, content, profileChanged: JSON.stringify(profile) !== JSON.stringify(saved) }
}
