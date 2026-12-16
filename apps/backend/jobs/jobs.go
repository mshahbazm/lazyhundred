package jobs

import (
	"app/answers"
	"app/fit"
	"app/prepared"
	"app/resumes"
)

var All = []any{
	resumes.Reading{},
	fit.Rating{},
	prepared.Answering{},
	answers.Polishing{},
	resumes.Tailoring{},
}
