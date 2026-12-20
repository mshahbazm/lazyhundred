// Both wrappers use the same page detector, panel and background entry points.
export const panelPage = 'src/sidepanel/index.html'
export const backgroundScript = 'src/background/index.ts'
export const contentScript = 'src/content/index.ts'

export const extensionManifest = (mode: string) => ({
  manifest_version: 3,
  name: mode === 'production' ? 'LazyHundred – Job Search & Application Autofill' : 'LazyHundred (dev)',
  short_name: 'LazyHundred',
  version: '0.1.0',
  // Also the Chrome Web Store short description — 132 characters, hard limit.
  // Lead with the job-to-be-done, then the human-review promise.
  description:
    'Find jobs that match your résumé and fill out applications using your profile. You review and submit each one.',
  action: {
    default_title: 'LazyHundred',
  },
  // The content script runs on every page so it can RECOGNISE a job
  // application anywhere, not only on the platforms we ship adapters for.
  // Recognising is all it does uninvited: content/detect.ts scores the page
  // locally and the overlay mounts only on a confident score. No page content
  // leaves the browser unless the user asks us to act on it.
  content_scripts: [
    {
      matches: ['http://*/*', 'https://*/*'],
      js: [contentScript],
      run_at: 'document_idle',
      all_frames: true,
    },
  ],
  // The mascot in the on-page panel's speech bubble.
  web_accessible_resources: [
    { resources: ['mascot/wink.webp', 'mascot/still.webp'], matches: ['http://*/*', 'https://*/*'] },
  ],
  permissions: ['storage', 'scripting', 'identity'],
  // Re-inject into already open tabs and contact our API.
  host_permissions: ['http://*/*', 'https://*/*'],
  icons: {
    '16': 'icons/icon16.png',
    '32': 'icons/icon32.png',
    '48': 'icons/icon48.png',
    '128': 'icons/icon128.png',
  },
})
