// Europass — the SIX designs the post-2020 europa.eu editor generates
// (Classic, Accent, Elegant, Modern, Timeline, Progress). One renderer, one
// shared set of primitives (circular photo, mixed-style detail flow,
// section rules); each design is a layout function selected by template id.
// Built to match real editor output (data extracted from official exports).

import { jsPDF } from 'jspdf'
import type { Profile, TailoredResume, WorkEntry, EducationEntry } from '@lazyhundred/shared/profile'
import type { ResumeTemplate } from '../catalogue'
import { Cursor, MARGIN, PAGE_H, PAGE_W, painter } from './shared'
import { addDmSans } from '../fonts/dmSans'

const INK = '#2b2b2b'
const META = '#6a6a6a' // dates / secondary
const RULE = '#c2c2c2'
const BAND = '#f2f2f2'
const LINK = '#1a5fb4'

const pad2 = (n: number) => String(n).padStart(2, '0')
/** Editor date: DD/MM/YYYY (day defaults to 01 — we store month precision). */
const fmtMY = (y?: number, m?: number) => (y ? `${pad2(1)}/${m ? pad2(m) : '01'}/${y}` : '')
const fmtY = (y?: number) => (y ? String(y) : '')
function workRange(w: WorkEntry): string {
  const s = fmtMY(w.startYear, w.startMonth)
  const e = w.isCurrent ? 'Current' : fmtMY(w.endYear, w.endMonth)
  return [s, e].filter(Boolean).join(' - ')
}
function eduRange(e: EducationEntry): string {
  const s = fmtY(e.startYear)
  const en = e.isCurrent ? 'Current' : fmtY(e.endYear)
  return [s, en].filter(Boolean).join(' - ')
}

/** Render a circular photo. jsPDF's clip() isn't honoured by many PDF viewers,
 *  so instead we draw the square image then paint a thick `bg`-coloured annulus
 *  over the four corners (the surrounding area is a solid fill), leaving a clean
 *  circle. Robust in every viewer. `bg` MUST match the area behind the photo. */
function circleImage(doc: jsPDF, url: string, cx: number, cy: number, r: number, bg: string) {
  const fmt = url.startsWith('data:image/png') ? 'PNG' : 'JPEG'
  try {
    doc.addImage(url, fmt, cx - r, cy - r, r * 2, r * 2)
  } catch {
    return // a broken image must never break the CV
  }
  // Corner of the square sits at r·√2 ≈ 1.414r from centre; a ring from r→1.5r
  // covers it. Stroke width = 0.5r, centred at 1.25r, nudged in to avoid a seam.
  const rw = r * 0.52
  doc.setDrawColor(bg)
  doc.setLineWidth(rw)
  doc.circle(cx, cy, r + rw / 2 - 0.4, 'S')
}

/** The Europass CEFR self-assessment table (the real Classic language grid):
 *  Understanding (Listening, Reading) · Speaking (Spoken production, Spoken
 *  interaction) · Writing; one row per language, light-gray data rows, thin
 *  column dividers, no outer box. Levels in CefrSkills order remapped to the
 *  official column order (production before interaction). */
function drawLangTable(doc: jsPDF, p: ReturnType<typeof painter>, c: Cursor, langs: { name: string; l: string[] }[]) {
  const DIV = '#d7d7d7'
  const ROW = '#f5f5f5'
  const HTX = '#4a4a4a'
  const nameW = Math.max(90, c.w * 0.2)
  const cw = (c.w - nameW) / 5
  const GH = 15 // group header
  const SH = 17 // sub header
  const DH = 22 // data row
  p.ensure(c, GH + SH + langs.length * DH + 4)
  const x0 = c.x
  const xs = [x0 + nameW, x0 + nameW + cw, x0 + nameW + cw * 2, x0 + nameW + cw * 3, x0 + nameW + cw * 4, x0 + c.w]
  let y = c.y
  const centre = (txt: string, x: number, w: number, yy: number, size: number, bold = false, color = HTX) => {
    p.setFont(bold, size, color)
    for (const ln of doc.splitTextToSize(txt, w - 4) as string[]) {
      doc.text(ln, x + w / 2, yy, { align: 'center' })
    }
  }
  // Group header (Understanding / Speaking / Writing)
  centre('Understanding', xs[0], cw * 2, y + 10, 8.5, true)
  centre('Speaking', xs[2], cw * 2, y + 10, 8.5, true)
  centre('Writing', xs[4], cw, y + 10, 8.5, true)
  y += GH
  // Sub header
  const subs = ['Listening', 'Reading', 'Spoken production', 'Spoken interaction', 'Writing']
  subs.forEach((s, i) => centre(s, xs[i], cw, y + 11, 6.8))
  y += SH
  // Data rows
  langs.forEach((lang) => {
    doc.setFillColor(ROW)
    doc.rect(x0, y, c.w, DH, 'F')
    p.setFont(true, 9.5, INK)
    doc.text(lang.name, x0 + 4, y + DH / 2 + 3)
    lang.l.forEach((lv, i) => centre(lv, xs[i], cw, y + DH / 2 + 3, 9.5, false, INK))
    y += DH
  })
  // Thin vertical dividers at each skill-column boundary (below the group row).
  doc.setDrawColor(DIV)
  doc.setLineWidth(0.5)
  const top = c.y + GH
  for (const bx of [xs[0], xs[1], xs[2], xs[3], xs[4]]) doc.line(bx, top, bx, y)
  c.y = y + 4
}

type Seg = { t: string; bold?: boolean; color?: string; underline?: boolean }
/** Word-wrapped flow of mixed-style segments (labels, values, underlined links),
 *  separated by " | ". `size` sets the type size. Returns the y after the last
 *  line. */
function flowSegments(doc: jsPDF, p: ReturnType<typeof painter>, segs: Seg[], x: number, y: number, maxW: number, lh: number, size = 9, sepColor = META): number {
  let cx = x
  let cy = y
  const space = () => {
    p.setFont(false, size, INK)
    return doc.getTextWidth(' ')
  }
  segs.forEach((seg, i) => {
    if (i > 0) {
      p.setFont(false, size, sepColor)
      const sw = doc.getTextWidth('  |  ')
      if (cx + sw > x + maxW) {
        cx = x
        cy += lh
      }
      doc.text('  |  ', cx, cy)
      cx += sw
    }
    const words = seg.t.split(/(\s+)/).filter((w) => w.length)
    for (const w of words) {
      p.setFont(seg.bold ?? false, size, seg.color ?? INK)
      const ww = doc.getTextWidth(w)
      if (w.trim() && cx + ww > x + maxW) {
        cx = x
        cy += lh
      }
      doc.text(w, cx, cy)
      if (seg.underline && w.trim()) {
        doc.setDrawColor(seg.color ?? INK)
        doc.setLineWidth(0.4)
        doc.line(cx, cy + 1.3, cx + ww, cy + 1.3)
      }
      cx += w.trim() ? ww : space()
    }
  })
  return cy
}

/** Header personal-detail segments. Classic uses bold labels; Modern uses
 *  regular labels with "Mobile phone"/"Home address" wording. Links are blue and
 *  underlined in both. */
function detailSegs(profile: Profile, style: 'classic' | 'modern' = 'classic'): Seg[] {
  const id = profile.identity
  const b = style === 'classic'
  const phoneLabel = b ? 'Phone: ' : 'Mobile phone: '
  const addrLabel = b ? 'Address: ' : 'Home address: '
  const segs: Seg[] = []
  const lbl = (t: string): Seg => ({ t, bold: b })
  if (id.dateOfBirth) segs.push(lbl('Date of birth: '), { t: id.dateOfBirth })
  if (id.sex) segs.push(lbl('Gender: '), { t: id.sex })
  if (id.nationality) segs.push(lbl('Nationality: '), { t: id.nationality })
  if (id.phone) segs.push(lbl(phoneLabel), { t: id.phone })
  if (id.email) segs.push(lbl('Email address: '), { t: id.email, color: LINK, underline: true })
  if (profile.links.website) segs.push(lbl('Website: '), { t: profile.links.website, color: LINK, underline: true })
  if (profile.links.linkedin) segs.push(lbl('LinkedIn: '), { t: profile.links.linkedin, color: LINK, underline: true })
  if (id.location) segs.push(lbl(addrLabel), { t: id.location })
  return segs
}

