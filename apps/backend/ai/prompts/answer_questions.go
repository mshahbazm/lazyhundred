package prompts

// AnswerQuestions answers the form fields the rule-based filler couldn't, and checks the doubtful ones it did.
var AnswerQuestions = Prompt{
	Purpose:      PurposeAnswerQuestions,
	Version:      1,
	Instructions: applicationWriting(false) + answerQuestionsInstructions,
}
