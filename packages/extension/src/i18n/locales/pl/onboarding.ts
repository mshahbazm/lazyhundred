import type { tLocale } from '../en'
import { plural } from './plural'

export const onboarding: tLocale['onboarding'] = {
  // Setting up a profile: a CV, or the basics by hand
  buildTitle: "Przygotujmy Twój profil.",
  buildLead: "Zacznij od swojego CV albo sam wpisz podstawy.",
  buildHaveResumeTitle: 'Mam już CV',
  buildHaveResumeSub: 'Prześlij je — zamienimy je w Twój profil.',
  buildByHandTitle: "Wypełnię sam",
  buildByHandSub: "Zacznij od imienia i tego, jak się z Tobą skontaktować.",
  back: 'Wstecz',
  skip: 'Pomiń',

  pasteTitle: 'Poproszę Twoje CV.',
  pasteLead: "Prześlij je jako PDF.",
  uploadPdf: 'Wgraj PDF',
  uploadSubIdle: "Odczytamy je i zbudujemy Twój profil.",
  readingCv: 'Czytam Twoje CV…',
  readingCloudSub: "To może potrwać minutę.",
  basicsTitle: "Zacznij od podstaw.",
  basicsLead: "Twoje imię i to, jak pracodawcy mogą się z Tobą skontaktować. Resztę dodasz w profilu, kiedy zechcesz.",
  reviewTitle: 'Zgadza się?',
  reviewLead: (roles: number, skills: number) =>
    `Mam ${roles} ${plural(roles, 'stanowisko', 'stanowiska', 'stanowisk')} i ${skills} ${plural(
      skills,
      'umiejętność',
      'umiejętności',
      'umiejętności',
    )}. Popraw, co się nie zgadza — resztę możesz edytować później.`,
  looksRight: 'Zgadza się',
  linkedin: 'LinkedIn',
  github: 'GitHub',
  portfolio: 'Portfolio',
  linkedinPlaceholder: 'linkedin.com/in/you',
  githubPlaceholder: 'github.com/you',
  portfolioPlaceholder: 'yoursite.com',

  answersTitle: 'Kilka szybkich podstaw.',
  jobTypeLabel: 'Czego szukasz?',
  jobTypeFullTime: 'Pełny etat',
  jobTypePartTime: 'Część etatu',
  jobTypeContract: 'Kontrakt',
  jobTypeInternship: 'Staż',
  jobTypeFreelance: 'Freelance',
  jobTypeOpenToAny: 'Otwarte na wszystko',
  answersLead: 'Odpowiedz raz tutaj — i nigdy więcej w żadnej aplikacji.',
  salaryHourlyLabel: 'Stawka godzinowa',
  salaryHourlyPlaceholder: 'np. 25',
  salaryMonthlyLabel: 'Wynagrodzenie miesięczne',
  salaryMonthlyPlaceholder: 'np. 4000',
  noticeDaysLabel: 'Kiedy możesz zacząć? (dni)',
  noticeDaysHint: '0 = od razu',
  continue: 'Dalej',

}
