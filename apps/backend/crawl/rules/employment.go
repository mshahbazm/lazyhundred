package rules

import (
	"strings"

	"app/crawl/job"
)

type typeRule struct {
	re matcher
	t  job.EmploymentType
}

var typeRules = []typeRule{
	{re(`\bfull[- ]?time\b|\bvollzeit\b|\btemps (plein|complet)\b|\b(tiempo|jornada) completa?\b|\b(tempo|período|periodo) integral\b|\btempo pieno\b|\bvoltijd\b`, "i"), job.FullTime},
	{re(`\bpart[- ]?time\b|\bteilzeit\b|\btemps partiel\b|\b(medio tiempo|tiempo parcial|media jornada|jornada parcial)\b|\b(meio período|meio periodo|tempo parcial)\b|\bdeeltijd\b`, "i"), job.PartTime},
	// "As a federal contractor…" (US EEO text) is about the company, not the job.
	{js(`\b(?<!(federal|government|defen[cs]e|general|prime|electrical) )(independent )?contractor\b|\bcontract (role|position|basis|job)\b|\bfreelanc|\bfreiberuflich`, "i"), job.Contractor},
	{js(`\btemporary\b(?! (housing|disability|accommodation|lodging))|\btemp (role|position|job)\b|\bbefristet|(\ben |\bun |\bcontrat\s*:?\s*|\(|:\s*)CDD\b|\btempo determinato\b`, "i"), job.Temporary},
	{re(`\binternship\b|\bintern\b|\bpraktikum\b|\bwerkstudent|\bstagiaire\b|\bpasant[ií]a\b|\bpr[aá]cticas (profesionales|curriculares|remuneradas)\b|\bbecari[oa]\b|\best[aá]gio\b|\btirocinio\b`, "i"), job.Intern},
}

var cdi = re(`\bCDI\b`, "")

// EmploymentTypeFrom is every job type the text states, or nil.
func EmploymentTypeFrom(text string) []job.EmploymentType {
	var found []job.EmploymentType
	for _, r := range typeRules {
		if r.re.MatchString(text) {
			found = append(found, r.t)
		}
	}
	// A French CDI is a permanent contract: full-time unless the text says part-time.
	if cdi.MatchString(text) && !has(found, job.FullTime) && !has(found, job.PartTime) {
		found = append(found, job.FullTime)
	}
	return found
}

var (
	labelTemporary  = re(`temp|seasonal|fixed term|befristet`, "")
	labelContractor = re(`contract|freelanc|consult`, "")
	labelFullTime   = re(`full ?time|permanent|vollzeit`, "")
	labelPartTime   = re(`part ?time|teilzeit`, "")
	labelIntern     = re(`intern|trainee|apprentice|working student|werkstudent`, "")
)

// EmploymentTypeFromLabel maps an ATS's own employment-type label onto schema.org values, or nil.
func EmploymentTypeFromLabel(label string) []job.EmploymentType {
	if label == "" {
		return nil
	}
	l := strings.NewReplacer("_", " ", "-", " ").Replace(jsLower(label))
	// Every type the label names ("Part Time to Full Time" is both). Fixed-term
	// is checked first: a "fixed term contract" is temporary, not a contractor.
	var found []job.EmploymentType
	if labelTemporary.MatchString(l) {
		found = append(found, job.Temporary)
	} else if labelContractor.MatchString(l) {
		found = append(found, job.Contractor)
	}
	if labelFullTime.MatchString(l) {
		found = append(found, job.FullTime)
	}
	if labelPartTime.MatchString(l) {
		found = append(found, job.PartTime)
	}
	if labelIntern.MatchString(l) {
		found = append(found, job.Intern)
	}
	if strings.Contains(l, "volunteer") {
		found = append(found, job.Volunteer)
	}
	if strings.Contains(l, "per diem") {
		found = append(found, job.PerDiem)
	}
	return found
}
