# LazyHundred

LazyHundred helps you find jobs, prepare CVs and fill application forms in
Chrome, Firefox and Zen. Save your profile and answers once, then review
each application on the employer’s site. **You always press Submit.**

The dashboard and browser extension share one account on your backend.
A fresh installation starts with an empty job board. It does not import
accounts, CVs or listings from the hosted service.

[Local setup](#run-locally) · [Sign in](#enable-sign-in) · [Install the extension](#install-the-extension) · [First application](#try-an-application) · [Troubleshooting](#troubleshooting) · [Contributing](#contributing)

## Run locally

You can browse the dashboard as a guest without OAuth, cloud storage or an
AI key. Run commands from the repository root unless a step changes directories.

### 1. Install dependencies

Use Go 1.27, Bun 1.3, Node.js 22.18+ on the 22.x line or 24.11+ on the
24.x line, npm, and PostgreSQL 18 with pgvector. The dashboard has its own
npm lockfile. Bun manages the other workspaces.

```sh
bun install --frozen-lockfile
(cd apps/backend && npm ci)
```

### 2. Prepare PostgreSQL

On macOS with Homebrew, install and start PostgreSQL. On other platforms,
install PostgreSQL 18, its client tools and pgvector using your package manager.

```sh
brew install postgresql@18 pgvector
brew services start postgresql@18
export PATH="$(brew --prefix postgresql@18)/bin:$PATH"
pg_isready -h 127.0.0.1 -p 5432
```

On a **new local installation**, run these once as a PostgreSQL administrator.
Choose a local password when prompted. If the role and database already
exist, reuse them and check that both extensions are installed.

```sh
createuser --login --pwprompt shortlisted
createdb --owner=shortlisted shortlisted
psql -d shortlisted -c 'CREATE EXTENSION IF NOT EXISTS pg_stat_statements'
psql -d shortlisted -c 'CREATE EXTENSION IF NOT EXISTS vector'
```

### 3. Configure the backend

Copy the [backend settings](apps/backend/.env.example) on first setup.
Keep any existing `.env` and application key.

```sh
(cd apps/backend && cp -n .env.example .env)
```

Edit `DATABASE_URL` in `apps/backend/.env` to match your local database.
Replace `PASSWORD` with your URL-encoded password. Check the host and database
before running migrations.

```dotenv
DATABASE_URL=postgres://shortlisted:PASSWORD@127.0.0.1:5432/shortlisted
```

Generate a key **only if `APP_KEY` is empty**. Keep it stable across restarts.

```sh
(cd apps/backend && go run . key:generate)
(cd apps/backend && go run . migrate)
bun run backend
```

This starts the Go server, queue worker and Vite. Once they are ready, open
the [job board](http://localhost:8000/) and [dashboard](http://localhost:8000/app).
An empty board is expected. Check [server health](http://localhost:8000/health)
if the page does not load. Press Ctrl+C to stop the processes. On later runs,
start PostgreSQL, apply any new migrations and run `bun run backend`.

## Enable sign-in

To save a profile or use the extension, create a development OAuth client
with one of the providers below. Register the exact callback URL and set
both variables in `apps/backend/.env`.

| Provider | Backend settings | Local callback |
| --- | --- | --- |
| Google, web application | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | `http://localhost:8000/app/auth/google/callback` |
| LinkedIn, Sign In with OpenID Connect | `LINKEDIN_CLIENT_ID`, `LINKEDIN_CLIENT_SECRET` | `http://localhost:8000/app/auth/linkedin/callback` |

Restart the backend and open [Sign in](http://localhost:8000/app/sign-in).
Use the same browser profile and hostname throughout. If you change
`APP_URL`, update the provider callback and extension settings too.

## Install the extension

Keep the backend running and build the extension in another terminal.
Use a separate browser profile for development. The extension needs access
to web pages to recognize application forms.

Use the development builds below for self-hosting. The production builds
connect to LazyHundred’s hosted API and dashboard. Review the [extension
endpoints](packages/extension/src/lib/api.ts) and browser manifests before
distributing a build for a different server.

### Chrome

1. Run `bun run build:dev`.
2. Open `chrome://extensions`, enable **Developer mode**, choose **Load
   unpacked** and select `apps/chrome/dist/`.
3. Copy the ID shown on the extension card into `EXTENSION_IDS` in
   `apps/backend/.env`.

### Firefox or Zen

1. Use Firefox 140+ or a compatible Zen release. Run `bun run build:firefox:dev`.
2. Open `about:debugging#/runtime/this-firefox`, choose **Load Temporary
   Add-on** and select `apps/firefox/dist/manifest.json`.
3. Add `dev@lazyhundred.com` to `EXTENSION_IDS` in `apps/backend/.env`.
   Reinstall temporary add-ons after restarting the browser.

For both browsers, separate IDs with commas. Restart the backend, sign in
to the local dashboard and open the extension panel. It should show the
same account. Rebuild and reload the extension after changes.

**Use development builds for local work.** By default they use
`http://localhost:8000`. For a different server, copy the
[extension settings](.env.example) to `.env` at the repository root, set
`VITE_API_URL` and `VITE_APP_URL`, then rebuild. These values are visible in
the bundle. Keep all credentials in the backend. The current production
builds target the hosted LazyHundred service and ignore these overrides.

## Try an application

1. Enter your details in [Profile](http://localhost:8000/app/profile).
   For development, use fictional details and a form you control.
2. Add reusable [answers](http://localhost:8000/app/profile/answers).
   If you configured file storage, you can also upload a PDF in
   [CVs](http://localhost:8000/app/cvs).
3. Open an application form directly in the same browser. You can do this
   even with an empty job board. Choose **Fill this application** when the
   extension recognizes the form.
4. Review the fields, attachments and unanswered questions. Stop here for
   a test. For a real application, submit it yourself on the employer’s site.

## Optional features

| Feature | Configuration in `apps/backend/.env` |
| --- | --- |
| CV uploads and PDF replacements | Configure a [private S3-compatible bucket](#cv-file-storage). Leave the five required values empty to run without uploads. |
| AI assistance | Set `OPENAI_API_KEY` for features such as reading a CV or drafting an answer. These send relevant text to the provider and may incur charges. You can edit your profile manually without a key. |
| Semantic search | Configure `EMBED_URL` and run the embedder. Without it, search uses words. |
| AI app connection | Visit [Connected apps](http://localhost:8000/app/mcp). The MCP endpoint is `/v1/mcp` on the API server. The client must be able to reach it. See [interactive views and client support](apps/backend/docs/mcp-apps.md). |

### CV file storage

Set these in `apps/backend/.env` for a private development bucket. Use
credentials scoped to that bucket with permission to list, read, write
and delete objects. Keep public access disabled. The endpoint must be
reachable by both the server and browsers downloading signed links.

```dotenv
S3_ENDPOINT=https://s3.us-west-2.amazonaws.com
S3_REGION=us-west-2
S3_BUCKET=your-private-bucket
S3_ACCESS_KEY_ID=
S3_SECRET_ACCESS_KEY=
S3_USE_PATH_STYLE_ENDPOINT=false
```

Use your provider’s service endpoint and signing region. For
[Cloudflare R2](https://developers.cloudflare.com/r2/api/tokens/), use
`https://<account-id>.r2.cloudflarestorage.com`, region `auto` and the
S3 access key pair. Set `S3_USE_PATH_STYLE_ENDPOINT=true` for providers
that expect the bucket in the URL path. This last setting is optional.

PDFs live in object storage. PostgreSQL stores account data, including
extracted CV text. There is no local file fallback. To move an existing
installation, pause writes and run `go run . resumes:s3 --copy` from
`apps/backend` with the old storage directory mounted and the new credentials
configured. This copies missing PDFs and verifies their checksums.
Run `go run . resumes:s3` to verify without copying. Retire the originals
separately after verifying the migration.

## Development

| Path | What lives here |
| --- | --- |
| [apps/backend](apps/backend/) | Laravel for Go API, React dashboard, job board, OAuth, MCP and AI tasks |
| [apps/chrome](apps/chrome/) and [apps/firefox](apps/firefox/) | Browser manifests and build settings |
| [packages/extension](packages/extension/) | Shared extension panel, background worker and form filling |
| [packages/shared](packages/shared/) | API types, profile helpers and theme |
| [packages/cv](packages/cv/) | CV templates, previews and PDF generation |
| [packages/cv-editor](packages/cv-editor/) | The CV editor the dashboard and the extension share |
| [apps/web](apps/web/) | Static website and legal pages |

| Command | Purpose |
| --- | --- |
| `bun run typecheck` | Check workspace types, Go build and vet, and dashboard types |
| `bun run dev` | Chrome development server with live reload |
| `bun run dev:local` | Start the full stack, including the [job crawler](apps/backend/crawl/), which contacts external sites. Use `bun run backend` for the dashboard alone. |
| `bun run web` | Preview the static website |
| `(cd apps/backend && go run . list)` | List backend commands |

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Database connection fails | Run `pg_isready -h 127.0.0.1 -p 5432` and verify `DATABASE_URL`. |
| Migration reports a missing `vector` extension | Install pgvector for the running PostgreSQL version and enable it in the application database as an administrator. |
| No sign-in button or callback error | Check both provider values, the full callback URL and `APP_URL`. Restart the backend. |
| Dashboard works but extension stays signed out | Check the loaded build directory, browser profile and `EXTENSION_IDS`. The Chrome ID can change when you move the directory. |
| CV upload fails | Check the five required S3 settings and bucket permissions. Use a PDF of at most 10 MB. |

## Contributing

Found a bug or have an idea? [Open an issue](https://github.com/mshahbazm/lazyhundred/issues/new).
For bugs, include steps to reproduce, what you expected and what happened.
For a larger change, start with an issue so we can discuss the approach.
[Report security vulnerabilities privately](SECURITY.md).

To contribute code, push to your own fork and open a pull request. The
repository owner reviews changes before they reach `main`.

1. [Fork LazyHundred](https://github.com/mshahbazm/lazyhundred/fork), clone
   your fork and create a branch from `main`.
2. Follow the [local setup](#run-locally). Keep the change focused and use
   fictional data for examples, screenshots and tests.
3. Run `bun run typecheck` from the repository root and test the affected feature.
4. Push your branch to your fork and [open a pull request](https://github.com/mshahbazm/lazyhundred/compare)
   against `mshahbazm/lazyhundred:main`. Link any related issue, describe
   the change and explain how you tested it.

Forked pull requests wait for maintainer approval before GitHub runs the
checks. Approval to run checks is separate from approval to merge. The
[checks](.github/workflows/checks.yml) build the project without production
credentials. You don’t need to provide keys or a deployment environment.

## Privacy and license

Use synthetic examples in contributions and bug reports. Keep credentials,
signed links, CVs, logs, database exports and real application details out
of commits, screenshots and issues. [Report security concerns privately](SECURITY.md).

Copyright © 2026 Muhammad Shahbaz Manzoor.

LazyHundred’s original code is licensed under the [GNU Affero General Public
License, version 3 only](LICENSE) (`AGPL-3.0-only`). You can self-host, modify
and redistribute it under that license. If you run a modified version that
users interact with over a network, prominently offer those users the
corresponding source code of that version at no charge.

See [third-party notices](THIRD_PARTY_NOTICES.md) for the terms covering
bundled assets. The code license does not grant access to LazyHundred’s
hosted service, accounts or data.
