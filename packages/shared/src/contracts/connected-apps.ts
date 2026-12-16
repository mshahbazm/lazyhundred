// /v1/connected-apps: the AI apps (Claude, ChatGPT, Codex, Cursor…) the person
// allowed to use LazyHundred for them through the MCP. An app connects by
// OAuth: the person signs in and presses Allow; Disconnect stops it at once.

export type ConnectedApp = {
  /** The app's OAuth client id: what DELETE /v1/connected-apps/:clientId takes. */
  clientId: string
  /** The name the app registered with (e.g. "Claude Code"); null when it gave none. */
  name: string | null
  /** The app's own web address and logo, when it gave them (unverified: show as text, not as a link). */
  uri: string | null
  icon: string | null
  /** When the person pressed Allow (the latest time, if they allowed it again). */
  connectedAt: string
  /** When the app last reached LazyHundred, to the hour; null when it hasn't yet. */
  lastUsedAt: string | null
}
