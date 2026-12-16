# LazyHundred in chat

Connect the API server’s `/v1/mcp` endpoint over Streamable HTTP with OAuth.
The dashboard’s **MCP** page has the address for this installation. A hosted
chat client needs an HTTPS endpoint it can reach. Refresh the client’s tool
list after upgrading. Existing connections can still search and queue jobs.
To preview CV text, reconnect and approve the updated consent screen.

## Focused views

Each tool opens the task requested in chat. Searches keep the query and
filters from the conversation. The job list offers profile ranking, a remote
filter, selection and paging. Ask in chat to change the search terms.

An explicit request such as “Show the LazyHundred overview” uses
`show_overview`. This is the only view with all the destinations. It reads
profile readiness to choose the starting sort for jobs. Opening a section
loads its data on demand.

## Client support

The same tools return structured data and JSON text on every client. The
client decides whether to show the server icon and interactive views.

- [ChatGPT](https://developers.openai.com/plugins/build/chatgpt-ui) and
  [Claude](https://modelcontextprotocol.io/extensions/apps/overview) support
  the MCP Apps standard. Use a client surface that renders apps and allows
  calls to the connected server.
- [OpenClaw](https://docs.openclaw.ai/cli/mcp/apps) has an opt-in host in its
  Control UI. Enable MCP Apps and restart the Gateway. The
  [remote server connection](https://docs.openclaw.ai/cli/mcp/transports)
  also needs OAuth.
- [VS Code](https://code.visualstudio.com/docs/agents/reference/ai-settings)
  has a `chat.mcp.apps.enabled` setting.
- [Hermes](https://hermesagent.com/docs/user-guide/features/mcp) and
  [Kimi Code](https://www.kimi.com/code/docs/en/kimi-code-cli/customization/mcp)
  document remote MCP tools and OAuth. Use their tool responses where the
  client lacks a renderer. For models such as DeepSeek, check which MCP
  client is hosting the conversation.

## Building and checking the views

Run `npm run build:mcp` from `apps/backend` after editing the widget.
Both `npm run dev` and `npm run build` run this step. The Go server reads
`public/build/mcp/app.html` relative to its working directory. If the file
is absent, it serves the tools without advertising a view. The document
bundles scripts, fonts and styles. The host handles all tool calls and
external links. No account data goes into the static resource.

1. Check that `tools/list` links `search_jobs` to a `ui://` resource and
   `resources/read` returns `text/html;profile=mcp-app`.
2. Ask for recommended jobs. Check the order, select jobs across two pages,
   review the selection, and check that locked previews cannot be selected.
   Returning to a previous page uses the in-frame history.
3. Open a job. Request a fit report or tailored CV only when you intend to use
   a plan allowance. Follow-up checks read the result by ID.
4. Open a CV from the library. The inline view shows selected generated content
   or available extracted text with contact filtering. The dashboard link uses
   the person’s own signed-in session for the full document. File-only uploads
   and unreadable scans can lack preview text.
5. On a test account, check form editing, answer bank updates and queue
   changes. Each job can be accepted or refused independently. The extension
   is where the person reviews each application and submits it.
