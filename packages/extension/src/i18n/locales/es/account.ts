import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Cuenta',
  signedInAs: (email: string) => `Sesión iniciada como ${email}`,
  signOut: 'Cerrar sesión',
  signOutHint: 'Se cerrará la sesión del panel y de la extensión en este navegador.',
  signingOut: 'Cerrando sesión…',
}
