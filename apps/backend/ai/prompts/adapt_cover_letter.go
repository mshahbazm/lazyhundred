package prompts

// AdaptCoverLetter is a cover letter, for one job or general, that lightly edits the person's saved letter (writingReference) instead of starting fresh.
var AdaptCoverLetter = Prompt{
	Purpose:      PurposeAdaptCoverLetter,
	Version:      2,
	Instructions: applicationWriting(true) + coverLetterInstructions,
}
