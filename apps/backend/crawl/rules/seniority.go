package rules

import "app/crawl/job"

var (
	// "Staff" leading a title is a level above senior ("Staff Engineer", "Staff+ Analyst"),
	// except where it means "on the staff": a staff accountant or staff nurse is not senior.
	staffLevel = js(`^staff\+?,? (?!(accountant|accounting|nurse|rn|lpn|auditor|pharmacist|attorney|physician|therapist|psychologist|writer|assistant|development|scheduler|member|chaplain|counsel|cook|sergeant|officer|clerk)\b)`, "")
	// Level numbers at the end of a title or before its qualifier: "Engineer II",
	// "Analyst I - Remote". Two levels ("Engineer I/II") could be either: unknown.
	levelNumber = re(`\b(i{1,3}|iv|v)\s*(?:$|[-–—,(|])`, "")
	twoLevels   = re(`\b(i{1,3}|iv|v)\s*\/\s*(i{1,3}|iv|v)\b`, "")
	levels      = map[string]job.Seniority{"i": job.Entry, "ii": job.Mid, "iii": job.Senior, "iv": job.Senior, "v": job.Senior}
)

type seniorityRule struct {
	re    matcher
	level job.Seniority
}

// An explicit statement in the text: "This is a senior-level role", "Experience level: Entry level".
var seniorityStatements = []seniorityRule{
	{re(`\b(this|it) is an? (entry[- ]level|junior|graduate) (role|position|opportunity|job)\b|\b(experience|seniority|career|job) level\s*[:\-]\s*(entry|junior|graduate)\b|\bno (prior |previous )?experience (is )?(required|necessary|needed)\b`, "i"), job.Entry},
	{js(`\b(this|it) is an? (mid[- ]level|intermediate) (role|position|opportunity|job)\b|\b(experience|seniority|career|job) level\s*[:\-]\s*(mid|intermediate)\b(?![-‑–\s]*senior)`, "i"), job.Mid},
	{re(`\b(this|it) is an? (senior|senior[- ]level) (role|position|opportunity|job)\b|\b(experience|seniority|career|job) level\s*[:\-]\s*senior\b`, "i"), job.Senior},
	{re(`\b(experience|seniority|career|job) level\s*[:\-]\s*(director|executive)\b`, "i"), job.Executive},
}

var (
	// Students: interns, working students, thesis and co-op students. "Stage" is an
	// internship in French and Dutch ("Stage marketing", "Student-stage Tax"), not
	// a theatre stage or a company's stage ("Stage Manager", "Early-Stage Investor").
	student = js(`\b(intern|internship|praktikant(in)?|praktikum|werkstudent(in)?|stagiaire|stagiair|stagist[ae]|pasante|becari[oa]|practicante|estagi[aá]ri[oa]|est[aá]gio|tirocinante|praktykant(ka)?|stażyst(a|ka)|working student|studentische (hilfskraft|aushilfe|mitarbeit\w*)|student (assistant|worker|employee|job)|summer student|externship|co-?op (student|position|term|placement)|abschlussarbeit|masterarbeit|bachelorarbeit|thesis|afstudeer\w*|duales studium|dual(er)? student)\b|(?<!(early|late|growth|seed|final|multi|clinical|first|second|third|next)[- ])\b(student-)?stage\b(?![- ](manager|managers|management|technician|techs?|hand|hands|crew|door|carpenter|electrician|rigger|lighting|sound|director|designer|operations|coordinator|supervisor|lead|engineer|performer|show|production|gate|\d))|实习|インターン|인턴`, "")
	// Vocational training and work-study, learning on the job like an intern ("Ausbildung zum Koch", "Alternance", "Jovem Aprendiz").
	apprentice = js(`(?<!(fortgeschrittener|abgeschlossener|abgeschlossene|mit|nach|ohne) )\b(ausbildung(?!$)|apprentice(ship)?|azubi|auszubildende[rn]?|lehrling|lehrstelle|alternance|alternant(e)?|apprenti(e)?|aprendiz|apprendista|leerling)\b`, "")
	// Assisting a leader is not leading: "Executive Assistant to the CEO", "PA to the Managing Partner".
	assistsLeader = re(`\b(assistant|assistent(in)?|assistenz|secretary|sekretär(in)?|secrétaire|pa|ea)\b.{0,25}\b(to|der|des|for|of)\b`, "")

	executiveTitle = js(`\b(chief|vp|svp|evp|vice[- ]president|(?<!vice[- ])president|head of|director|c[eotf]o|geschäftsführer(in)?|directeur|directrice|directora?|diretora?|direttore|direttrice|direktor(in)?|dyrektor|managing partner|(abteilungs|bereichs)leit(er|erin|ung))\b|^leit(er|erin|ung)\b|^head\s*[-–,:]|[-–,]\s*head$|\bit head\b`, "")
	// "Manager" alone says little (an account manager isn't a team lead), so it's
	// left unknown. "Lead generation" is a job, not a level.
	leadTitle      = js(`\b(lead(?! gen)|(?<!thought )leader|supervisor|team lead|teamleiter(in)?|teamlead|(gruppen|schicht|team)leit(er|erin|ung)|vorarbeiter(in)?|polier|teamleider|ploegleider|leidinggevende|chef d['’]équipe|responsable d['’]équipe|jefe de (equipo|turno|grupo|cuadrilla)|chefe de (equipa|equipe|turno)|capataz|l[ií]der|foreman|forewoman|charge nurse|head (chef|cook|coach|teacher|nurse|gardener|bartender|baker|waiter|server|groundskeeper|mechanic|lifeguard|housekeeper|custodian))\b`, "")
	managerTitle   = re(`\b(manag\w*|superintendent|gerente|gestor[a]?|g[ée]rant[e]?|leiter\w*|responsable|encargad[oa])\b`, "")
	semiSenior     = re(`\b(semi[- ]?senior|ssr)\b`, "")
	seniorTitle    = re(`\b(senior|s[eê]nior|sr\.?|snr|principal|distinguished|starszy|starsza)\b`, "")
	entryTitle     = re(`\b(junior|j[uú]nior|jr\.?|entry[- ]level|trainee|graduate|new grad|młodszy|młodsza)\b`, "")
	associateTitle = js(`^associate\b(?! (professor|partner|principal|director|manager|dean|general counsel|vice))`, "")
	midTitle       = re(`\b(mid[- ]level|intermediate|medior|pleno)\b`, "")
	midWord        = js(`\bmid\b(?!-|\s(market|size|sized|day|days|shift|atlantic|west|south|north|america|cap|year|town|range|tier|office|senior|sr|level|career|sized|valley|island))`, "")
	midSenior      = re(`\bmid\s*[/&]\s*(senior|sr)\b|\b(senior|sr)\s*[/&]\s*mid`, "")
	middleWord     = js(`\bmiddle\b(?!\s+(school|east|eastern|office|market|management|manager|managers|years|age|ages|class|grades?|tennessee|georgia|river|level))`, "")
	middleOther    = re(`\b(senior|junior)\s*[/&]\s*middle\b|\bmiddle\s*[/&]\s*(senior|junior)\b`, "")
)

