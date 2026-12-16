// The master CV's content: the whole profile, nothing chosen or rewritten.
// The backend builds the stored master CV the same way (resumes/build.go,
// MasterContent); here it draws the template picker's previews from the
// person's own profile without a round trip.

import type { Profile, TailoredResume } from '@lazyhundred/shared/profile'

export function masterContent(profile: Profile): TailoredResume {
  return {
    label: 'Master CV',
    headline: profile.headline,
    summary: profile.summary,
    highlights: profile.highlights,
    skills: profile.skills.map((s) => s.name),
    work: profile.work.map((w) => ({ sourceId: w.id, bullets: w.highlights })),
    educationIds: profile.education.map((e) => e.id),
  }
}
