// Choices saved on the person's account, so every device and the extension follow them.
import { router } from '@inertiajs/react'
import { useLocale, type LocaleCode } from '@/i18n'
import { pageHref } from './me'

/** Switches the dashboard's language at once, and saves it on the account (PATCH /app/settings). */
export function useChooseLocale() {
  const { setLocale } = useLocale()
  return async (next: LocaleCode) => {
    await setLocale(next)
    router.patch(pageHref('/settings'), { locale: next }, { preserveState: true, preserveScroll: true })
  }
}
