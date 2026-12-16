/**
 * After a deploy, a tab opened before it may ask for a file of the old build that is gone (a page or a
 * language). Starting the page again loads the new build. Once only: if the file is still missing
 * after that, the failure is real and the caller shows it.
 */
const KEY = 'lazyhundred.reloadedForNewBuild'
const AGAIN_AFTER_MS = 60_000

/** Reloads the page and answers true, unless it already did so in the last minute. */
export function reloadForNewBuild(): boolean {
  try {
    const last = Number(sessionStorage.getItem(KEY))
    if (last && Date.now() - last < AGAIN_AFTER_MS) return false
    sessionStorage.setItem(KEY, String(Date.now()))
  } catch {
    return false // storage blocked: we couldn't tell a second try from a first, so don't loop
  }
  location.reload()
  return true
}
