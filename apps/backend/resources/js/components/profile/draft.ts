/**
 * The profile being edited: a draft of the saved document, saved as a whole with the version it was
 * loaded at. A save that finds a newer version (the extension or another tab saved meanwhile) stops with
 * a conflict, and the person picks: save theirs over it, or load the newest.
 *
 * The draft is the extension's `Profile` (normalized on load, as the extension does); fields this page
 * doesn't know are carried over from the saved document untouched.
 */
import { router, type Page } from '@inertiajs/core'
import { useEffect, useState } from 'react'
import { ActionError, useAction } from '@/lib/actions'
import type { SavedProfile as Profile } from '@/types/account'
import { normalizeProfile, type Profile as ProfileDoc } from '@/types/profile'

const savedOn = (page: Page) => (page.props as { profile?: Profile | null }).profile ?? null

/** The newest saved profile, read again from the server. */
const fetchProfileNow = () =>
  new Promise<Profile | null>((resolve, reject) =>
    router.reload({ only: ['profile'], onSuccess: (page) => resolve(savedOn(page)), onError: reject }),
  )

const isConflict = (e: unknown) => e instanceof ActionError && e.code === 'VERSION_CONFLICT'

type State = { base: Profile | null; baseDoc: ProfileDoc; doc: ProfileDoc; generation: number }

const fresh = (base: Profile | null, generation: number): State => {
  const baseDoc = normalizeProfile(base?.data)
  return { base, baseDoc, doc: baseDoc, generation }
}

/** A value with empty text, empty objects and undefined left out and keys sorted: two drafts that mean the same compare equal. */
function canonical(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(canonical)
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const key of Object.keys(value).sort()) {
      const v = canonical((value as Record<string, unknown>)[key])
      if (
        v === undefined ||
        v === '' ||
        (v && typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length === 0)
      )
        continue
      out[key] = v
    }
    return out
  }
  return value
}
const same = (a: unknown, b: unknown) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b))

/** What gets saved: half-filled rows dropped, everything else as edited. */
function tidy(doc: ProfileDoc): ProfileDoc {
  return {
    ...doc,
    highlights: doc.highlights.map((h) => h.trim()).filter(Boolean),
    skills: doc.skills.filter((s) => s.name.trim()),
    languages: doc.languages.filter((l) => l.name.trim()),
    certifications: doc.certifications.filter((c) => c.name.trim()),
    work: doc.work.filter((w) => w.title.trim() || w.company.trim()),
    education: doc.education.filter((e) => e.school.trim() || e.degree.trim()),
    europass: doc.europass && {
      ...doc.europass,
      communicationSkills: doc.europass.communicationSkills?.filter((s) => s.trim()),
      organisationalSkills: doc.europass.organisationalSkills?.filter((s) => s.trim()),
      additionalInformation: doc.europass.additionalInformation?.filter((a) => a.label.trim() || a.value.trim()),
    },
  }
}

/** A CV can finish importing while a dialog is open. Keep the latest draft outside the edited fields. */
export function applySection(current: ProfileDoc, initial: ProfileDoc, edited: ProfileDoc): ProfileDoc {
  const clean = tidy(edited)
  const keys = Object.keys(edited) as (keyof ProfileDoc)[]
  const changes = keys.filter((key) => edited[key] !== initial[key]).map((key) => [key, clean[key]])
  return { ...current, ...Object.fromEntries(changes) }
}

/** The saved document with the draft laid over it; undefined fields dropped, as JSON would. */
const toData = (savedData: Record<string, unknown> | undefined, doc: ProfileDoc) =>
  JSON.parse(JSON.stringify({ ...savedData, ...tidy(doc) })) as Record<string, unknown>

export function useProfileDraft(saved: Profile | null) {
  const [state, setState] = useState(() => fresh(saved, 0))
  const [conflict, setConflict] = useState(false)
  const save = useAction((input: { data: Record<string, unknown>; version?: number }) => ({
    method: 'put' as const,
    url: '/profile',
    data: input,
  }))
  const dirty = !same(state.doc, state.baseDoc)

  // A newer saved profile (read again when the page reloads) replaces an untouched draft.
  useEffect(() => {
    if (saved && saved.version !== state.base?.version && !dirty) setState((s) => fresh(saved, s.generation + 1))
  }, [saved, state.base?.version, dirty])

  const update = (fn: (doc: ProfileDoc) => ProfileDoc) => setState((s) => ({ ...s, doc: fn(s.doc) }))

  const saveOn = async (base: Profile | null, doc: ProfileDoc) => {
    const next = savedOn(await save.mutateAsync({ data: toData(base?.data, doc), version: base?.version }))
    setState((s) => fresh(next, s.generation + 1))
    return next
  }

  return {
    doc: state.doc,
    /** Changes on every reset, so forms holding their own state start again. */
    generation: state.generation,
    dirty,
    saving: save.isPending,
    error: save.error && !isConflict(save.error) ? save.error : null,
    conflict,
    update,
    discard: () => setState((s) => ({ ...fresh(s.base, s.generation + 1) })),
    /** Saves the draft (with `change` made to it first); on a conflict, opens the choice instead of throwing. */
    save: async (change?: (doc: ProfileDoc) => ProfileDoc): Promise<boolean> => {
      const doc = change ? change(state.doc) : state.doc
      if (change) setState((s) => ({ ...s, doc }))
      try {
        await saveOn(state.base, doc)
        return true
      } catch (e) {
        if (isConflict(e)) setConflict(true)
        return false
      }
    },
    /** After a conflict: lay this draft over the newest saved profile and save that. */
    saveOverNewest: async () => {
      const newest = await fetchProfileNow()
      await saveOn(newest, state.doc)
      setConflict(false)
    },
    /** After a conflict: drop this draft and show the newest saved profile. */
    loadNewest: async () => {
      const newest = await fetchProfileNow()
      setState((s) => fresh(newest, s.generation + 1))
      setConflict(false)
    },
    closeConflict: () => setConflict(false),
    /**
     * Takes a newer saved profile (one a CV was read into) under this draft: what the person changed here
     * stays theirs, field by field, and every other field comes from the newer profile. Without this, a
     * draft with changes ignores the newer profile and its save meets a conflict.
     */
    takeNewer: (newer: Profile) =>
      setState((s) => {
        if (newer.version === s.base?.version) return s
        const next = fresh(newer, s.generation + 1)
        const keys = Object.keys(s.doc) as (keyof ProfileDoc)[]
        const mine = Object.fromEntries(keys.filter((k) => !same(s.doc[k], s.baseDoc[k])).map((k) => [k, s.doc[k]]))
        return { ...next, doc: { ...next.doc, ...mine } }
      }),
  }
}

export type ProfileDraft = ReturnType<typeof useProfileDraft>
