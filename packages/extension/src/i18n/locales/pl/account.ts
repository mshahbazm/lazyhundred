import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Konto',
  signedInAs: (email: string) => `Zalogowano jako ${email}`,
  signOut: 'Wyloguj się',
  signOutHint: 'Wylogujesz się z panelu i rozszerzenia w tej przeglądarce.',
  signingOut: 'Wylogowywanie…',
}
