package prompts

// WriteCoverLetter is an editable cover letter, for one job or general, from the profile alone (no saved letter to start from).
var WriteCoverLetter = Prompt{
	Purpose:      PurposeWriteCoverLetter,
	Version:      2,
	Instructions: applicationWriting(false) + coverLetterInstructions,
}
