// The CV template catalogue: every template there is, its format and what it
// needs. The one list: the dashboard and the extension pick from it, and the
// backend accepts a CV's templateId only from it (apps/backend/resumes/
// templates.go mirrors the ids: change them together). Pure data, no jsPDF,
// so a page script can import it.
//
// An ATS template is a set of design tokens the one ATS renderer interprets,
// not a separate code path, and stays ATS-safe: real text, standard fonts,
// no tables, no graphics, no photos. Europass and Lebenslauf have their own
// renderers (renderers/*).
//
// The lineup follows what demonstrably works in the market:
//  - single-column serif "Harvard" style: the finance/consulting/law standard
//  - compact single-column: the engineering favorite (Jake's-template family)
//  - modern minimal sans and accent-color professional: the builder-site core
//  - two-column sidebar: the perennial best-seller look for creative fields
//  - skills-first hybrid: the format that leads with a skills block

export type TemplateTag =
  | 'engineering'
  | 'data'
  | 'marketing'
  | 'sales'
  | 'finance'
  | 'consulting'
  | 'legal'
  | 'healthcare'
  | 'education'
  | 'creative'
  | 'operations'
  | 'hr'
  | 'executive'
  | 'student'

// A FORMAT is the document standard/region — it decides the STRUCTURE (which
// sections, personal fields, layout), and picks which renderer runs. Distinct
// from a template's visual tokens (the "style"). `ats` is the Anglo/ATS default
// that every legacy template belongs to; the others are regional standards with
// their own dedicated renderer in renderers/*.
export type FormatId = 'ats' | 'europass' | 'lebenslauf'

export interface ResumeTemplate {
  id: string
  /** The document format/standard this template renders as. Omitted = 'ats'. */
  format?: FormatId
  tags: TemplateTag[]
  font: 'helvetica' | 'times'
  /** Accent hex for name/rules/bullet markers; null = pure monochrome. */
  accent: string | null
  headerStyle: 'left' | 'centered' | 'bar'
  sectionStyle: 'rule' | 'caps' | 'accentRule' | 'sideRule'
  layout: 'single' | 'sidebar'
  density: 'normal' | 'compact'
  /** Skills block right under the summary (hybrid) instead of after experience. */
  skillsFirst: boolean
}

/** A template's format, defaulting legacy (Anglo/ATS) templates to 'ats'. */
export const templateFormat = (t: ResumeTemplate): FormatId => t.format ?? 'ats'

/** A user-facing FORMAT choice (the filter). `expects` lists identity fields the
 *  format wants — used to warn (never block) when the profile is missing them. */
export interface ResumeFormat {
  id: FormatId
  /** The key each app words the format with (its own locales). */
  labelKey: 'formatAts' | 'formatEuropass' | 'formatContinental'
  expects: ('photo' | 'dateOfBirth' | 'nationality')[]
}

export const FORMATS: ResumeFormat[] = [
  { id: 'ats', labelKey: 'formatAts', expects: [] },
  { id: 'europass', labelKey: 'formatEuropass', expects: ['photo'] }, // official Europass shows a photo
  { id: 'lebenslauf', labelKey: 'formatContinental', expects: ['photo', 'dateOfBirth', 'nationality'] },
]

