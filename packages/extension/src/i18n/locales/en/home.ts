// Home: what to do next. The context slot (the page in front of you), the
// "start with your CV" card, the setup checklist, what is waiting for you,
// and what you applied to.
//
// Tone: plain spoken English for someone who may be applying for their first
// job. No jargon, no hedging, and never a claim we can't back — we know an
// application was filled, we do NOT know whether anyone replied.

export const home = {
  matchTitle: "Find jobs that fit your profile",
  // --- context slot: four states, one at a time ---
  onThisPage: 'On this page',
  formOnThisTab: 'Application form on this tab',
  jobOnThisPage: 'Job on this page',
  fieldCount: (n: number) => `${n} field${n === 1 ? '' : 's'}`,
  bubbleOpenNote: 'The LazyHundred panel is open on the page — fill from there, or',
  bringItHere: 'fill it from here',
  fillThisApplication: 'Fill this application',
  fillFoot: "Your default CV attaches · you review and submit",
  noFormHere: 'No form here — the apply button leads somewhere else.',
  saveToList: 'Save to list',

  // --- fit and saving, from the context slot ---
  checkMyFit: 'Check my fit',
  addedJobs: (n: number) => `Added ${n} job${n === 1 ? '' : 's'}.`,
  saveFailed: "Couldn't save this job. Check your connection and try again.",

  // --- applied ---
  recentlyApplied: 'Recently applied',
  seeAllApplied: (n: number) => `See all ${n}`,
  appliedTitle: (n: number) => `Applied · ${n}`,
  appliedEmpty: 'Nothing yet. Applications you send get logged here on their own.',
  // The honesty line. We fill forms; we cannot read anyone's email.
  noInbox: 'I can’t see your inbox.',
  noInboxBody: 'LazyHundred knows you applied because it filled the form — anything after that is yours to mark.',
  cvSent: 'CV sent',
  statusApplied: 'Applied',
  statusInterviewing: 'Interviewing',
  statusOffer: 'Offer',
  statusRejected: 'No',

  // --- fit ---
  yourFit: 'Your fit',
  fitMustHave: 'Must have',
  howYouMatchUp: 'How you match up',
  gapsAddPrompt: 'Have any of these? Add them',
  relDirect: 'direct',
  relTransferable: 'transferable',
  relGap: 'gap',
  notShown: 'not shown',
  scoreMyFit: 'Score my fit',
  scoring: 'Scoring…',
  fitNeedsWork: 'Add your work history to your profile first, so the score has something to go on.',
  updateProfile: 'Update profile',
  haveThis: 'I have this experience',
  sayLabel: 'What did you do? Write it your way.',
  sayPlaceholder: 'For example: I set up the deploy pipeline for our team in GitHub Actions and cut release time from a day to an hour.',
  addTo: 'Add to',
  chooseForMe: 'Choose for me',
  noJob: 'My profile highlights (no job)',
  truthNote: 'We turn this into one CV bullet using only what you wrote. You can edit it in your profile.',
  addToProfile: 'Add to my profile',
  adding: 'Adding…',
  cancel: 'Cancel',
  evidenceAdded: 'Added to your profile.',
  profileChanged: 'Your profile changed, so this score is out of date.',
  checkAgain: 'Check my fit again',
  saveTheJob: 'Save the job',

  saveAndFill: 'Save & fill',
  lookForPanel: 'Look for the LazyHundred panel on the page.',
  fillNoTab: 'No active tab.',
  fillCannotFill: 'This page can’t be filled.',
  fillNoForm: 'No application form found on this page.',

  missedJob: 'Job on this page I didn’t spot?',
  fillAnyway: 'Fill it anyway',
  applyingHere: 'Applying on this page?',
  notRecognised: 'I didn’t recognise an application form here, but I can still fill what’s on the page.',
  fillThisPage: 'Fill this page',

  // --- no profile yet: start with your CV ---
  startTitle: 'Start with your CV',
  startSub: "Upload your CV as a PDF. I'll read it, build your profile from it, and keep it as your first CV.",
  startReading: 'Reading your CV and building your profile. This can take a minute.',
  startReadingButton: 'Reading your CV…',
  startCta: 'Upload your CV',
  startByHand: 'or fill it in by hand',
  startRetry: 'Try again',
  startEmpty: 'I read your CV but found no jobs, schooling or skills in it. A scanned or photographed CV is often unreadable. You can fill your profile in by hand instead.',

  // --- setup checklist and what is waiting ---
  setupTitle: 'Getting set up',
  setupProgress: (done: number, total: number) => `${done} of ${total} done`,
  setupHide: 'Hide',
  setupShow: 'Show setup steps',
  stepProfile: 'Your profile',
  stepCv: 'A CV to send',
  stepCvSub: 'Upload or build one',
  readyToApply: 'Ready to apply',
  readyToApplySub: 'Check them and send',
  questionsWaiting: 'Questions waiting for you',
  questionsWaitingSub: 'Answer once, reused after',
}