// Resolve the tailored work/education entries against the profile source rows.
function resolveWork(profile: Profile, variant: TailoredResume) {
  const byId = new Map(profile.work.map((w) => [w.id, w]))
  return variant.work.map((v) => ({ v, w: byId.get(v.sourceId) })).filter((e) => e.w) as { v: TailoredResume['work'][number]; w: WorkEntry }[]
}
function resolveEdu(profile: Profile, variant: TailoredResume) {
  const byId = new Map(profile.education.map((e) => [e.id, e]))
  return variant.educationIds.map((i) => byId.get(i)).filter(Boolean) as EducationEntry[]
}

export function renderEuropassEditor(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  // Only Classic is implemented so far; the others fall back to it until built.
  switch (tpl.id) {
    case 'europass-modern':
      return modern(profile, variant, tpl)
    case 'europass-timeline':
      return timeline(profile, variant, tpl)
    case 'europass-progress':
      return progress(profile, variant, tpl)
    case 'europass-accent':
      return accent(profile, variant, tpl)
    case 'europass-elegant':
      return elegant(profile, variant, tpl)
    case 'europass-classic':
    default:
      return classic(profile, variant, tpl)
  }
}

// A mixed-SIZE inline flow: groups separated by " | " (at sepSize/sepColor);
// pieces within a group render contiguously. Word-wraps to maxW. Returns the y
// of the last baseline. Used to match the official Classic's per-run type.
type Piece = { t: string; size?: number; bold?: boolean; color?: string; underline?: boolean }
function inlineGroups(
  doc: jsPDF,
  p: ReturnType<typeof painter>,
  groups: Piece[][],
  x: number,
  y: number,
  maxW: number,
  lh: number,
  sepSize: number,
  sepColor: string,
  defColor = '#000000',
): number {
  let cx = x
  let cy = y
  const put = (t: string, size: number, bold: boolean, color: string, underline?: boolean) => {
    for (const tok of t.split(/(\s+)/).filter((s) => s.length)) {
      p.setFont(bold, size, color)
      const w = doc.getTextWidth(tok)
      if (tok.trim() && cx + w > x + maxW) {
        cx = x
        cy += lh
      }
      if (tok.trim()) {
        doc.text(tok, cx, cy)
        if (underline) {
          doc.setDrawColor(color)
          doc.setLineWidth(0.5)
          doc.line(cx, cy + 1.6, cx + w, cy + 1.6)
        }
      }
      cx += w
    }
  }
  groups.forEach((g, i) => {
    if (i > 0) {
      p.setFont(false, sepSize, sepColor)
      const sw = doc.getTextWidth(' | ')
      if (cx + sw > x + maxW) {
        cx = x
        cy += lh
      }
      doc.text(' | ', cx, cy)
      cx += sw
    }
    for (const pc of g) put(pc.t, pc.size ?? 10, pc.bold ?? false, pc.color ?? defColor, pc.underline)
  })
  return cy
}

/** Header personal-detail groups for Classic (labels regular black, links blue
 *  underlined), matching the official SVG. */
function detailGroups(profile: Profile, link: string): Piece[][] {
  const id = profile.identity
  const g: Piece[][] = []
  if (id.dateOfBirth) g.push([{ t: `Date of birth: ${id.dateOfBirth}` }])
  if (id.sex) g.push([{ t: `Gender: ${id.sex}` }])
  if (id.nationality) g.push([{ t: `Nationality: ${id.nationality}` }])
  if (id.phone) g.push([{ t: `Phone: ${id.phone}` }])
  if (id.email) g.push([{ t: 'Email address: ' }, { t: id.email, color: link, underline: true }])
  if (profile.links.website) g.push([{ t: 'Website: ' }, { t: profile.links.website, color: link, underline: true }])
  if (profile.links.linkedin) g.push([{ t: 'LinkedIn: ' }, { t: profile.links.linkedin, color: link, underline: true }])
  if (id.location) g.push([{ t: `Address: ${id.location}` }])
  return g
}

/** The official Classic CEFR table: name + five 86pt columns, un-filled header
 *  (Understanding/Speaking/Writing over the five skills), #F5F5F5 data rows,
 *  three thin 0.2pt group dividers. */
function classicLangTable(doc: jsPDF, p: ReturnType<typeof painter>, c: Cursor, langs: { name: string; l: string[] }[], L: number, R: number) {
  const GRAY = '#5A5959'
  const cellW = (R - L) / 6
  const xs = [0, 1, 2, 3, 4, 5, 6].map((k) => L + k * cellW)
  const GH = 25
  const SH = 19
  const RH = 30
  p.ensure(c, GH + SH + langs.length * RH + 6)
  const top = c.y
  const ctr = (t: string, x0: number, x1: number, yy: number, size: number, bold: boolean, color: string) => {
    p.setFont(bold, size, color)
    doc.text(t, (x0 + x1) / 2, yy, { align: 'center' })
  }
  ctr('Understanding', xs[1], xs[3], top + 11, 10, true, GRAY)
  ctr('Speaking', xs[3], xs[5], top + 11, 10, true, GRAY)
  ctr('Writing', xs[5], xs[6], top + 11, 10, true, GRAY)
  ;[
    ['Listening', xs[1], xs[2]],
    ['Reading', xs[2], xs[3]],
    ['Spoken production', xs[3], xs[4]],
    ['Spoken interaction', xs[4], xs[5]],
  ].forEach(([s, a, b]) => ctr(s as string, a as number, b as number, top + GH + 12, 8, false, GRAY))
  let ry = top + GH + SH
  for (const lang of langs) {
    doc.setFillColor('#F5F5F5')
    doc.rect(L, ry, R - L, 24, 'F')
    p.setFont(true, 10, '#000000')
    doc.text(lang.name, L, ry + 15.5)
    for (let i = 0; i < 5; i++) ctr(lang.l[i] ?? '', xs[i + 1], xs[i + 2] ?? R, ry + 15.5, 10, false, '#000000')
    ry += RH
  }
  doc.setDrawColor('#000000')
  doc.setLineWidth(0.2)
  for (const bx of [xs[1], xs[3], xs[5]]) doc.line(bx, top, bx, ry - (RH - 24))
  c.y = ry
}

