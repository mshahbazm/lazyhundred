import '../css/app.css'
import { createInertiaApp, router } from '@inertiajs/react'
import { AppShell } from '@/components/app/shell'
import { I18nProvider, loadMessages, startingLocale } from '@/i18n'

// Pages without the sidebar frame; every other page is drawn inside it.
const BARE = new Set(['SignIn', 'Error', 'Connect'])

// Outside a browser (Vite's server-side warm-up) there is no saved choice: English.
const browser = typeof window !== 'undefined'
const locale = browser ? startingLocale() : 'en'
const messages = await loadMessages(locale)
if (browser) {
  document.documentElement.lang = locale
  // A hint for the installed extension, including Inertia sign-out and
  // history navigation. The worker verifies the session with the server.
  router.on('navigate', ({ detail: { page } }) => {
    const root = document.documentElement
    const id = page.props.auth?.user.id ?? ''
    if (root.dataset.lazyhundredUser !== id) root.dataset.lazyhundredUser = id
  })
}

void createInertiaApp({
  layout: (name) => (BARE.has(name) ? undefined : AppShell),
  withApp: (app) => (
    <I18nProvider locale={locale} messages={messages}>
      {app}
    </I18nProvider>
  ),
  serverHead: true,
  progress: { color: '#0b63e5' },
})
