import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Account',
  signedInAs: (email: string) => `Ingelogd als ${email}`,
  signOut: 'Uitloggen',
  signOutHint: 'Je wordt in deze browser afgemeld bij het dashboard en de extensie.',
  signingOut: 'Uitloggen…',
}
