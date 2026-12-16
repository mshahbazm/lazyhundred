// Dates in the person's language.
const formats = new Map<string, Intl.DateTimeFormat>()

/** "8 Dec" this year, "8 Dec 2025" otherwise. */
export function shortDate(locale: string, iso: string): string {
  const date = new Date(iso)
  const thisYear = date.getFullYear() === new Date().getFullYear()
  const key = `${locale}:${thisYear}`
  let format = formats.get(key)
  if (!format)
    formats.set(
      key,
      (format = new Intl.DateTimeFormat(locale, {
        day: 'numeric',
        month: 'short',
        year: thisYear ? undefined : 'numeric',
      })),
    )
  return format.format(date)
}

/** Express the minimum posting age in whole days when possible. */
export function jobAge(locale: string, hours: number): string {
  const days = hours % 24 === 0
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: days ? 'day' : 'hour',
    unitDisplay: 'long',
  }).format(days ? hours / 24 : hours)
}
