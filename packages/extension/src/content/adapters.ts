// One adapter per ATS. Adapters are small configs over the shared engine:
// where the form lives, how to spot the submit button, anything site-specific.

export interface Adapter {
  id: string
  name: string
  matches: (url: URL) => boolean
  // CSS selector(s) for the application form root. First match wins;
  // falls back to document if none found.
  formRoots: string[]
  submitSelectors: string[]
  // SPA-heavy sites need a MutationObserver to catch late-rendered forms.
  observe?: boolean
  // How the site says an application went through (batch apply, after the
  // person pressed submit): the thank-you page's URL, or words on it.
  success?: { url?: RegExp; text?: RegExp }
}

export const ADAPTERS: Adapter[] = [
  {
    id: 'greenhouse',
    name: 'Greenhouse',
    matches: (u) => /(^|\.)greenhouse\.io$/.test(u.hostname),
    formRoots: ['#application-form', '#application_form', 'form[action*="applications"]', '#main_fields', '#app_body'],
    submitSelectors: ['#submit_app', 'button[type=submit]', 'input[type=submit]'],
    observe: true,
    // job-boards.greenhouse.io/{slug}/jobs/{id}/confirmation
    success: { url: /\/confirmation\/?$/, text: /thank you for applying|application (has been |was |is )?(successfully |now )?(submitted|received)/i },
  },
  {
    id: 'lever',
    name: 'Lever',
    matches: (u) => u.hostname === 'jobs.lever.co' || u.hostname === 'jobs.eu.lever.co',
    formRoots: ['form#application-form', 'form.application-form', 'form[action*="apply"]'],
    submitSelectors: ['button[data-qa="btn-submit"]', 'button[type=submit]'],
    // jobs.lever.co/{slug}/{id}/thanks
    success: { url: /\/thanks\/?$/, text: /application (has been |was |is )?(successfully |now )?(submitted|received)|thank you for applying/i },
  },
  {
    id: 'ashby',
    name: 'Ashby',
    matches: (u) => u.hostname === 'jobs.ashbyhq.com',
    formRoots: ['div[class*="_jobPostingForm_"]', 'form[class*="application"]', 'div[class*="_applicationForm"]', 'form'],
    submitSelectors: ['button[class*="submit"]', 'button[type=submit]'],
    observe: true,
    success: { text: /thank you for applying|application (has been |was |is )?(successfully |now )?(submitted|received)/i },
  },
  {
    id: 'workable',
    name: 'Workable',
    matches: (u) => u.hostname === 'apply.workable.com',
    formRoots: ['form[data-ui="application-form"]', 'form'],
    submitSelectors: ['button[data-ui="submit-application"]', 'button[type=submit]'],
    observe: true,
    success: { text: /thank you for applying|application (has been |was |is )?(successfully |now )?(received|submitted)/i },
  },
  {
    id: 'bamboohr',
    name: 'BambooHR',
    matches: (u) => u.hostname.endsWith('.bamboohr.com'),
    formRoots: ['form#applicationForm', 'form[name="applicationForm"]', 'form'],
    submitSelectors: ['button[type=submit]'],
    observe: true,
  },
  {
    id: 'breezy',
    name: 'Breezy',
    matches: (u) => u.hostname.endsWith('.breezy.hr'),
    formRoots: ['form[name="applyForm"]', 'form.application-form', 'form'],
    submitSelectors: ['button[type=submit]', 'button.submit'],
  },
  {
    id: 'recruitee',
    name: 'Recruitee',
    matches: (u) => u.hostname.endsWith('.recruitee.com'),
    formRoots: ['form[data-testid="application-form"]', 'form'],
    submitSelectors: ['button[type=submit]'],
    observe: true,
  },
  {
    id: 'smartrecruiters',
    name: 'SmartRecruiters',
    matches: (u) => u.hostname === 'jobs.smartrecruiters.com',
    formRoots: ['form', 'body:has(spl-form-field)'],
    submitSelectors: ['button[type=submit]'],
    observe: true,
  },
]

// Teamtailor makes the rest of the page inert while its application is open.
export const APPLICATION_DIALOG = '[role="dialog"][aria-modal="true"]:has(input[name="candidate[email]"])'

export const GENERIC_ADAPTER: Adapter = {
  id: 'generic',
  name: 'this site',
  matches: () => true,
  formRoots: [APPLICATION_DIALOG, 'form'],
  submitSelectors: ['button[type=submit]', 'input[type=submit]'],
  observe: true,
}

export function detectAdapter(href: string): Adapter | null {
  let url: URL
  try {
    url = new URL(href)
  } catch {
    return null
  }
  return ADAPTERS.find((a) => a.matches(url)) ?? null
}

export function findFormRoot(adapter: Adapter): ParentNode {
  for (const sel of adapter.formRoots) {
    const el = document.querySelector(sel)
    if (el) return el
  }
  return document
}