// ------------------------------------------------------------------ CLASSIC --
// Pixel-matched to the official europa.eu editor's "Classic" SVG export: 39pt
// margins, a 148pt #F5F5F5 header band (circular photo + 18pt gray name +
// wrapped detail flow), 8pt bold section labels over a hairline rule, entry
// lines as mixed-size inline runs, tight bullets, and the CEFR table. Arial ≈
// Helvetica so the type matches too.
function classic(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const BLACK = '#000000'
  const GRAY = '#4F4F4F' // name, entry titles, separators
  const SOFT2 = '#5A5959' // body, bullets, sub-labels
  const LINKC = '#004494'
  const BANDC = '#F5F5F5'
  const LH = 13
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const p = painter(doc, 'helvetica', 46)
  const id = profile.identity
  const L = 39
  const R = PAGE_W - 39
  const name = `${id.firstName} ${id.lastName}`.trim()

  // ---- Header band (148pt), photo centred at (89,83) with a thin black ring ----
  doc.setFillColor(BANDC)
  doc.rect(0, 0, PAGE_W, 148, 'F')
  if (id.photo) circleImage(doc, id.photo, 89, 83, 50, BANDC)
  // erase any mask overspill below the band, then draw the ring
  doc.setFillColor('#ffffff')
  doc.rect(0, 148, PAGE_W, PAGE_H - 148, 'F')
  doc.setDrawColor(BLACK)
  doc.setLineWidth(1)
  doc.circle(89, 83, 51, 'S')
  p.setFont(true, 18, GRAY)
  doc.text(name || ' ', 157, 56.4)
  inlineGroups(doc, p, detailGroups(profile, LINKC), 157, 74.4, R - 157, LH, 10, GRAY, BLACK)

  const col: Cursor = { x: L, w: R - L, y: 148 }

  const para = (t: string, size: number, color: string, x = L, w = R - L) => {
    p.setFont(false, size, color)
    const lines = doc.splitTextToSize(t, w) as string[]
    lines.forEach((ln, i) => {
      if (i > 0) col.y += LH
      doc.text(ln, x, col.y)
    })
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, SOFT2)
    const lines = doc.splitTextToSize(b, R - 64) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += LH
      if (j === 0) doc.text('•  ' + ln, 54, col.y)
      else doc.text(ln, 64, col.y)
    })
  }
  const section = (label: string) => {
    col.y += 24
    p.ensure(col, 22)
    p.setFont(true, 8, BLACK)
    doc.text(label, L, col.y)
    const lw = doc.getTextWidth(label)
    doc.setDrawColor(BLACK)
    doc.setLineWidth(0.5)
    doc.line(L + lw + 4, col.y - 1, R, col.y - 1)
    col.y += 18
  }

  if (variant.summary) {
    section('About me')
    para(variant.summary, 10, SOFT2)
  }

  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training')
    edus.forEach((e, i) => {
      if (i > 0) col.y += LH + 5
      col.y = inlineGroups(
        doc,
        p,
        [[{ t: e.degree, bold: true, color: GRAY }], [{ t: e.school, color: GRAY }], ...(eduRange(e) ? [[{ t: eduRange(e), color: GRAY }]] : []), ...(e.description ? [[{ t: e.description, color: GRAY }]] : [])],
        L,
        col.y,
        R - L,
        LH,
        12,
        GRAY,
        GRAY,
      )
    })
  }

  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience')
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += LH + 6
      col.y = inlineGroups(
        doc,
        p,
        [[{ t: w.title, bold: true, color: GRAY }], [{ t: w.company, color: GRAY }], ...(workRange(w) ? [[{ t: workRange(w), size: 8, color: SOFT2 }]] : []), ...(w.location ? [[{ t: w.location, size: 8, color: SOFT2 }]] : [])],
        L,
        col.y,
        R - L,
        LH,
        12,
        GRAY,
        GRAY,
      )
      for (const b of w.highlights) {
        col.y += LH
        bullet(b)
      }
    })
  }

  if (variant.skills.length) {
    section('Skills')
    col.y = inlineGroups(doc, p, variant.skills.map((s) => [{ t: s, color: GRAY }]), L, col.y, R - L, LH, 12, GRAY, GRAY)
  }

  const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
  const graded = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
  if (profile.languages.length) {
    section('Language Skills')
    if (mother.length) {
      p.setFont(false, 10, GRAY)
      doc.text('Mother tongue(s): ', L, col.y)
      const w0 = doc.getTextWidth('Mother tongue(s): ')
      p.setFont(true, 10, GRAY)
      doc.text(mother.map((l) => l.name).join(', '), L + w0, col.y)
    }
    if (graded.length) {
      col.y += 22
      classicLangTable(doc, p, col, graded.map((l) => ({ name: l.name, l: [l.cefr!.listening, l.cefr!.reading, l.cefr!.spokenProduction, l.cefr!.spokenInteraction, l.cefr!.writing] })), L, R)
    }
  }

  // ---- Footer: page numbers ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    p.setFont(false, 10, SOFT2)
    doc.text(`Page ${pg}/${pages}`, R, PAGE_H - 31, { align: 'right' })
  }

  return doc.output('datauristring').split(',')[1]
}

// Original section markers drawn directly in PDF points.
function sectionIcons(doc: jsPDF) {
  const marker = (paint: (cx: number, cy: number) => void) =>
    (x: number, y: number, color: string, background: string) => {
      doc.saveGraphicsState()
      doc.setFillColor(background)
      doc.circle(x + 6, y + 6, 6, 'F')
      doc.setFillColor(color)
      doc.setDrawColor(color)
      doc.setLineWidth(0.8)
      paint(x + 6, y + 6)
      doc.restoreGraphicsState()
    }
  return {
    star: marker((x, y) => {
      doc.triangle(x, y - 4, x - 1.4, y, x + 1.4, y, 'F')
      doc.triangle(x, y + 4, x - 1.4, y, x + 1.4, y, 'F')
      doc.triangle(x - 3.6, y, x, y - 1.4, x, y + 1.4, 'F')
      doc.triangle(x + 3.6, y, x, y - 1.4, x, y + 1.4, 'F')
    }),
    chat: marker((x, y) => {
      doc.roundedRect(x - 3.4, y - 2.8, 6.8, 4.7, 1, 1, 'F')
      doc.triangle(x - 2, y + 1, x - 2, y + 3.6, x + 0.6, y + 1, 'F')
    }),
    person: marker((x, y) => {
      doc.circle(x, y - 1.9, 1.6, 'F')
      doc.roundedRect(x - 3, y + 0.4, 6, 2.8, 1.2, 1.2, 'F')
    }),
    cap: marker((x, y) => {
      doc.triangle(x - 4, y - 1, x, y - 3, x + 4, y - 1, 'F')
      doc.triangle(x - 4, y - 1, x, y + 1, x + 4, y - 1, 'F')
      doc.line(x - 2.1, y + 1.5, x, y + 2.5)
      doc.line(x, y + 2.5, x + 2.1, y + 1.5)
    }),
    briefcase: marker((x, y) => {
      doc.rect(x - 1.5, y - 3, 3, 1.8, 'S')
      doc.roundedRect(x - 3.6, y - 1.6, 7.2, 4.6, 0.7, 0.7, 'F')
    }),
  }
}

