// The profile wizard (sidepanel/wizards/profile.tsx) and its steps (wizards/steps.tsx).

export const onboarding = {
  back: 'Back',
  skip: 'Skip',

  // Setting up a profile: a CV, or the basics by hand
  buildTitle: "Let's set up your profile.",
  buildLead: "Start from your CV, or fill in the basics yourself.",
  buildHaveResumeTitle: 'I already have a resume',
  buildHaveResumeSub: "Upload it — we'll turn it into your profile.",
  buildByHandTitle: "I'll fill it in myself",
  buildByHandSub: "Start with your name and how to reach you.",

  pasteTitle: 'Your CV, please.',
  pasteLead: "Upload it as a PDF.",
  uploadPdf: 'Upload PDF',
  uploadSubIdle: "We read it and build your profile.",
  readingCv: 'Reading your CV…',
  readingCloudSub: "This can take a minute.",

  basicsTitle: "Start with the basics.",
  basicsLead: "Your name and how employers reach you. Add the rest on your profile any time.",
  reviewTitle: 'Does this look right?',
  reviewLead: (roles: number, skills: number) =>
    `Found ${roles} role${roles === 1 ? '' : 's'} and ${skills} skills. Fix anything that's off — the rest is editable later.`,
  looksRight: 'Looks right',
  linkedin: 'LinkedIn',
  github: 'GitHub',
  portfolio: 'Portfolio',
  linkedinPlaceholder: 'linkedin.com/in/you',
  githubPlaceholder: 'github.com/you',
  portfolioPlaceholder: 'yoursite.com',

  answersTitle: 'A few quick basics.',
  jobTypeLabel: 'What are you looking for?',
  jobTypeFullTime: 'Full-time',
  jobTypePartTime: 'Part-time',
  jobTypeContract: 'Contract',
  jobTypeInternship: 'Internship',
  jobTypeFreelance: 'Freelance',
  jobTypeOpenToAny: 'Open to any',
  answersLead: 'Answer once here, never again on an application.',
  salaryHourlyLabel: 'Hourly rate',
  salaryHourlyPlaceholder: 'e.g. 25',
  salaryMonthlyLabel: 'Monthly rate',
  salaryMonthlyPlaceholder: 'e.g. 4000',
  noticeDaysLabel: 'When can you start? (days)',
  noticeDaysHint: '0 = right away',
  continue: 'Continue',

}
