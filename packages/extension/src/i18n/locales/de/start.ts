import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Willkommen bei LazyHundred',
  workTitle: 'Welche Art von Job suchst du?',
  workLead: 'Wähl einen oder mehrere Bereiche. Du kannst das jederzeit ändern.',
  kinds: {
    sales: { label: 'Vertrieb', hint: 'SDR, Account Executive, Account Manager' },
    marketing: { label: 'Marketing', hint: 'Content, SEO, Ads, Social Media' },
    support: { label: 'Kundenservice', hint: 'Chat, E-Mail, Customer Success' },
    finance: { label: 'Finanzen', hint: 'Buchhaltung, Kreditoren und Debitoren' },
    admin: { label: 'Verwaltung / VA', hint: 'Assistenz, Operations, Dateneingabe' },
    tech: { label: 'Tech', hint: 'Entwicklung, QA, IT-Support' },
    engineering: { label: 'Ingenieurwesen', hint: 'Maschinenbau, Bau, Elektrotechnik' },
  },
  somethingElse: 'Etwas anderes',
  somethingElseHint: 'Sag uns, welche Stelle du suchst',
  rolePlaceholder: 'Gib die Stelle ein, zum Beispiel „Medizinische Kodierung“',
  countryLabel: 'Du wohnst in',
  countryHint: 'Viele Jobs geben an, aus welchen Ländern man sich bewerben kann. So zeigen wir dir nur Jobs, die du auch annehmen kannst.',
  countryPick: 'Wähl dein Land',
  showJobs: 'Jobs anzeigen',

  signinEyebrow: 'Fast geschafft',
  signinTitle: 'Melde dich an, um deine Jobs zu sehen',
  signinLead: 'Deine Liste, dein Profil und deine Bewerbungen werden in deinem Konto gespeichert. So geht nichts verloren, wenn du den Computer wechselst.',
  google: 'Weiter mit Google',
  linkedin: 'Weiter mit LinkedIn',


  errors: {
    OFFLINE: 'LazyHundred ist nicht erreichbar. Prüf deine Internetverbindung und versuch es noch einmal.',
    RATE_LIMITED: 'Zu viele Versuche. Warte eine Minute und versuch es dann noch einmal.',
    CANCELLED: 'Die Anmeldung wurde geschlossen, bevor sie fertig war.',
    other: 'Die Anmeldung hat nicht geklappt. Versuch es gleich noch einmal.',
  },
}
