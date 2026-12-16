/// <reference types="vite/client" />

// Build-time configuration. Vite inlines these into the bundle, so they are
// visible in the shipped extension: never put a secret here.
interface ImportMetaEnv {
  readonly FIREFOX?: boolean
  /** Our API (apps/backend) for dev builds. Unset = the local dev server, http://localhost:8000. Production builds ignore it. */
  readonly VITE_API_URL?: string
  /** The dashboard (where Google sign-in runs) for dev builds. Unset = VITE_API_URL's server (one app serves both). */
  readonly VITE_APP_URL?: string
}
interface ImportMeta {
  readonly env: ImportMetaEnv
}
