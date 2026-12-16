// Where the calls to action go. The dashboard is on this same site at /app, and the job board is
// the site's front door, / (the backend's page: deploy/caddy/Caddyfile).
// The Chrome Web Store listing doesn't exist yet: set PUBLIC_CHROME_STORE_URL
// in apps/web/.env when it does.
export const links = {
  jobs: '/',
  getStarted: import.meta.env.PUBLIC_APP_URL ?? '/app/',
  signIn: import.meta.env.PUBLIC_SIGN_IN_URL ?? '/app/sign-in',
  chromeStore: import.meta.env.PUBLIC_CHROME_STORE_URL ?? '#extension',
}
