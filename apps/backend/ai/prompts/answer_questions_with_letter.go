package prompts

// AnswerQuestionsWithLetter is form answers led by the person's saved cover letter (writingReference): their voice and chosen examples first.
var AnswerQuestionsWithLetter = Prompt{
	Purpose:      PurposeAnswerQuestionsWithLetter,
	Version:      1,
	Instructions: applicationWriting(true) + answerQuestionsInstructions,
}
