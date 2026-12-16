# LazyHundred for Firefox

This archive contains the build inputs for private Mozilla review.
Use macOS or Linux with Node.js 22 and Bun 1.3.5. Install Node from
https://nodejs.org/ and Bun with `npm install -g bun@1.3.5`.
The submission was built on macOS arm64 with Node.js 22.23.1.

From the extracted archive root run

```sh
bun install --frozen-lockfile
bun run --cwd apps/firefox build
```

Compare the files under `apps/firefox/dist-prod/` with the extracted add-on.
No server, credentials, environment files or signing keys are needed to build it.

The Firefox manifest and Vite configuration are in `apps/firefox/`. CRXJS
bundles the background event page and a standalone content script. React
and Tailwind build the sidebar. The source for these three parts is in
`packages/extension/src/`. The other two packages contain shared types,
form helpers, styles and the CV renderer. All executable code is bundled.

The package manifests and bun.lock identify the npm releases used by the build.
The CV renderer calls jsPDF's drawing functions and outputs a PDF data URI.
Rollup excludes the optional HTML and SVG converters. The add-on never calls
jsPDF's HTML importer or React's dangerouslySetInnerHTML. PDF.js loads the
bundled worker via the local URL in packages/cv/src/preview.ts. The add-on
does not configure any external worker or decoder path. The submission
targets desktop Firefox only, including Firefox 140 ESR.
