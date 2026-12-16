// The few plain cookies the pages write for the server to read (the job board's guessed country and
// last search: EncryptCookies.Except in bootstrap/app.go). A year, the whole site. SameSite=Lax: sent
// on a top-level GET from another site too (a link to the board), which the board's arrival redirect
// (jobpages.arrival) relies on; never on another site's requests from within its pages.

/** The cookie's value as written, or undefined. */
export function readCookie(name: string): string | undefined {
  return document.cookie
    .split('; ')
    .find((c) => c.startsWith(name + '='))
    ?.slice(name.length + 1)
}

/** Writes the cookie; value must be cookie-safe (encode it first). */
export function writeCookie(name: string, value: string): void {
  const secure = location.protocol === 'https:' ? '; secure' : ''
  document.cookie = `${name}=${value}; path=/; max-age=${365 * 24 * 60 * 60}; samesite=lax${secure}`
}
