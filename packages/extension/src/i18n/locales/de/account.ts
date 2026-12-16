import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Konto',
  signedInAs: (email: string) => `Angemeldet als ${email}`,
  signOut: 'Abmelden',
  signOutHint: 'Du wirst in diesem Browser vom Dashboard und von der Erweiterung abgemeldet.',
  signingOut: 'Wird abgemeldet…',
}
