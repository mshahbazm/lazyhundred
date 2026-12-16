// First run: what work you want and where you live, then sign in.

export const start = {
  workEyebrow: 'Welcome to LazyHundred',
  workTitle: 'What kind of work are you looking for?',
  workLead: 'Pick one or more. You can change this any time.',
  kinds: {
    sales: { label: 'Sales', hint: 'SDR, account executive, account manager' },
    marketing: { label: 'Marketing', hint: 'Content, SEO, ads, social' },
    support: { label: 'Customer support', hint: 'Chat, email, customer success' },
    finance: { label: 'Finance', hint: 'Bookkeeping, accounts payable and receivable' },
    admin: { label: 'Admin / VA', hint: 'Assistant, operations, data entry' },
    tech: { label: 'Tech', hint: 'Developer, QA, IT support' },
    engineering: { label: 'Engineering', hint: 'Mechanical, civil, electrical' },
  },
  somethingElse: 'Something else',
  somethingElseHint: 'Tell us the role you want',
  rolePlaceholder: 'Type the role, for example "medical coder"',
  countryLabel: 'You live in',
  countryHint: 'Many jobs say which countries can apply. We use this to show only jobs you can take.',
  countryPick: 'Choose your country',
  showJobs: 'Show me jobs',

  signinEyebrow: 'Almost there',
  signinTitle: 'Sign in to see your jobs',
  signinLead: 'Your list, your profile and your applications are saved to your account, so nothing is lost when you change computers.',
  google: 'Continue with Google',
  linkedin: 'Continue with LinkedIn',


  errors: {
    OFFLINE: "Can't reach LazyHundred. Check your internet connection and try again.",
    RATE_LIMITED: 'Too many attempts. Wait a minute, then try again.',
    CANCELLED: 'Sign-in was closed before it finished.',
    other: "Sign-in didn't work. Try again in a moment.",
  },
}