// ------------------------------------------------------------------- MODERN --
// Pixel-matched to the official editor's "Modern" SVG: a LEFT sidebar (a #F5F5F5
// blob behind a round photo, Skills, Language Skills with CEFR sub-bullets) and
// a RIGHT column (name, gray detail flow with
// underlined links, then About me / Education / Work — each a #F5F5F5 disc +
// dark glyph + gray title, with the date right-aligned). All text #5A5959 except
// the black name. Official font is DM Sans (Helvetica stands in until embedded).
function modern(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const BLACK = '#000000'
  const GRAY = '#5A5959'
  const SEP = '#4F4F4F'
  const LINK = '#004494'
  const DISC = '#F5F5F5'
  const GLYPH = '#2B2B2B'
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const fam = addDmSans(doc) // the official editor's font
  const p = painter(doc, fam, 44)
  const icons = sectionIcons(doc)
  const id = profile.identity
  const name = `${id.firstName} ${id.lastName}`.trim()
  const LX = 32 // sidebar icon x
  const SBX = 47 // sidebar text x
  const RX = 197 // right column x
  const RIGHT = 549
  const rw = RIGHT - RX

  // ---- Photo: #F5F5F5 blob behind a round photo (r=35) at (92,94), no ring ----
  doc.setFillColor(DISC)
  doc.ellipse(95, 92, 50, 48, 'F')
  if (id.photo) circleImage(doc, id.photo, 92, 94, 35, DISC)

  // ---- LEFT sidebar ----
  let sy = 168 // Skills heading baseline
  const sbHeading = (label: string, icon: (x: number, y: number, c: string, bg: string) => void) => {
    icon(LX, sy - 10, GLYPH, DISC)
    p.setFont(true, 12, GRAY)
    doc.text(label, LX + 16, sy)
    sy += 18
  }
  const sbLine = (pieces: { t: string; bold?: boolean }[], x = SBX) => {
    let cx = x
    for (const s of pieces) {
      p.setFont(s.bold ?? false, 10, GRAY)
      doc.text(s.t, cx, sy)
      cx += doc.getTextWidth(s.t)
    }
    sy += 16
  }
  if (variant.skills.length) {
    sbHeading('Skills', icons.star)
    for (const s of variant.skills) sbLine([{ t: '• ' + s }])
    sy += 8
  }
  if (profile.languages.length) {
    sbHeading('Language Skills', icons.chat)
    const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
    const others = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
    for (const m of mother) sbLine([{ t: '• ' + m.name, bold: true }, { t: ': Mother tongue' }])
    for (const l of others) {
      sbLine([{ t: '• ' + l.name, bold: true }])
      const c = l.cefr!
      const pairs: [string, string][] = [
        ['Listening', c.listening], ['Reading', c.reading], ['Spoken production', c.spokenProduction], ['Spoken interaction', c.spokenInteraction], ['Writing', c.writing],
      ]
      for (const [k, v] of pairs) sbLine([{ t: `• ${k}: ${v}` }], 62)
    }
  }

  // ---- RIGHT column ----
  const col: Cursor = { x: RX, w: rw, y: 49 }
  p.setFont(true, 18, BLACK)
  const nameLines = doc.splitTextToSize(name || ' ', rw) as string[]
  nameLines.forEach((ln, i) => {
    doc.text(ln, RX, col.y)
    if (i < nameLines.length - 1) col.y += 22
  })
  col.y += 18 // to first detail baseline
  // Detail flow — regular labels, gray underlined links (matches the SVG).
  const detail: Piece[][] = []
  if (id.dateOfBirth) detail.push([{ t: `Date of birth: ${id.dateOfBirth}`, color: GRAY }])
  if (id.sex) detail.push([{ t: `Gender: ${id.sex}`, color: GRAY }])
  if (id.nationality) detail.push([{ t: `Nationality: ${id.nationality}`, color: GRAY }])
  if (id.phone) detail.push([{ t: `Mobile phone:  ${id.phone}`, color: GRAY }])
  if (id.email) detail.push([{ t: 'Email address: ', color: GRAY }, { t: id.email, color: GRAY, underline: true }])
  if (profile.links.website) detail.push([{ t: 'Website: ', color: GRAY }, { t: profile.links.website, color: GRAY, underline: true }])
  if (profile.links.linkedin) detail.push([{ t: 'LinkedIn: ', color: GRAY }, { t: profile.links.linkedin, color: GRAY, underline: true }])
  if (id.location) detail.push([{ t: `Home address: ${id.location}`, color: GRAY }])
  col.y = inlineGroups(doc, p, detail, RX, col.y, rw, 17, 10, SEP, GRAY)
  col.y += 12 // extra breathing room before the first section

  const section = (label: string, icon: (x: number, y: number, c: string, bg: string) => void) => {
    col.y += 20
    p.ensure(col, 30)
    icon(RX, col.y, GLYPH, DISC)
    p.setFont(true, 12, GRAY)
    doc.text(label, RX + 16, col.y + 10)
    col.y += 28
  }
  const titleWithDate = (title: string, date: string) => {
    p.ensure(col, 16)
    if (date) {
      p.setFont(false, 10, GRAY)
      doc.text(date, RIGHT, col.y, { align: 'right' })
    }
    p.setFont(true, 12, GRAY)
    const dw = date ? doc.getTextWidth(date) + 12 : 0
    for (const ln of doc.splitTextToSize(title, rw - dw) as string[]) {
      doc.text(ln, RX, col.y)
      col.y += 15.5
    }
  }
  const paraGray = (t: string) => {
    p.setFont(false, 10, GRAY)
    for (const ln of doc.splitTextToSize(t, rw) as string[]) {
      doc.text(ln, RX, col.y)
      col.y += 13
    }
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, GRAY)
    const lines = doc.splitTextToSize(b, rw - 18) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += 13
      doc.text((j === 0 ? '•  ' : '') + ln, j === 0 ? RX + 15 : RX + 25, col.y)
    })
    col.y += 13
  }

  if (variant.summary) {
    section('About me', icons.person)
    paraGray(variant.summary)
  }
  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training', icons.cap)
    edus.forEach((e, i) => {
      if (i > 0) col.y += 14
      titleWithDate(e.degree, eduRange(e))
      paraGray([e.school, e.description].filter(Boolean).join('  |  '))
    })
  }
  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience', icons.briefcase)
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += 20
      titleWithDate(w.title, workRange(w))
      paraGray([w.company, w.location].filter(Boolean).join('  |  '))
      col.y += 3
      for (const b of w.highlights) bullet(b)
    })
  }

  // ---- Footer: page number bottom-left, matching the SVG ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    p.setFont(false, 10, GRAY)
    doc.text(`Page ${pg}/${pages}`, LX, PAGE_H - 39)
  }

  return doc.output('datauristring').split(',')[1]
}

// Small outline contact icons for the Timeline sidebar (~11pt box).
function contactIcons(doc: jsPDF) {
  const set = (c: string) => {
    doc.setDrawColor(c)
    doc.setFillColor(c)
    doc.setLineWidth(0.9)
  }
  return {
    pin: (x: number, y: number, c: string) => {
      set(c)
      doc.circle(x + 5, y + 4, 3, 'S')
      doc.line(x + 2.4, y + 5.4, x + 5, y + 10)
      doc.line(x + 7.6, y + 5.4, x + 5, y + 10)
      doc.circle(x + 5, y + 4, 0.9, 'F')
    },
    mail: (x: number, y: number, c: string) => {
      set(c)
      doc.rect(x + 0.5, y + 1.6, 9.5, 7, 'S')
      doc.line(x + 0.5, y + 1.6, x + 5.25, y + 5.4)
      doc.line(x + 10, y + 1.6, x + 5.25, y + 5.4)
    },
    phone: (x: number, y: number, c: string) => {
      set(c)
      doc.roundedRect(x + 2.6, y, 5, 10.5, 1.1, 1.1, 'S')
      doc.line(x + 3.9, y + 8.7, x + 6.7, y + 8.7)
    },
    globe: (x: number, y: number, c: string) => {
      set(c)
      doc.circle(x + 5, y + 5, 4.4, 'S')
      doc.ellipse(x + 5, y + 5, 1.9, 4.4, 'S')
      doc.line(x + 0.6, y + 5, x + 9.4, y + 5)
    },
    linkedin: (x: number, y: number, c: string) => {
      set(c)
      doc.roundedRect(x + 0.5, y + 0.5, 10, 10, 1.6, 1.6, 'S')
      doc.setFillColor(c)
      doc.circle(x + 3, y + 3, 0.9, 'F')
      doc.rect(x + 2.3, y + 4.6, 1.4, 4.2, 'F')
      doc.rect(x + 5, y + 4.6, 1.4, 4.2, 'F')
      doc.line(x + 5.7, y + 6, x + 8.2, y + 6)
      doc.rect(x + 7.4, y + 6, 1.4, 2.8, 'F')
    },
  }
}

