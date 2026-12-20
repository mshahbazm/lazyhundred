import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Benvenuto su LazyHundred',
  workTitle: 'Che tipo di lavoro stai cercando?',
  workLead: 'Scegline uno o più. Puoi cambiarlo quando vuoi.',
  kinds: {
    sales: { label: 'Vendite', hint: 'SDR, account executive, account manager' },
    marketing: { label: 'Marketing', hint: 'Contenuti, SEO, advertising, social' },
    support: { label: 'Assistenza clienti', hint: 'Chat, email, customer success' },
    finance: { label: 'Amministrazione e finanza', hint: 'Contabilità, ciclo passivo e attivo' },
    admin: { label: 'Segreteria / VA', hint: 'Assistente, operations, inserimento dati' },
    tech: { label: 'Tech', hint: 'Sviluppatore, QA, supporto IT' },
    engineering: { label: 'Ingegneria', hint: 'Meccanica, civile, elettrica' },
  },
  somethingElse: 'Altro',
  somethingElseHint: 'Dicci che ruolo cerchi',
  rolePlaceholder: 'Scrivi il ruolo, per esempio “codificatore medico”',
  countryLabel: 'Vivi in',
  countryHint: 'Molte offerte indicano da quali Paesi ci si può candidare. Lo usiamo per mostrarti solo i lavori che puoi accettare.',
  countryPick: 'Scegli il tuo Paese',
  countrySearch: 'Cerca un Paese',
  countryNone: 'Nessun Paese trovato',
  showJobs: 'Mostrami le offerte',

  signinEyebrow: 'Ci siamo quasi',
  signinTitle: 'Accedi per vedere le tue offerte',
  signinLead: 'La tua lista, il tuo profilo e le tue candidature sono salvati nel tuo account, così non perdi nulla se cambi computer.',
  google: 'Continua con Google',
  linkedin: 'Continua con LinkedIn',


  guest: {
    jobsBanner: 'Accedi per salvare le offerte, candidarti più in fretta e ricevere offerte scelte per te.',
    moreJobs: 'Accedi per vedere altre offerte.',
    profile: { title: 'Il tuo profilo', lead: 'Accedi per creare il tuo profilo una volta sola. Compila ogni candidatura e resta nel tuo account.' },
    cvs: { title: 'I tuoi CV', lead: 'Accedi per creare CV e adattarne uno a ogni offerta. Restano nel tuo account.' },
    account: { title: 'Non hai effettuato l\'accesso', lead: 'Accedi per tenere profilo, CV e candidature nel tuo account, su ogni computer.' },
  },

  errors: {
    OFFLINE: 'Impossibile raggiungere LazyHundred. Controlla la connessione a internet e riprova.',
    RATE_LIMITED: 'Troppi tentativi. Aspetta un minuto e riprova.',
    CANCELLED: 'L’accesso è stato chiuso prima di finire.',
    other: 'L’accesso non è riuscito. Riprova tra poco.',
  },
}