// The CJK level words need no word boundary.
var cjkLevel = []seniorityRule{
	{re(`总监|部長|本部長|이사`, ""), job.Executive},
	{re(`主管|组长|팀장`, ""), job.Lead},
	{re(`高级|資深|资深|シニア|시니어`, ""), job.Senior},
	{re(`初级|ジュニア|신입|주니어`, ""), job.Entry},
}

// SeniorityFrom is the job's level from its title words, then a level the text
// states, then the years of experience its requirements ask for, or "".
func SeniorityFrom(title, text string, years *int) job.Seniority {
	t := jsLower(title)
	switch {
	case student.MatchString(t) || apprentice.MatchString(t):
		return job.InternLevel
	case executiveTitle.MatchString(t) && !assistsLeader.MatchString(t):
		return job.Executive
	case leadTitle.MatchString(t):
		return job.Lead
	// "Semi Senior" (Spanish) is the middle rung, not senior.
	case semiSenior.MatchString(t):
		return job.Mid
	case seniorTitle.MatchString(t) || staffLevel.MatchString(t):
		return job.Senior
	case entryTitle.MatchString(t):
		return job.Entry
	// "Associate Engineer" is the first rung; an associate professor, partner or director is not.
	case associateTitle.MatchString(t):
		return job.Entry
	case midTitle.MatchString(t):
		return job.Mid
	// "Mid" and "Middle" as a level ("Engineer (Mid)", "Middle Developer"), not a market, place or school.
	case midWord.MatchString(t) && !midSenior.MatchString(t):
		return job.Mid
	case middleWord.MatchString(t) && !middleOther.MatchString(t):
		return job.Mid
	}
	for _, r := range cjkLevel {
		if r.re.MatchString(t) {
			return r.level
		}
	}
	if m := levelNumber.FindStringSubmatch(t); m != nil && !twoLevels.MatchString(t) {
		return levels[m[1]]
	}
	for _, r := range seniorityStatements {
		if r.re.MatchString(text) {
			return r.level
		}
	}
	// A manager's level is how many people they lead, which the years don't say.
	if managerTitle.MatchString(t) {
		return ""
	}
	return levelForYears(years)
}

// levelForYears reads the experience a posting asks for as its level: 0-1
// years is entry, 2-4 mid, 5 or more senior. That is the posting's own
// evidence, not a guess. Years never make a lead or an executive: those
// roles lead people, which years alone don't say.
func levelForYears(years *int) job.Seniority {
	switch {
	case years == nil:
		return ""
	case *years <= 1:
		return job.Entry
	case *years <= 4:
		return job.Mid
	}
	return job.Senior
}