// ----------------------------------------------------------------- TIMELINE --
// Pixel-matched to the official editor's "Timeline" SVG: a page-1 LEFT sidebar
// (#F5F5F5 band, round photo with a light-gray ring, centred name, bold-label
// personal details, a Contact block with blue icons) and a RIGHT column that
// runs a blue vertical spine with a filled dot at every entry. Section titles
// are 14pt gray uppercase; education leads with a blue bold date then the
// degree; work leads with the bold company (dot here) then title, blue date,
// bullets. Languages list each language's CEFR skills in two columns.
function timeline(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const BAND = '#F5F5F5'
  const RING = '#C6C6C6'
  const SIDE = '#4F4F4F' // name + sidebar labels
  const BLUE = '#214493' // spine, dots, dates, icons
  const LINKC = '#004494' // hyperlinks
  const HEAD = '#565656' // section titles + body
  const TITLE = '#616161' // entry titles / company
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const p = painter(doc, 'helvetica', 40)
  const ci = contactIcons(doc)
  const id = profile.identity
  const name = `${id.firstName} ${id.lastName}`.trim()

  const bandW = 188
  const RX = 216 // page-1 right-column content x
  const LINEX = 202 // page-1 spine x
  const RIGHT = PAGE_W - 39
  const STRIP = 34 // page-2+ decorative left strip
  const REST_X = 54 // page-2+ content x (reflowed left for full width)
  const REST_LINE = 40 // page-2+ spine x
  // Live geometry: page 1 sits right of the sidebar; page 2+ reflows left where
  // the sidebar shrinks to a thin strip. `E()` shifts these on a page break.
  let gx = RX
  let gLine = LINEX
  let curPage = 1

  // ---- Page-1 sidebar band + round photo (light-gray ring) ----
  doc.setFillColor(BAND)
  doc.rect(0, 0, bandW, PAGE_H, 'F')
  const pcx = 94
  const pcy = 78
  const r = 48
  if (id.photo) circleImage(doc, id.photo, pcx, pcy, r, BAND)
  doc.setDrawColor(RING)
  doc.setLineWidth(2)
  doc.circle(pcx, pcy, r + 1, 'S')

  let sy = 148.8
  p.setFont(true, 16, SIDE)
  for (const ln of doc.splitTextToSize(name || ' ', bandW - 20) as string[]) {
    doc.text(ln, bandW / 2, sy, { align: 'center' })
    sy += 20.8
  }
  sy += 24
  const sideDetail = (label: string, val: string) => {
    if (!val) return
    p.setFont(true, 10, SIDE)
    doc.text(label, 14, sy)
    const w0 = doc.getTextWidth(label)
    p.setFont(false, 10, SIDE)
    doc.text(val, 14 + w0, sy)
    sy += 22
  }
  sideDetail('Date of birth: ', id.dateOfBirth || '')
  sideDetail('Nationality: ', id.nationality || '')
  sideDetail('Gender: ', id.sex || '')

  sy += 18
  p.setFont(true, 16, SIDE)
  doc.text('Contact', 14, sy)
  sy += 22
  const contactRow = (icon: (x: number, y: number, c: string) => void, text: string, link = false) => {
    if (!text) return
    icon(14, sy - 8, BLUE)
    p.setFont(false, 10, link ? LINKC : SIDE)
    for (const ln of doc.splitTextToSize(text, bandW - 34) as string[]) {
      doc.text(ln, 34, sy)
      if (link) {
        doc.setDrawColor(LINKC)
        doc.setLineWidth(0.4)
        doc.line(34, sy + 1.3, 34 + doc.getTextWidth(ln), sy + 1.3)
      }
      sy += 14
    }
    sy += 6
  }
  contactRow(ci.pin, id.location || '')
  contactRow(ci.mail, id.email || '', true)
  contactRow(ci.phone, id.phone || '')
  if (profile.links.website) contactRow(ci.globe, profile.links.website, true)
  if (profile.links.linkedin) contactRow(ci.linkedin, profile.links.linkedin, true)

  // ---- RIGHT timeline column ----
  const col: Cursor = { x: RX, w: RIGHT - RX, y: 85.2 }
  let prevDotY = -1
  // Page-break wrapper: when the break lands on a fresh page, reflow the column
  // left (thin strip) and drop the spine so no line crosses the page break.
  const E = (need: number) => {
    p.ensure(col, need)
    if (doc.getNumberOfPages() !== curPage) {
      curPage = doc.getNumberOfPages()
      gx = REST_X
      gLine = REST_LINE
      col.x = gx
      col.w = RIGHT - gx
      prevDotY = -1
    }
  }
  const dot = (yy: number) => {
    if (prevDotY >= 0 && yy > prevDotY) {
      doc.setDrawColor(BLUE)
      doc.setLineWidth(1)
      doc.line(gLine, prevDotY, gLine, yy)
    }
    doc.setFillColor(BLUE)
    doc.circle(gLine, yy, 3.5, 'F')
    prevDotY = yy
  }
  const section = (label: string) => {
    col.y += 22
    E(26)
    p.setFont(false, 14, HEAD)
    doc.text(label.toUpperCase(), gx, col.y)
    col.y += 23
  }
  const para = (t: string) => {
    p.setFont(false, 10, HEAD)
    for (const ln of doc.splitTextToSize(t, RIGHT - gx) as string[]) {
      E(13)
      doc.text(ln, gx, col.y)
      col.y += 13
    }
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, HEAD)
    const lines = doc.splitTextToSize(b, RIGHT - (gx + 25)) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += 13
      E(13)
      doc.text((j === 0 ? '•  ' : '') + ln, j === 0 ? gx + 15 : gx + 25, col.y)
    })
    col.y += 13
  }
  // A bold segment followed by a normal segment on one baseline.
  const boldThenNormal = (a: string, aColor: string, aSize: number, b: string, bColor: string, bSize: number) => {
    E(16)
    p.setFont(true, aSize, aColor)
    doc.text(a, gx, col.y)
    if (b) {
      const w0 = doc.getTextWidth(a)
      p.setFont(false, bSize, bColor)
      doc.text(b, gx + w0, col.y)
    }
  }

  if (variant.summary) {
    section('About me')
    para(variant.summary)
  }
  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training')
    edus.forEach((e, i) => {
      if (i > 0) col.y += 14
      E(60) // keep the date, dot and title on one page (no orphan dot)
      const dl = eduRange(e)
      if (dl) {
        boldThenNormal(dl + ' ', BLUE, 11, '', BLUE, 11)
        col.y += 17
      }
      dot(col.y - 3.5)
      boldThenNormal(e.degree + ' ', TITLE, 11, e.school, TITLE, 11)
      col.y += 15
      if (e.description) para(e.description)
    })
  }
  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience')
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += 14
      E(60) // keep the dot, company and title on one page (no orphan dot)
      dot(col.y - 3.5)
      boldThenNormal(w.company + ' ', TITLE, 11, w.location || '', '#4F4F4F', 9)
      col.y += 17
      p.setFont(true, 11, TITLE)
      E(15)
      doc.text(w.title, gx, col.y)
      col.y += 14
      const dl = workRange(w)
      if (dl) {
        p.setFont(false, 9, BLUE)
        E(13)
        doc.text(dl, gx, col.y)
        col.y += 14
      }
      for (const b of w.highlights) bullet(b)
    })
  }

  if (variant.skills.length) {
    section('Skills')
    col.y = inlineGroups(
      doc,
      p,
      variant.skills.map((s) => [{ t: s, color: HEAD }]),
      gx,
      col.y,
      RIGHT - gx,
      13,
      9,
      '#4F4F4F',
      HEAD,
    )
  }

  const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
  const graded = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
  if (profile.languages.length) {
    section('Language Skills')
    if (mother.length) {
      boldThenNormal('Mother tongue(s): ', HEAD, 10, mother.map((l) => l.name).join(', '), HEAD, 10)
      col.y += 16
    }
    if (graded.length) {
      p.setFont(true, 10, HEAD)
      doc.text('Other language(s):', gx, col.y)
      col.y += 16
      const pair = (label: string, lvl: string, x: number, yy: number) => {
        p.setFont(true, 10, HEAD)
        doc.text(label + ' ', x, yy)
        const w0 = doc.getTextWidth(label + ' ')
        p.setFont(false, 10, HEAD)
        doc.text(lvl, x + w0, yy)
      }
      for (const l of graded) {
        E(66)
        p.setFont(true, 10, HEAD)
        doc.text(l.name, gx, col.y)
        col.y += 16
        const c = l.cefr!
        const left: [string, string][] = [
          ['Listening', c.listening],
          ['Reading', c.reading],
          ['Writing', c.writing],
        ]
        const rightC: [string, string][] = [
          ['Spoken production', c.spokenProduction],
          ['Spoken interaction', c.spokenInteraction],
        ]
        const rowY = col.y
        for (let k = 0; k < 3; k++) {
          const yy = rowY + k * 16
          pair(left[k][0], left[k][1], gx + 10, yy)
          if (rightC[k]) pair(rightC[k][0], rightC[k][1], gx + 100, yy)
        }
        col.y = rowY + 3 * 16 + 4
        doc.setDrawColor('#9D9D9D')
        doc.setLineWidth(0.5)
        doc.line(gx, col.y, RIGHT, col.y)
        col.y += 14
      }
    }
  }

  // ---- Footer: page number bottom-right ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    if (pg > 1) {
      // page 2+ keeps only a thin strip where the page-1 sidebar was
      doc.setFillColor(BAND)
      doc.rect(0, 0, STRIP, PAGE_H, 'F')
    }
    p.setFont(false, 10, HEAD)
    doc.text(`Page ${pg}/${pages}`, RIGHT, PAGE_H - 30, { align: 'right' })
  }

  return doc.output('datauristring').split(',')[1]
}

// ----------------------------------------------------------------- PROGRESS --
// Pixel-matched to the official editor's "Progress" SVG. Single column: a 194pt
// #F5F5F5 header band (photo top-left with a thin black ring, 16pt gray name,
// bold-label detail flow), then sections
// each marked by a small filled dot in the left margin + an UPPERCASE bold title
// over a full-width rule. Entries carry an uppercase date/location line, an
// uppercase bold title + org over a short underline, gray body/bullets. Languages
// use the CEFR grid with alternating shaded rows and full horizontal borders.

