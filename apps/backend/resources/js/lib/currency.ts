// The money each country pays in (ISO 3166-1 → ISO 4217). A copy of
// packages/shared/src/currency.ts (this app doesn't import the shared package).

/** Currencies used by several countries, and the countries that use them. */
const SHARED: Record<string, string> = {
  USD: 'US AS BQ EC FM GU IO MH MP PR PW SV TC TL UM VG VI ZW',
  EUR: 'AD AT AX BE BL CY DE EE ES FI FR GF GP GR HR IE IT LT LU LV MC ME MF MQ MT NL PM PT RE SI SK SM TF VA XK YT',
  XOF: 'BJ BF CI GW ML NE SN TG',
  XAF: 'CM CF CG GA GQ TD',
  XCD: 'AG AI DM GD KN LC MS VC',
  AUD: 'AU CC CX HM KI NF NR TV',
  NZD: 'NZ CK NU PN TK',
  DKK: 'DK FO GL',
  NOK: 'NO BV SJ',
  CHF: 'CH LI',
  GBP: 'GB GG IM JE GS',
  XPF: 'NC PF WF',
  ANG: 'CW SX',
  MAD: 'MA EH',
  ILS: 'IL PS',
  INR: 'IN BT',
  ZAR: 'ZA LS NA',
}

/** Countries with a currency of their own: country code + currency code. */
const OWN =
  'AE AED AF AFN AL ALL AM AMD AO AOA AR ARS AW AWG AZ AZN BA BAM BB BBD BD BDT BG BGN BH BHD BI BIF BM BMD BN BND ' +
  'BO BOB BR BRL BS BSD BW BWP BY BYN BZ BZD CA CAD CD CDF CL CLP CN CNY CO COP CR CRC CU CUP CV CVE CZ CZK DJ DJF ' +
  'DO DOP DZ DZD EG EGP ER ERN ET ETB FJ FJD FK FKP GE GEL GH GHS GI GIP GM GMD GN GNF GT GTQ GY GYD HK HKD HN HNL ' +
  'HT HTG HU HUF ID IDR IQ IQD IR IRR IS ISK JM JMD JO JOD JP JPY KE KES KG KGS KH KHR KM KMF KP KPW KR KRW KW KWD ' +
  'KY KYD KZ KZT LA LAK LB LBP LK LKR LR LRD LY LYD MD MDL MG MGA MK MKD MM MMK MN MNT MO MOP MR MRU MU MUR MV MVR ' +
  'MW MWK MX MXN MY MYR MZ MZN NG NGN NI NIO NP NPR OM OMR PA PAB PE PEN PG PGK PH PHP PK PKR PL PLN PY PYG QA QAR ' +
  'RO RON RS RSD RU RUB RW RWF SA SAR SB SBD SC SCR SD SDG SE SEK SG SGD SH SHP SL SLE SO SOS SR SRD SS SSP ST STN ' +
  'SY SYP SZ SZL TH THB TJ TJS TM TMT TN TND TO TOP TR TRY TT TTD TW TWD TZ TZS UA UAH UG UGX UY UYU UZ UZS VE VES ' +
  'VN VND VU VUV WS WST YE YER ZM ZMW'

const BY_COUNTRY = new Map<string, string>()
for (const [currency, countries] of Object.entries(SHARED))
  for (const c of countries.split(' ')) BY_COUNTRY.set(c, currency)
for (const [, country, currency] of OWN.matchAll(/([A-Z]{2}) ([A-Z]{3})/g)) BY_COUNTRY.set(country!, currency!)

/** The currency a country pays in (ISO 3166-1 alpha-2 → ISO 4217), or undefined for an unknown code. */
export const currencyOfCountry = (country: string | undefined): string | undefined =>
  country ? BY_COUNTRY.get(country.toUpperCase()) : undefined
