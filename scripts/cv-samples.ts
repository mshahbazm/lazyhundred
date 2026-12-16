// bun scripts/cv-samples.ts (Poppler and cwebp). One fictional profile shown
// in every design so guests can compare layouts without loading the PDF engine.
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { $ } from 'bun'
import { masterContent, renderCvPdfBytes, TEMPLATES } from '../packages/cv/src'
import { normalizeProfile } from '../packages/shared/src/profile'

const profile = normalizeProfile({
  identity: {
    firstName: 'Alex',
    lastName: 'Morgan',
    email: 'alex@example.com',
    location: 'Berlin, Germany',
    phone: '+44 7700 900123',
    nationality: 'British',
    dateOfBirth: '1993-05-12',
  },
  links: { website: 'alex.example.com' },
  headline: 'Senior Product Designer',
  summary:
    'Product designer with eight years of experience building accessible tools for public transport and travel. I work with researchers, engineers and operations teams to make everyday journeys easier to plan.',
  work: [
    {
      id: 'rail',
      title: 'Senior Product Designer',
      company: 'Northline Mobility',
      location: 'Berlin',
      startYear: 2022,
      startMonth: 4,
      isCurrent: true,
      highlights: [
        'Led the redesign of the rail booking flow across web and mobile, reducing the time to buy a ticket by 30%.',
        'Interviewed 45 commuters to understand how they plan journeys during service disruptions.',
        'Designed a shared library of 60 accessible components used by four product teams.',
        'Mentored two junior designers and ran weekly design reviews with engineering and research.',
      ],
    },
    {
      id: 'studio',
      title: 'Product Designer',
      company: 'Maple Travel Studio',
      location: 'London',
      startYear: 2019,
      startMonth: 6,
      endYear: 2022,
      endMonth: 3,
      highlights: [
        'Designed the first mobile journey planner for a regional bus network serving 120,000 passengers.',
        'Partnered with customer support to simplify refunds, reducing related requests by 18%.',
        'Prototyped route comparisons and tested them with passengers who use screen readers.',
      ],
    },
    {
      id: 'design',
      title: 'Junior Designer',
      company: 'Fieldwork Digital',
      location: 'London',
      startYear: 2017,
      startMonth: 9,
      endYear: 2019,
      endMonth: 5,
      highlights: [
        'Created responsive layouts and interactive prototypes for transit and tourism websites.',
        'Documented navigation patterns and tested wayfinding with first-time visitors.',
      ],
    },
  ],
  education: [
    {
      id: 'degree',
      degree: 'BA',
      fieldOfStudy: 'Interaction Design',
      school: 'London School of Design',
      startYear: 2014,
      endYear: 2017,
    },
  ],
  skills: [
    'Product design',
    'User research',
    'Prototyping',
    'Figma',
    'Design systems',
    'Accessibility',
    'Usability testing',
    'HTML',
    'CSS',
  ],
  languages: [
    { name: 'English', langCode: 'en', proficiency: 'native_bilingual' },
    { name: 'German', langCode: 'de', proficiency: 'professional_working' },
  ],
})
const dir = mkdtempSync(join(tmpdir(), 'cv-samples-'))
const out = join(import.meta.dir, '../apps/backend/resources/js/components/cvs/samples')
try {
  await $`mkdir -p ${out}`
  for (const { id } of TEMPLATES) {
    await Bun.write(join(dir, 'sample.pdf'), renderCvPdfBytes(profile, masterContent(profile), id))
    await $`pdftoppm -singlefile -scale-to-x 850 -scale-to-y -1 -png ${dir}/sample.pdf ${dir}/page`
    await $`cwebp -quiet -q 86 ${dir}/page.png -o ${out}/${id}.webp`
  }
} finally {
  rmSync(dir, { recursive: true, force: true })
}