/** Progress header detail groups — bold black labels, blue underlined links. */
function progressDetail(profile: Profile, link: string): Piece[][] {
  const id = profile.identity
  const g: Piece[][] = []
  const lbl = (t: string): Piece => ({ t, bold: true })
  if (id.dateOfBirth) g.push([lbl('Date of birth: '), { t: id.dateOfBirth }])
  if (id.nationality) g.push([lbl('Nationality: '), { t: id.nationality }])
  if (id.sex) g.push([lbl('Gender: '), { t: id.sex }])
  if (id.phone) g.push([lbl('Phone: '), { t: id.phone }])
  if (id.email) g.push([lbl('Email address: '), { t: id.email, color: link, underline: true }])
  if (profile.links.website) g.push([lbl('Website: '), { t: profile.links.website, color: link, underline: true }])
  if (profile.links.linkedin) g.push([lbl('LinkedIn: '), { t: profile.links.linkedin, color: link, underline: true }])
  if (id.location) g.push([lbl('Address: '), { t: id.location }])
  return g
}

/** The Progress CEFR table: name + five 86pt columns, UNDERSTANDING/SPEAKING over
 *  their two skills and WRITING over its own, uppercase bold headers, alternating
 *  #F6F6F6 data rows, and a full horizontal rule at every row boundary. */
function progressLangTable(doc: jsPDF, p: ReturnType<typeof painter>, c: Cursor, langs: { name: string; l: string[] }[], L: number, R: number) {
  const BLACK = '#000000'
  const SHADE = '#F6F6F6' // #d3d3d3 @ 0.2 over white
  const BORDER = '#A7A7A7' // #4F4F4F @ 0.5 over white
  const cellW = (R - L) / 6
  const xs = [0, 1, 2, 3, 4, 5, 6].map((k) => L + k * cellW)
  const GH = 30 // group-header row
  const SH = 30 // sub-header row
  const RH = 30 // data rows
  p.ensure(c, GH + SH + langs.length * RH + 6)
  const top = c.y
  const ctr = (t: string, x0: number, x1: number, yy: number, size: number, bold: boolean) => {
    p.setFont(bold, size, BLACK)
    doc.text(t, (x0 + x1) / 2, yy, { align: 'center' })
  }
  const rule = (yy: number) => {
    doc.setDrawColor(BORDER)
    doc.setLineWidth(0.5)
    doc.line(L, yy, R, yy)
  }
  rule(top)
  ctr('UNDERSTANDING', xs[1], xs[3], top + 17.25, 10, true)
  ctr('SPEAKING', xs[3], xs[5], top + 17.25, 10, true)
  ctr('WRITING', xs[5], xs[6], top + 17.25, 10, true)
  rule(top + GH)
  ;(
    [
      ['Listening', xs[1], xs[2]],
      ['Reading', xs[2], xs[3]],
      ['Spoken production', xs[3], xs[4]],
      ['Spoken interaction', xs[4], xs[5]],
    ] as [string, number, number][]
  ).forEach(([s, a, b]) => ctr(s, a, b, top + GH + 18.3, 9, false))
  rule(top + GH + SH)
  let ry = top + GH + SH
  langs.forEach((lang, idx) => {
    if (idx % 2 === 0) {
      doc.setFillColor(SHADE)
      doc.rect(L, ry, R - L, RH, 'F')
    }
    ctr(lang.name.toUpperCase(), xs[0], xs[1], ry + 17.25, 10, true)
    for (let i = 0; i < 5; i++) ctr(lang.l[i] ?? '', xs[i + 1], xs[i + 2] ?? R, ry + 17.25, 10, false)
    rule(ry)
    ry += RH
  })
  rule(ry)
  c.y = ry + 6
}

function progress(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const BLACK = '#000000'
  const GRAY = '#4F4F4F' // name, entry titles, separators
  const SOFT = '#5A5959' // body, bullets
  const LINKC = '#004494'
  const BANDC = '#F5F5F5'
  const RULE1 = '#A7A7A7' // section rule (#4F4F4F @ 0.5 over white)
  const DOTC = '#B9B9B9' // progress dot (#4F4F4F @ 0.4 over white)
  const LH = 13
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const p = painter(doc, 'helvetica', 46)
  const id = profile.identity
  const L = 39
  const R = PAGE_W - 39
  const name = `${id.firstName} ${id.lastName}`.trim()

  // ---- Header band (194pt): photo centred at (74,98) with a thin black ring ----
  doc.setFillColor(BANDC)
  doc.rect(0, 0, PAGE_W, 194, 'F')
  if (id.photo) circleImage(doc, id.photo, 74, 98, 35, BANDC)
  doc.setFillColor('#ffffff')
  doc.rect(0, 194, PAGE_W, PAGE_H - 194, 'F')
  doc.setDrawColor(BLACK)
  doc.setLineWidth(1)
  doc.circle(74, 98, 36, 'S')
  p.setFont(true, 16, GRAY)
  doc.text(name || ' ', 127, 79)
  doc.setDrawColor(GRAY)
  doc.setLineWidth(0.8)
  doc.line(127, 92, R, 92)
  inlineGroups(doc, p, progressDetail(profile, LINKC), 127, 111, R - 127, 20, 10, GRAY, BLACK)

  const col: Cursor = { x: L, w: R - L, y: 194 }

  const para = (t: string, size: number, color: string) => {
    p.setFont(false, size, color)
    doc.splitTextToSize(t, R - L).forEach((ln: string, i: number) => {
      if (i > 0) col.y += LH
      p.ensure(col, LH)
      doc.text(ln, L, col.y)
    })
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, SOFT)
    const lines = doc.splitTextToSize(b, R - 64) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += LH
      p.ensure(col, LH)
      if (j === 0) doc.text('•  ' + ln, 54, col.y)
      else doc.text(ln, 64, col.y)
    })
  }
  const section = (label: string) => {
    col.y += 26
    p.ensure(col, 34)
    doc.setFillColor(DOTC)
    doc.circle(29, col.y - 3, 2.5, 'F')
    p.setFont(true, 11, BLACK)
    doc.text(label.toUpperCase(), L, col.y)
    doc.setDrawColor(RULE1)
    doc.setLineWidth(1.4)
    doc.line(L, col.y + 4.3, R, col.y + 4.3)
    col.y += 27
  }
  // Uppercase date/location line + bold title with normal org, over a short rule.
  const entryHead = (dateLoc: string, title: string, org: string) => {
    p.ensure(col, 40)
    if (dateLoc) {
      p.setFont(false, 9, GRAY)
      doc.text(dateLoc.toUpperCase(), L, col.y)
      col.y += 17
    }
    p.setFont(true, 11, GRAY)
    const tw = doc.getTextWidth(title.toUpperCase())
    doc.text(title.toUpperCase(), L, col.y)
    let ow = 0
    if (org) {
      p.setFont(false, 11, GRAY)
      const ot = ' ' + org.toUpperCase()
      doc.text(ot, L + tw, col.y)
      ow = doc.getTextWidth(ot)
    }
    doc.setDrawColor(GRAY)
    doc.setLineWidth(0.4)
    doc.line(L, col.y + 6, Math.min(L + tw + ow, R), col.y + 6)
    col.y += 20
  }

  if (variant.summary) {
    section('About me')
    para(variant.summary, 10, SOFT)
  }

  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training')
    edus.forEach((e, i) => {
      if (i > 0) col.y += 16
      entryHead(eduRange(e), e.degree, e.school)
      if (e.description) para(e.description, 10, SOFT)
    })
  }

  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience')
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += 18
      entryHead([workRange(w), w.location].filter(Boolean).join('  -  '), w.title, w.company)
      for (const b of w.highlights) {
        col.y += LH
        bullet(b)
      }
    })
  }

  if (variant.skills.length) {
    section('Skills')
    col.y = inlineGroups(
      doc,
      p,
      variant.skills.map((s) => [{ t: s, color: SOFT }]),
      L,
      col.y,
      R - L,
      LH,
      9,
      GRAY,
      SOFT,
    )
  }

  const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
  const graded = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
  if (profile.languages.length) {
    section('Language Skills')
    if (mother.length) {
      p.setFont(false, 10, SOFT)
      doc.text('Mother tongue(s): ', L, col.y)
      const w0 = doc.getTextWidth('Mother tongue(s): ')
      p.setFont(true, 11, GRAY)
      doc.text(mother.map((l) => l.name.toUpperCase()).join(', '), L + w0, col.y)
    }
    if (graded.length) {
      col.y += mother.length ? 16 : 0
      progressLangTable(
        doc,
        p,
        col,
        graded.map((l) => ({ name: l.name, l: [l.cefr!.listening, l.cefr!.reading, l.cefr!.spokenProduction, l.cefr!.spokenInteraction, l.cefr!.writing] })),
        L,
        R,
      )
    }
  }

  // ---- Footer: page number bottom-right ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    p.setFont(false, 10, SOFT)
    doc.text(`Page ${pg}/${pages}`, R, PAGE_H - 33, { align: 'right' })
  }

  return doc.output('datauristring').split(',')[1]
}

