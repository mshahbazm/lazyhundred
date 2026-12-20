import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Bienvenue sur LazyHundred',
  workTitle: 'Quel type de poste recherchez-vous ?',
  workLead: 'Choisissez un ou plusieurs domaines. Vous pourrez changer cela à tout moment.',
  kinds: {
    sales: { label: 'Commercial', hint: 'SDR, account executive, chargé de clientèle' },
    marketing: { label: 'Marketing', hint: 'Contenu, SEO, publicité, réseaux sociaux' },
    support: { label: 'Service client', hint: 'Chat, e-mail, customer success' },
    finance: { label: 'Finance', hint: 'Comptabilité, comptes fournisseurs et clients' },
    admin: { label: 'Administratif / VA', hint: 'Assistant, opérations, saisie de données' },
    tech: { label: 'Tech', hint: 'Développeur, QA, support informatique' },
    engineering: { label: 'Ingénierie', hint: 'Mécanique, génie civil, électrique' },
  },
  somethingElse: 'Autre chose',
  somethingElseHint: 'Dites-nous quel poste vous cherchez',
  rolePlaceholder: 'Saisissez le poste, par exemple « codeur médical »',
  countryLabel: 'Votre pays de résidence',
  countryHint: 'Beaucoup d’offres précisent depuis quels pays on peut postuler. Nous nous en servons pour n’afficher que les postes accessibles pour vous.',
  countryPick: 'Choisissez votre pays',
  countrySearch: 'Rechercher un pays',
  countryNone: 'Aucun pays trouvé',
  showJobs: 'Voir les offres',

  signinEyebrow: 'Presque fini',
  signinTitle: 'Connectez-vous pour voir vos offres',
  signinLead: 'Votre liste, votre profil et vos candidatures sont enregistrés dans votre compte : rien n’est perdu si vous changez d’ordinateur.',
  google: 'Continuer avec Google',
  linkedin: 'Continuer avec LinkedIn',


  guest: {
    jobsBanner: 'Connecte-toi pour enregistrer des offres, postuler plus vite et recevoir des offres choisies pour toi.',
    moreJobs: 'Connecte-toi pour voir plus d\'offres.',
    profile: { title: 'Ton profil', lead: 'Connecte-toi pour créer ton profil une seule fois. Il remplit chaque candidature et reste sur ton compte.' },
    cvs: { title: 'Tes CV', lead: 'Connecte-toi pour créer des CV et en adapter un à chaque offre. Ils restent sur ton compte.' },
    account: { title: 'Tu n\'es pas connecté', lead: 'Connecte-toi pour garder ton profil, tes CV et tes candidatures sur ton compte, sur tous tes ordinateurs.' },
  },

  errors: {
    OFFLINE: 'Impossible de joindre LazyHundred. Vérifiez votre connexion internet et réessayez.',
    RATE_LIMITED: 'Trop de tentatives. Attendez une minute, puis réessayez.',
    CANCELLED: 'La connexion a été fermée avant la fin.',
    other: 'La connexion n’a pas fonctionné. Réessayez dans un instant.',
  },
}
