// Each kind of account data, as the API stores it: how to load it, and how a
// change is written back. The mapping between the API's shapes
// (@lazyhundred/shared) and the extension's own (lib/types.ts) lives here and
// nowhere else.

import type { Answer, Application, CvContent, PendingQuestion as ApiPendingQuestion, Resume, ResumeDetail } from '@lazyhundred/shared'
import * as api from '../api'
import { needsContext } from '../questions'
import {
  type AccountData,
  type ApplicationRecord,
  type BankAnswer,
  type PendingQuestion,
  type Profile,
  type ResumeVariant,
  base64ToBytes,
  bytesToBase64,
  normalizeProfile,
} from '../types'
import { type CollectionOps, sameJson, syncCollection } from './sync'

/** How one key of AccountData is loaded from and saved to the API. */
export type RecordKind<T> = {
  load(): Promise<{ value: T; version?: number }>
  /** Writes the change; returns the value (and profile version) as the server now has it. */
  save(before: T, after: T, version: number | undefined): Promise<{ value: T; version?: number }>
}

const iso = (ms: number | undefined) => (ms ? new Date(ms).toISOString() : undefined)
const ms = (value: string | null | undefined) => (value ? Date.parse(value) : 0)

/** A RecordKind for a list, written record by record through syncCollection. */
function collection<T extends { id: string }>(load: () => Promise<T[]>, ops: CollectionOps<T>): RecordKind<T[]> {
  return {
    load: async () => ({ value: await load() }),
    save: async (before, after) => ({ value: await syncCollection(before, after, ops) }),
  }
}

// ---------------------------------------------------------------------------
// Profile: one document with a version; a save based on an old version is refused.

const profile: RecordKind<Profile> = {
  async load() {
    const saved = await api.getProfile()
    return { value: normalizeProfile(saved?.data), version: saved?.version }
  },
  async save(_before, after, version) {
    const saved = await api.saveProfile({ data: after as unknown as Record<string, unknown>, version })
    return { value: normalizeProfile(saved.data), version: saved.version }
  },
}

// ---------------------------------------------------------------------------
// Answer bank

function fromAnswer(a: Answer): BankAnswer {
  return {
    id: a.id,
    questionNorm: a.questionNorm,
    exactQuestion: a.question,
    questionRaw: a.phrasings,
    answer: a.answer,
    polished: a.polished ?? undefined,
    answerType: a.answerType,
    timesUsed: a.timesUsed,
    lastUsedAt: ms(a.lastUsedAt),
    sourceJobUrls: a.jobUrls,
    answeredForJobUrl: a.forJobUrl ?? undefined,
  }
}

const wording = (a: BankAnswer) => a.exactQuestion ?? a.questionRaw[0] ?? ''

/** A question like "why this company?" is answered per job; the rest once for all jobs. */
const forJobUrl = (a: BankAnswer) => (needsContext(wording(a)) ? a.answeredForJobUrl : undefined)

const putAnswer = async (a: BankAnswer) =>
  fromAnswer(
    await api.saveAnswer({
      question: wording(a),
      answer: a.answer,
      answerType: a.answerType,
      forJobUrl: forJobUrl(a),
    }),
  )

const answerBank = collection<BankAnswer>(async () => (await api.listAnswers()).map(fromAnswer), {
  create: putAnswer,
  async update(before, after) {
    let saved = before
    // A new wording or a different question: saved by question, which may land on another row.
    if (wording(after) !== wording(before) || forJobUrl(after) !== forJobUrl(before)) {
      saved = await putAnswer(after)
      if (saved.id !== before.id) await api.deleteAnswer(before.id)
    } else if (after.answer !== before.answer || after.answerType !== before.answerType) {
      // polished is our backend's (it polishes after a save, and drops it when the answer changes): never sent.
      saved = fromAnswer(await api.updateAnswer(before.id, { answer: after.answer, answerType: after.answerType }))
    }
    if (after.timesUsed > before.timesUsed) {
      const jobUrl = after.sourceJobUrls.find((u) => !before.sourceJobUrls.includes(u)) ?? after.sourceJobUrls.at(-1)
      saved = fromAnswer(await api.markAnswerUsed(saved.id, { jobUrl }))
    }
    return saved
  },
  remove: (a) => api.deleteAnswer(a.id).then(() => undefined),
  same: (a, b) => sameJson(a, b),
})

// ---------------------------------------------------------------------------
// Questions waiting for an answer: added or removed, never edited.

const fromPending = (q: ApiPendingQuestion): PendingQuestion => ({
  id: q.id,
  questionRaw: q.question,
  fieldCtx: q.fieldContext ?? '',
  ...(q.type && { type: q.type }),
  ...(q.options && { options: q.options }),
  jobUrl: q.jobUrl ?? '',
  capturedAt: ms(q.createdAt),
})

/** Cut to the API's limits: a form on someone else's site can carry anything, and one long label must not lose the question. */
const clip = (s: string, max: number) => s.trim().slice(0, max)
const clipOptions = (options: string[] | undefined) => {
  const kept = (options ?? []).map((o) => clip(o, 500)).filter(Boolean).slice(0, 200)
  return kept.length ? kept : undefined
}

const addPending = async (q: PendingQuestion) =>
  fromPending(
    await api.addPendingQuestion({
      question: clip(q.questionRaw, 2000),
      fieldContext: clip(q.fieldCtx, 500) || undefined,
      type: q.type,
      options: clipOptions(q.options),
      jobUrl: q.jobUrl && q.jobUrl.length <= 2000 ? q.jobUrl : undefined,
    }),
  )