// ------------------------------------------------------------------- ACCENT --
// Pixel-matched to the official editor's "Accent" SVG. Single column framed by
// light-blue corner brackets (#82ACD9). Blue name, blue UPPERCASE section titles
// over gray hairline rules, italic-bold org names with bracketed date ranges,
// blue entry titles, and a two-column language block (bold UPPERCASE skill
// labels). Photo top-left with a blue ring.

/** Accent header details as one contiguous run (bold labels, blue links). */
function accentDetail(profile: Profile, label: string, val: string, link: string): Piece[] {
  const id = profile.identity
  const pc: Piece[] = []
  const lbl = (t: string): Piece => ({ t, bold: true, color: label })
  const v = (t: string): Piece => ({ t: t + '  ', color: val })
  const lnk = (t: string): Piece[] => [{ t, color: link, underline: true }, { t: '  ' }]
  if (id.nationality) pc.push(lbl('Nationality: '), v(id.nationality))
  if (id.dateOfBirth) pc.push(lbl('Date of birth: '), v(id.dateOfBirth))
  if (id.sex) pc.push(lbl('Gender: '), v(id.sex))
  if (id.phone) pc.push(lbl('Phone: '), v(id.phone))
  if (id.email) pc.push(lbl('Email address: '), ...lnk(id.email))
  if (profile.links.linkedin) pc.push(lbl('LinkedIn: '), ...lnk(profile.links.linkedin))
  if (profile.links.website) pc.push(lbl('Website: '), ...lnk(profile.links.website))
  if (id.location) pc.push(lbl('Address: '), v(id.location))
  return pc
}

function accent(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const FRAME = '#82ACD9'
  const ACCENT = '#0C56A5' // name, section + entry titles
  const ACCENT2 = '#214493' // language names
  const RULEG = '#CBCBCB' // section hairline
  const LABEL = '#404040'
  const VAL = '#565656'
  const ORG = '#000000'
  const DATE = '#6B6B6B'
  const LINKC = '#004494'
  const LH = 13
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const p = painter(doc, 'helvetica', 44)
  const id = profile.identity
  const L = 38
  const R = PAGE_W - 38
  const name = `${id.firstName} ${id.lastName}`.trim()

  // ---- Header: photo top-left (blue ring), blue name, contact run ----
  const pcx = 86
  const pcy = 120
  const r = 48
  if (id.photo) circleImage(doc, id.photo, pcx, pcy, r, '#ffffff')
  doc.setDrawColor(ACCENT2)
  doc.setLineWidth(2)
  doc.circle(pcx, pcy, r + 1, 'S')
  p.setFont(true, 16, ACCENT)
  doc.text(name || ' ', 152, 88)

  const col: Cursor = { x: L, w: R - L, y: 110 }
  const cy = inlineGroups(doc, p, [accentDetail(profile, LABEL, VAL, LINKC)], 152, 110, R - 152, 20, 10, VAL, VAL)
  col.y = Math.max(cy, 194)

  const section = (labelT: string) => {
    col.y += 26
    p.ensure(col, 30)
    p.setFont(true, 11, ACCENT)
    doc.text(labelT.toUpperCase(), L, col.y)
    doc.setDrawColor(RULEG)
    doc.setLineWidth(0.5)
    doc.line(L, col.y + 6.5, R, col.y + 6.5)
    col.y += 23
  }
  const para = (t: string) => {
    p.setFont(false, 10, VAL)
    for (const ln of doc.splitTextToSize(t, R - L) as string[]) {
      p.ensure(col, LH)
      doc.text(ln, L, col.y)
      col.y += LH
    }
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, VAL)
    const lines = doc.splitTextToSize(b, R - 63) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += LH
      p.ensure(col, LH)
      doc.text((j === 0 ? '•  ' : '') + ln, j === 0 ? 53 : 63, col.y)
    })
    col.y += LH
  }
  // italic-bold org name followed by a normal run on one baseline
  const orgLine = (nameT: string, tail: string) => {
    p.ensure(col, 15)
    doc.setFont('helvetica', 'bolditalic')
    doc.setFontSize(11)
    doc.setTextColor(ORG)
    doc.text(nameT, L, col.y)
    if (tail) {
      const w0 = doc.getTextWidth(nameT + ' ')
      p.setFont(false, 11, ORG)
      doc.text(tail, L + w0, col.y)
    }
    col.y += 17
  }

  if (variant.summary) {
    section('About me')
    para(variant.summary)
  }

  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training')
    edus.forEach((e, i) => {
      if (i > 0) col.y += 10
      p.setFont(true, 11, ACCENT)
      p.ensure(col, 15)
      doc.text(e.degree, L, col.y)
      col.y += 17
      orgLine(e.school, eduRange(e) ? `[ ${eduRange(e)} ]` : '')
      if (e.description) para(e.description)
    })
  }

  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience')
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += 12
      orgLine(w.company, w.location ? `- ${w.location}` : '')
      p.setFont(true, 11, ACCENT)
      p.ensure(col, 15)
      doc.text(w.title, L, col.y)
      col.y += 17
      if (workRange(w)) {
        p.setFont(false, 10, DATE)
        doc.text(`[ ${workRange(w)} ]`, L, col.y)
        col.y += 15
      }
      for (const b of w.highlights) {
        col.y += 1
        bullet(b)
      }
    })
  }

  if (variant.skills.length) {
    section('Skills')
    col.y = inlineGroups(
      doc,
      p,
      variant.skills.map((s) => [{ t: s, color: VAL }]),
      L,
      col.y,
      R - L,
      LH,
      9,
      VAL,
      VAL,
    )
  }

  const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
  const graded = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
  if (profile.languages.length) {
    section('Language Skills')
    if (mother.length) {
      p.setFont(true, 11, ACCENT)
      doc.text('Mother tongue(s): ', L, col.y)
      const w0 = doc.getTextWidth('Mother tongue(s): ')
      p.setFont(false, 11, ORG)
      doc.text(mother.map((l) => l.name).join(', '), L + w0, col.y)
      col.y += 22
    }
    if (graded.length) {
      const drawPairs = (x: number, yy: number, pairs: [string, string][]) => {
        let cx = x
        for (const [lab, lv] of pairs) {
          p.setFont(true, 10, LABEL)
          doc.text(lab + ': ', cx, yy)
          cx += doc.getTextWidth(lab + ': ')
          p.setFont(false, 10, VAL)
          doc.text(lv + '  ', cx, yy)
          cx += doc.getTextWidth(lv + '  ')
        }
      }
      const block = (l: (typeof graded)[number], x: number, y0: number) => {
        const c = l.cefr!
        p.setFont(true, 10, ACCENT2)
        doc.text(l.name, x, y0)
        drawPairs(x, y0 + 16, [
          ['LISTENING', c.listening],
          ['READING', c.reading],
          ['WRITING', c.writing],
        ])
        drawPairs(x, y0 + 32, [['SPOKEN PRODUCTION', c.spokenProduction]])
        drawPairs(x, y0 + 48, [['SPOKEN INTERACTION', c.spokenInteraction]])
      }
      const colW = 259
      for (let i = 0; i < graded.length; i += 2) {
        p.ensure(col, 64)
        const y0 = col.y
        block(graded[i], L, y0)
        if (graded[i + 1]) block(graded[i + 1], L + colW, y0)
        col.y = y0 + 64
      }
    }
  }

  // ---- Frame (every page) + page number ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    doc.setFillColor(FRAME)
    doc.rect(0, 0, PAGE_W, 25, 'F')
    doc.rect(0, PAGE_H - 25, PAGE_W, 25, 'F')
    doc.rect(0, 0, 25, 68, 'F')
    doc.rect(PAGE_W - 25, 0, 25, 68, 'F')
    doc.rect(0, PAGE_H - 68, 25, 68, 'F')
    doc.rect(PAGE_W - 25, PAGE_H - 68, 25, 68, 'F')
    p.setFont(false, 10, VAL)
    doc.text(`Page ${pg}/${pages}`, R - 12, PAGE_H - 42, { align: 'right' })
  }

  return doc.output('datauristring').split(',')[1]
}

