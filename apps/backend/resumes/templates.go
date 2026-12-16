package resumes

// TemplateIDs are the CV templates there are. The catalogue itself (formats,
// design, what each needs) is packages/cv/src/catalogue.ts, the one list the
// clients draw from; this mirrors its ids so a CV can only name a template
// that exists. Change them together.
var TemplateIDs = []string{
	"harvard", "atlas", "onyx", "azure", "meridian", "regent", "pivot", "coral", "ivory", "slate", "amber", "mint",
	"europass", "europass-classic", "europass-modern", "europass-timeline", "europass-progress",
	"europass-accent", "europass-elegant",
	"lebenslauf",
}

// DefaultTemplate is the template a CV gets when nobody picked one
// (DEFAULT_TEMPLATE_ID in the catalogue).
const DefaultTemplate = "atlas"