const pendingQuestions = collection<PendingQuestion>(async () => (await api.listPendingQuestions()).map(fromPending), {
  create: addPending,
  async update(before, after) {
    await api.deletePendingQuestion(before.id)
    return addPending(after)
  },
  remove: (q) => api.deletePendingQuestion(q.id).then(() => undefined),
  same: (a, b) => sameJson(a, b),
})

// ---------------------------------------------------------------------------
// CVs. The PDF bytes are fetched once per browser session and kept with the
// record, because filling a form uploads them. A generated CV our backend
// wrote has no PDF yet: it comes as content only, and lib/account/cvs draws it.

/** One CV from the API, with its PDF (when it has one) and a generated CV's
 *  content (asked for unless `r` is the detail that carries it). */
export async function fromResume(r: Resume | ResumeDetail): Promise<ResumeVariant> {
  const [bytes, detail] = await Promise.all([
    r.hasFile ? api.downloadResume(r.id) : Promise.resolve(null),
    'content' in r ? r : r.source === 'generated' ? api.getResume(r.id) : Promise.resolve(null),
  ])
  const content = (detail?.content as CvContent | null) ?? undefined
  return toVariant(detail ?? r, bytes ? bytesToBase64(bytes.buffer as ArrayBuffer) : '', content)
}

function toVariant(r: Resume, dataBase64: string, content: CvContent | undefined): ResumeVariant {
  return {
    id: r.id,
    label: r.label,
    fileName: r.fileName ?? `${r.label}.pdf`,
    tags: r.tags,
    status: r.status ?? undefined,
    isDefault: r.isDefault,
    createdAt: ms(r.createdAt),
    source: r.source,
    templateId: r.templateId ?? undefined,
    rebuiltFrom: r.rebuiltFrom ?? undefined,
    dataBase64,
    content,
  }
}

async function uploadVariant(v: ResumeVariant): Promise<ResumeVariant> {
  const saved = await api.uploadResume(
    {
      label: v.label,
      source: v.source,
      tags: v.tags,
      content: v.content as unknown as Record<string, unknown> | undefined,
      templateId: v.templateId,
      isDefault: v.isDefault,
    },
    base64ToBytes(v.dataBase64),
    v.fileName,
  )
  // The server sets `status`: an uploaded CV starts waiting on its reading.
  return toVariant(saved, v.dataBase64, v.content)
}

const resumes = collection<ResumeVariant>(async () => Promise.all((await api.listResumes()).map(fromResume)), {
  create: uploadVariant,
  async update(before, after) {
    let saved: Resume | undefined
    // A new PDF or new content replaces the file; the CV keeps its id.
    if (after.dataBase64 !== before.dataBase64 || !sameJson(after.content, before.content) || after.templateId !== before.templateId) {
      saved = await api.replaceResume(
        before.id,
        { content: after.content as unknown as Record<string, unknown> | undefined, templateId: after.templateId },
        base64ToBytes(after.dataBase64),
        after.fileName,
      )
    }
    const fieldsChanged =
      after.label !== before.label || !sameJson(after.tags, before.tags) || after.isDefault !== before.isDefault
    if (!fieldsChanged && saved) return toVariant(saved, after.dataBase64, after.content)
    saved = await api.updateResume(before.id, {
      label: after.label,
      tags: after.tags,
      isDefault: after.isDefault,
    })
    return toVariant(saved, after.dataBase64, after.content)
  },
  remove: (v) => api.deleteResume(v.id).then(() => undefined),
  same: (a, b) => sameJson(a, b),
})

// ---------------------------------------------------------------------------
// Applications

const fromApplication = (a: Application): ApplicationRecord => ({
  id: a.id,
  jobUrl: a.url,
  company: a.company ?? '',
  title: a.title ?? '',
  ats: a.ats ?? '',
  appliedAt: ms(a.appliedAt ?? a.createdAt),
  resumeId: a.resumeId ?? undefined,
  // The tracker's other states (draft, hired, withdrawn) read as the nearest one the extension shows.
  status: a.status === 'interviewing' || a.status === 'rejected' || a.status === 'offer' ? a.status : 'applied',
  notes: a.notes ?? undefined,
})

const record = async (a: ApplicationRecord) =>
  fromApplication(
    await api.recordApplication({
      url: a.jobUrl,
      title: a.title || undefined,
      company: a.company || undefined,
      ats: a.ats || undefined,
      status: a.status,
      source: 'extension',
      resumeId: a.resumeId,
      notes: a.notes,
      appliedAt: iso(a.appliedAt),
    }),
  )

const applications = collection<ApplicationRecord>(async () => (await api.listApplications()).map(fromApplication), {
  create: record,
  async update(before, after) {
    // Re-applying (a new time) or a different page is recorded again; the rest is an edit.
    if (after.appliedAt !== before.appliedAt || after.jobUrl !== before.jobUrl) return record(after)
    return fromApplication(
      await api.updateApplication(before.id, { status: after.status, notes: after.notes ?? null, resumeId: after.resumeId ?? null }),
    )
  },
  remove: (a) => api.deleteApplication(a.id).then(() => undefined),
  same: (a, b) => sameJson(a, b),
})

/** Every key of AccountData and how it reaches the API. */
export const records: { [K in keyof AccountData]: RecordKind<AccountData[K]> } = {
  profile,
  answerBank,
  pendingQuestions,
  resumes,
  applications,
}
