package embedding

import (
	"strings"

	"app/crawl/rules"
)

// Each job has two vectors, chosen by a dry run (2,322 jobs, 32 searches,
// judged): the title card finds jobs by what they are called, the core by what
// the work is. Search fuses both with the keyword ranking.

// coreMax is how much of the duties, and then of the requirements, the core
// text keeps (characters, cut at whole lines): about 400 tokens in all, well
// inside the model's 512.
const coreMax = 800

// TitleCard is the job's name and its department. Not the seniority: the
// rules fill that in and re-derive it, and a rules run must not re-embed
// every job.
func TitleCard(title string, department *string) string {
	card := strings.TrimSpace(title)
	if department != nil {
		if d := strings.TrimSpace(*department); d != "" {
			card += "\n" + d
		}
	}
	return card
}

// Core is the job in a few hundred words: the title, its duties and its
// requirements, without the company's blurb, benefits and legal text (the
// same for every job of an employer, they would pull its jobs together).
func Core(title, description, employer string) string {
	return rules.CoreText(title, rules.PartsOf(description, employer), coreMax)
}