export const TEMPLATES: ResumeTemplate[] = [
  {
    // The de-facto standard for consulting, banking and law. Serif, no color.
    id: 'harvard',
    tags: ['finance', 'consulting', 'legal', 'education'],
    font: 'times',
    accent: null,
    headerStyle: 'centered',
    sectionStyle: 'rule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Clean modern sans — the safe default for almost anyone.
    id: 'atlas',
    tags: ['engineering', 'operations', 'data'],
    font: 'helvetica',
    accent: null,
    headerStyle: 'left',
    sectionStyle: 'rule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Dense, compact, maximum content per page — long technical histories.
    id: 'onyx',
    tags: ['engineering', 'data'],
    font: 'helvetica',
    accent: null,
    headerStyle: 'left',
    sectionStyle: 'caps',
    layout: 'single',
    density: 'compact',
    skillsFirst: true,
  },
  {
    // Professional with a confident blue accent — business roles.
    id: 'azure',
    tags: ['marketing', 'sales', 'operations'],
    font: 'helvetica',
    accent: '#2563eb',
    headerStyle: 'left',
    sectionStyle: 'accentRule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Two-column with a skills sidebar — the classic best-seller look.
    id: 'meridian',
    tags: ['creative', 'marketing', 'hr'],
    font: 'helvetica',
    accent: '#0f766e',
    headerStyle: 'left',
    sectionStyle: 'accentRule',
    layout: 'sidebar',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Understated serif, centered name, thin rules — senior and executive.
    id: 'regent',
    tags: ['executive', 'finance', 'legal'],
    font: 'times',
    accent: null,
    headerStyle: 'centered',
    sectionStyle: 'caps',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Skills-first hybrid — career changers and skills-led screening.
    id: 'pivot',
    tags: ['data', 'student', 'operations'],
    font: 'helvetica',
    accent: '#334155',
    headerStyle: 'left',
    sectionStyle: 'sideRule',
    layout: 'single',
    density: 'normal',
    skillsFirst: true,
  },
  {
    // Bold color header band — creative and media applications.
    id: 'coral',
    tags: ['creative', 'marketing'],
    font: 'helvetica',
    accent: '#e11d48',
    headerStyle: 'bar',
    sectionStyle: 'accentRule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Elegant monochrome serif with spaced small caps — quiet confidence.
    id: 'ivory',
    tags: ['consulting', 'legal', 'education'],
    font: 'times',
    accent: null,
    headerStyle: 'left',
    sectionStyle: 'caps',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Sidebar layout in sober slate — technical roles that want structure.
    id: 'slate',
    tags: ['engineering', 'operations', 'data'],
    font: 'helvetica',
    accent: '#334155',
    headerStyle: 'left',
    sectionStyle: 'rule',
    layout: 'sidebar',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Warm amber accent — people-facing roles.
    id: 'amber',
    tags: ['healthcare', 'education', 'hr', 'sales'],
    font: 'helvetica',
    accent: '#b45309',
    headerStyle: 'left',
    sectionStyle: 'accentRule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  {
    // Fresh green, skills-forward — first jobs and internships.
    id: 'mint',
    tags: ['student', 'sales', 'hr'],
    font: 'helvetica',
    accent: '#059669',
    headerStyle: 'centered',
    sectionStyle: 'accentRule',
    layout: 'single',
    density: 'normal',
    skillsFirst: true,
  },
  {
    // The EU's official standardized CV. Its own dedicated renderer
    // (renderers/europass.ts) — the tokens below only seed the accent.
    id: 'europass',
    format: 'europass',
    tags: ['operations', 'education', 'executive'],
    font: 'helvetica',
    accent: '#003399', // EU blue
    headerStyle: 'left',
    sectionStyle: 'rule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
  // The post-2020 europa.eu editor designs — one shared renderer
  // (renderers/europassEditor.ts), selected by id. All under the europass
  // format; the plain `europass` above stays the legacy 2002–2017 layout.
  ...(['classic', 'modern', 'timeline', 'progress', 'accent', 'elegant'] as const).map(
    (d): ResumeTemplate => ({
      id: `europass-${d}`,
      format: 'europass',
      tags: ['operations', 'education', 'executive'],
      font: 'helvetica',
      accent: '#004494', // EU blue (sampled from the official app)
      headerStyle: 'left',
      sectionStyle: 'rule',
      layout: d === 'modern' || d === 'timeline' ? 'sidebar' : 'single',
      density: 'normal',
      skillsFirst: false,
    }),
  ),
  {
    // German tabellarischer Lebenslauf — its own renderer
    // (renderers/lebenslauf.ts).
    id: 'lebenslauf',
    format: 'lebenslauf',
    tags: ['operations', 'finance', 'engineering'],
    font: 'helvetica',
    accent: '#334155', // slate
    headerStyle: 'left',
    sectionStyle: 'rule',
    layout: 'single',
    density: 'normal',
    skillsFirst: false,
  },
]

/** The template a CV gets when nobody picked one (the backend's DefaultTemplate too). */
export const DEFAULT_TEMPLATE_ID = 'atlas'

/** Is this one of our templates? */
export const isTemplateId = (id: string | null | undefined): boolean => TEMPLATES.some((t) => t.id === id)

export function getTemplate(id: string | undefined): ResumeTemplate {
  return TEMPLATES.find((t) => t.id === id) ?? TEMPLATES.find((t) => t.id === DEFAULT_TEMPLATE_ID)!
}

export const ALL_TAGS: TemplateTag[] = [
  'engineering',
  'data',
  'marketing',
  'sales',
  'finance',
  'consulting',
  'legal',
  'healthcare',
  'education',
  'creative',
  'operations',
  'hr',
  'executive',
  'student',
]
