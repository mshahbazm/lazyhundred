// Connecting an AI app to LazyHundred's MCP. Apps connect by OAuth: they
// register themselves, open a LazyHundred page where the person signs in and
// presses Allow, and keep the token. So setup is only the MCP's address; no
// key is ever copied. The extension imports it at runtime:
// `@lazyhundred/shared/connect`.

/** The MCP's address, the only thing an AI app needs to connect. */
export const mcpUrl = (apiUrl: string): string => `${apiUrl.replace(/\/+$/, '')}/v1/mcp`

/** Claude Code: adds LazyHundred for every project; then `/mcp` → lazyhundred → Authenticate opens the sign-in page. */
export const claudeMcpAddCommand = (apiUrl: string): string => `claude mcp add --scope user --transport http lazyhundred ${mcpUrl(apiUrl)}`

/** Codex: adds LazyHundred and starts the sign-in at once (it detects OAuth); `codex mcp login lazyhundred` signs in again. */
export const codexMcpAddCommand = (apiUrl: string): string => `codex mcp add lazyhundred --url ${mcpUrl(apiUrl)}`

/** Cursor: a link that opens Cursor's "install MCP server" prompt for LazyHundred (Cursor's MCP install links); Cursor then opens the sign-in page. */
export const cursorInstallLink = (apiUrl: string): string =>
  `cursor://anysphere.cursor-deeplink/mcp/install?name=lazyhundred&config=${btoa(JSON.stringify({ url: mcpUrl(apiUrl) }))}`
