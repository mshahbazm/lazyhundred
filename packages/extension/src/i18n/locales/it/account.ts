import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Account',
  signedInAs: (email: string) => `Accesso effettuato come ${email}`,
  signOut: 'Esci',
  signOutHint: 'In questo browser uscirai sia dalla dashboard sia dall’estensione.',
  signingOut: 'Uscita in corso…',
}
