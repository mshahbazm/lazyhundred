import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Welkom bij LazyHundred',
  workTitle: 'Wat voor werk zoek je?',
  workLead: 'Kies er een of meer. Je kunt dit altijd aanpassen.',
  kinds: {
    sales: { label: 'Sales', hint: 'SDR, account executive, accountmanager' },
    marketing: { label: 'Marketing', hint: 'Content, SEO, advertenties, social media' },
    support: { label: 'Klantenservice', hint: 'Chat, e-mail, customer success' },
    finance: { label: 'Financiën', hint: 'Boekhouding, crediteuren- en debiteurenbeheer' },
    admin: { label: 'Administratie / VA', hint: 'Assistent, operations, data-invoer' },
    tech: { label: 'Tech', hint: 'Developer, QA, IT-support' },
    engineering: { label: 'Engineering', hint: 'Werktuigbouw, civiel, elektrotechniek' },
  },
  somethingElse: 'Iets anders',
  somethingElseHint: 'Vertel ons welke functie je zoekt',
  rolePlaceholder: 'Typ de functie, bijvoorbeeld ‘medisch codeur’',
  countryLabel: 'Je woont in',
  countryHint: 'Veel vacatures vermelden uit welke landen je kunt solliciteren. Zo laten we alleen banen zien die jij kunt aannemen.',
  countryPick: 'Kies je land',
  countrySearch: 'Zoek een land',
  countryNone: 'Geen land gevonden',
  showJobs: 'Toon vacatures',

  signinEyebrow: 'Bijna klaar',
  signinTitle: 'Log in om je vacatures te zien',
  signinLead: 'Je lijst, je profiel en je sollicitaties worden in je account bewaard, dus je raakt niets kwijt als je van computer wisselt.',
  google: 'Doorgaan met Google',
  linkedin: 'Doorgaan met LinkedIn',


  guest: {
    jobsBanner: 'Log in om vacatures op te slaan, sneller te solliciteren en passende tips te krijgen.',
    moreJobs: 'Log in om meer vacatures te zien.',
    profile: { title: 'Je profiel', lead: 'Log in om je profiel één keer te maken. Het vult elke sollicitatie in en blijft in je account.' },
    cvs: { title: 'Je cv\'s', lead: 'Log in om cv\'s te maken en er één aan te passen aan elke vacature. Ze blijven in je account.' },
    account: { title: 'Je bent niet ingelogd', lead: 'Log in om je profiel, cv\'s en sollicitaties in je account te bewaren, op elke computer.' },
  },

  errors: {
    OFFLINE: 'LazyHundred is niet bereikbaar. Controleer je internetverbinding en probeer het opnieuw.',
    RATE_LIMITED: 'Te veel pogingen. Wacht een minuut en probeer het dan opnieuw.',
    CANCELLED: 'Het inloggen werd gesloten voordat het klaar was.',
    other: 'Inloggen is niet gelukt. Probeer het zo nog eens.',
  },
}
