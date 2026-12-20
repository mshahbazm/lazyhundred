import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Witaj w LazyHundred',
  workTitle: 'Jakiej pracy szukasz?',
  workLead: 'Wybierz jedną lub kilka. Możesz to zmienić w każdej chwili.',
  kinds: {
    sales: { label: 'Sprzedaż', hint: 'SDR, account executive, account manager' },
    marketing: { label: 'Marketing', hint: 'Content, SEO, reklamy, social media' },
    support: { label: 'Obsługa klienta', hint: 'Czat, e-mail, customer success' },
    finance: { label: 'Finanse', hint: 'Księgowość, rozrachunki z dostawcami i klientami' },
    admin: { label: 'Administracja / VA', hint: 'Asystent, operacje, wprowadzanie danych' },
    tech: { label: 'IT', hint: 'Programista, QA, wsparcie IT' },
    engineering: { label: 'Inżynieria', hint: 'Mechanika, budownictwo, elektryka' },
  },
  somethingElse: 'Coś innego',
  somethingElseHint: 'Napisz, jakiego stanowiska szukasz',
  rolePlaceholder: 'Wpisz stanowisko, na przykład „koder medyczny”',
  countryLabel: 'Mieszkasz w',
  countryHint: 'Wiele ofert podaje, z jakich krajów można aplikować. Dzięki temu pokazujemy tylko oferty, które możesz przyjąć.',
  countryPick: 'Wybierz swój kraj',
  countrySearch: 'Szukaj kraju',
  countryNone: 'Nie znaleziono kraju',
  showJobs: 'Pokaż oferty',

  signinEyebrow: 'Prawie gotowe',
  signinTitle: 'Zaloguj się, aby zobaczyć swoje oferty',
  signinLead: 'Twoja lista, profil i aplikacje są zapisane na Twoim koncie, więc nic nie zginie, gdy zmienisz komputer.',
  google: 'Kontynuuj z Google',
  linkedin: 'Kontynuuj z LinkedIn',


  guest: {
    jobsBanner: 'Zaloguj się, aby zapisywać oferty, aplikować szybciej i dostawać dopasowane propozycje.',
    moreJobs: 'Zaloguj się, aby zobaczyć więcej ofert.',
    profile: { title: 'Twój profil', lead: 'Zaloguj się, aby stworzyć profil raz. Wypełnia każde zgłoszenie i zostaje na Twoim koncie.' },
    cvs: { title: 'Twoje CV', lead: 'Zaloguj się, aby tworzyć CV i dopasowywać je do każdej oferty. Zostają na Twoim koncie.' },
    account: { title: 'Nie jesteś zalogowany', lead: 'Zaloguj się, aby profil, CV i zgłoszenia były na Twoim koncie, na każdym komputerze.' },
  },

  errors: {
    OFFLINE: 'Nie można połączyć się z LazyHundred. Sprawdź połączenie z internetem i spróbuj ponownie.',
    RATE_LIMITED: 'Za dużo prób. Odczekaj minutę i spróbuj ponownie.',
    CANCELLED: 'Logowanie zostało zamknięte przed zakończeniem.',
    other: 'Logowanie się nie udało. Spróbuj ponownie za chwilę.',
  },
}
