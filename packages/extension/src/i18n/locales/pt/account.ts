import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Conta',
  signedInAs: (email: string) => `Sessão iniciada como ${email}`,
  signOut: 'Terminar sessão',
  signOutHint: 'A sessão será terminada no painel e na extensão neste navegador.',
  signingOut: 'A terminar sessão…',
}
