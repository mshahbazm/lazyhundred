// The dashboard's words. English ships in the main bundle; another language is its own small chunk,
// loaded before the first render (main.tsx) or when the person switches (the user menu).
//
// Which language: the one saved on the account (`Me.locale`, so it follows the person to another
// computer), else the last one picked in this browser, else the browser's own.
//
// @example const t = useT(); t.nav.jobs; t.auth.codeBody(email)
import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { browserLocale, isLocale, type LocaleCode } from './locale'
import { reloadForNewBuild } from '../lib/new-build'
import { en, type Messages } from './locales/en'

export { LOCALES, LOCALE_LABELS, isLocale, type LocaleCode } from './locale'
export type { Messages } from './locales/en'

const loaders: Record<Exclude<LocaleCode, 'en'>, () => Promise<Messages>> = {
  nl: () => import('./locales/nl').then((m) => m.nl),
  de: () => import('./locales/de').then((m) => m.de),
  fr: () => import('./locales/fr').then((m) => m.fr),
  es: () => import('./locales/es').then((m) => m.es),
  it: () => import('./locales/it').then((m) => m.it),
  pt: () => import('./locales/pt').then((m) => m.pt),
  pl: () => import('./locales/pl').then((m) => m.pl),
}

/**
 * A language's words. If its chunk fails to load (most often: a deploy since this tab opened), the
 * page starts again once on the new build; a second failure rejects, for the caller to handle.
 */
export function loadMessages(locale: LocaleCode): Promise<Messages> {
  if (locale === 'en') return Promise.resolve(en)
  return loaders[locale]().catch((error: unknown) => {
    if (reloadForNewBuild()) return new Promise<never>(() => {}) // the page is starting again
    throw error
  })
}

// The last language picked in this browser: a convenience for the sign-in page, before we know the account.
const KEY = 'lazyhundred.locale'

function remember(locale: LocaleCode) {
  try {
    localStorage.setItem(KEY, locale)
  } catch {
    // Storage blocked: the account still keeps it once signed in.
  }
}

/** The language to start in, before the account has loaded. */
export function startingLocale(): LocaleCode {
  try {
    const saved = localStorage.getItem(KEY)
    if (isLocale(saved)) return saved
  } catch {
    // Storage blocked: fall through to the browser's language.
  }
  return browserLocale()
}

type I18n = { locale: LocaleCode; t: Messages; setLocale: (locale: LocaleCode) => Promise<void> }

const Context = createContext<I18n | null>(null)

export function I18nProvider({
  locale: first,
  messages,
  children,
}: {
  locale: LocaleCode
  messages: Messages
  children: ReactNode
}) {
  const [state, setState] = useState({ locale: first, t: messages })
  const setLocale = useCallback(async (locale: LocaleCode) => {
    const t = await loadMessages(locale)
    remember(locale)
    document.documentElement.lang = locale
    setState({ locale, t })
  }, [])
  const value = useMemo(() => ({ ...state, setLocale }), [state, setLocale])
  return <Context.Provider value={value}>{children}</Context.Provider>
}

function useI18n(): I18n {
  const value = useContext(Context)
  if (!value) throw new Error('useT() needs <I18nProvider> above it')
  return value
}

/** The words in the current language. */
export const useT = () => useI18n().t

/** The current language, and a way to change it (loads its words first). */
export function useLocale() {
  const { locale, setLocale } = useI18n()
  return { locale, setLocale }
}
