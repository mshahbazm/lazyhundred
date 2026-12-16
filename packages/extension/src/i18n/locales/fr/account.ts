import type { tLocale } from '../en'

export const account: tLocale['account'] = {
  title: 'Compte',
  signedInAs: (email: string) => `Connecté en tant que ${email}`,
  signOut: 'Se déconnecter',
  signOutHint: 'Vous serez déconnecté du tableau de bord et de l’extension dans ce navigateur.',
  signingOut: 'Déconnexion…',
}