// ------------------------------------------------------------------ ELEGANT --
// Pixel-matched to the official editor's "Elegant" SVG. A left rail holds the
// right-aligned blue UPPERCASE section titles and bracketed date ranges; a
// full-width hairline rule sits beside each title, and the body content lives
// to the right (x=160). Blue entry titles + language names, italic-bold org
// names, photo top-left with a gray ring, and stacked per-language CEFR blocks
// (two skill lines each).
function elegant(profile: Profile, variant: TailoredResume, tpl: ResumeTemplate): string {
  void tpl
  const ACCENT = '#0C56A5' // section + entry titles, language names
  const NAME = '#404040' // name, italic org, bold labels
  const VAL = '#565656' // body, values
  const DATE = '#6B6B6B'
  const RULE = '#727272' // hairline (#4F4F4F @ 0.8 over white)
  const LINKC = '#004494'
  const RING = '#4F4F4F'
  const LH = 13
  const doc = new jsPDF({ unit: 'pt', format: 'a4' })
  const p = painter(doc, 'helvetica', 44)
  const id = profile.identity
  const L = 160 // content x
  const RAIL = 148 // right-align x for titles + dates
  const R = PAGE_W - 23
  const name = `${id.firstName} ${id.lastName}`.trim()

  // ---- Header: photo top-left (gray ring), dark name, contact run ----
  const pcx = 86
  const pcy = 120
  const r = 48
  if (id.photo) circleImage(doc, id.photo, pcx, pcy, r, '#ffffff')
  doc.setDrawColor(RING)
  doc.setLineWidth(2)
  doc.circle(pcx, pcy, r + 1, 'S')
  p.setFont(true, 16, NAME)
  doc.text(name || ' ', L, 88)

  const col: Cursor = { x: L, w: R - L, y: 108 }
  const cy = inlineGroups(doc, p, [accentDetail(profile, NAME, VAL, LINKC)], L, 108, R - L, 18, 10, VAL, VAL)
  col.y = Math.max(cy, 190)

  const section = (labelT: string) => {
    col.y += 26
    p.ensure(col, 34)
    doc.setDrawColor(RULE)
    doc.setLineWidth(0.5)
    doc.line(L, col.y - 3.8, R, col.y - 3.8)
    p.setFont(true, 11, ACCENT)
    const lines = doc.splitTextToSize(labelT.toUpperCase(), RAIL - 30) as string[]
    lines.forEach((ln, i) => doc.text(ln, RAIL, col.y + i * 13, { align: 'right' }))
    col.y += (lines.length - 1) * 13 + 20
  }
  const para = (t: string) => {
    p.setFont(false, 10, VAL)
    for (const ln of doc.splitTextToSize(t, R - L) as string[]) {
      p.ensure(col, LH)
      doc.text(ln, L, col.y)
      col.y += LH
    }
  }
  const bullet = (b: string) => {
    p.setFont(false, 10, VAL)
    const lines = doc.splitTextToSize(b, R - 185) as string[]
    lines.forEach((ln, j) => {
      if (j > 0) col.y += LH
      p.ensure(col, LH)
      doc.text((j === 0 ? '•  ' : '') + ln, j === 0 ? 175 : 185, col.y)
    })
    col.y += LH
  }
  // date right-aligned in the rail + blue title at L, on one baseline
  const dateTitle = (dateStr: string, title: string) => {
    p.ensure(col, 16)
    if (dateStr) {
      p.setFont(false, 10, DATE)
      doc.text(`[ ${dateStr} ]`, RAIL, col.y, { align: 'right' })
    }
    p.setFont(true, 11, ACCENT)
    for (const ln of doc.splitTextToSize(title, R - L) as string[]) {
      doc.text(ln, L, col.y)
      col.y += 17
    }
  }
  const orgLine = (nameT: string, tail: string) => {
    p.ensure(col, 15)
    doc.setFont('helvetica', 'bolditalic')
    doc.setFontSize(11)
    doc.setTextColor(NAME)
    doc.text(nameT, L, col.y)
    if (tail) {
      const w0 = doc.getTextWidth(nameT + ' ')
      p.setFont(false, 11, NAME)
      doc.text(tail, L + w0, col.y)
    }
    col.y += 17
  }

  if (variant.summary) {
    section('About me')
    para(variant.summary)
  }

  const edus = resolveEdu(profile, variant)
  if (edus.length) {
    section('Education & Training')
    edus.forEach((e, i) => {
      if (i > 0) col.y += 10
      dateTitle(eduRange(e), e.degree)
      orgLine(e.school, '')
      if (e.description) para(e.description)
    })
  }

  const works = resolveWork(profile, variant)
  if (works.length) {
    section('Work experience')
    works.forEach(({ w }, i) => {
      if (i > 0) col.y += 12
      orgLine(w.company, w.location ? `- ${w.location}` : '')
      dateTitle(workRange(w), w.title)
      for (const b of w.highlights) {
        col.y += 1
        bullet(b)
      }
    })
  }

  if (variant.skills.length) {
    section('Skills')
    col.y = inlineGroups(
      doc,
      p,
      variant.skills.map((s) => [{ t: s, color: VAL }]),
      L,
      col.y,
      R - L,
      LH,
      9,
      '#C2C2C2',
      VAL,
    )
  }

  const mother = profile.languages.filter((l) => l.proficiency === 'native_bilingual')
  const graded = profile.languages.filter((l) => l.cefr && l.proficiency !== 'native_bilingual')
  if (profile.languages.length) {
    section('Language Skills')
    if (mother.length) {
      p.setFont(true, 11, NAME)
      doc.text('Mother tongue(s): ', L, col.y)
      const w0 = doc.getTextWidth('Mother tongue(s): ')
      p.setFont(false, 11, VAL)
      doc.text(mother.map((l) => l.name).join(', '), L + w0, col.y)
      col.y += 18
    }
    if (graded.length) {
      p.setFont(true, 11, NAME)
      doc.text('Other language(s):', L, col.y)
      col.y += 18
      const drawPairs = (yy: number, pairs: [string, string][]) => {
        let cx = L
        for (const [lab, lv] of pairs) {
          p.setFont(true, 10, NAME)
          doc.text(lab + ': ', cx, yy)
          cx += doc.getTextWidth(lab + ': ')
          p.setFont(false, 10, VAL)
          doc.text(lv + '  ', cx, yy)
          cx += doc.getTextWidth(lv + '  ')
        }
      }
      for (const l of graded) {
        p.ensure(col, 54)
        p.setFont(true, 11, ACCENT)
        doc.text(l.name, L, col.y)
        col.y += 18
        const c = l.cefr!
        drawPairs(col.y, [
          ['LISTENING', c.listening],
          ['READING', c.reading],
          ['WRITING', c.writing],
        ])
        col.y += 18
        drawPairs(col.y, [
          ['SPOKEN PRODUCTION', c.spokenProduction],
          ['SPOKEN INTERACTION', c.spokenInteraction],
        ])
        col.y += 18
      }
    }
  }

  // ---- Footer: page number bottom-right ----
  const pages = doc.getNumberOfPages()
  for (let pg = 1; pg <= pages; pg++) {
    doc.setPage(pg)
    p.setFont(false, 10, VAL)
    doc.text(`Page ${pg}/${pages}`, R, PAGE_H - 42, { align: 'right' })
  }

  return doc.output('datauristring').split(',')[1]
}
