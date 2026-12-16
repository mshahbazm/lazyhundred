package rules

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"app/crawl/job"
)

// ── category (from the title, its ATS department, then the job's own text) ──
//
// A title names a role and narrows it: in "Medical Device Sales Representative"
// the role is sales, in "Medical Assistant" it is care. So the field words of
// every category compete, and the one that ends last in the title wins (in
// English the role is the last noun; a tie goes to the earlier list). Words
// that name no field ("Assistant", "Coordinator", "Engineer", "Manager") never
// decide on their own: "Engineer" needs a field ("Mechanical", "Software"),
// the department, or clear evidence in the posting's duties and requirements.
//
// The title's head (the role before ",", " - ", "|" or " at ", brackets left
// out) is read first, then the whole title, then the department. Unknown
// stays unknown: a filled value should be right, so unclear titles are left.

// fieldMatcher reports where a field's last match in a title ends (in runes), or -1.
type fieldMatcher interface{ lastEnd(s string) int }

func (r *jsRegexp) lastEnd(s string) int {
	end := -1
	for _, m := range r.all([]rune(s)) {
		end = m.Index + m.Length
	}
	return end
}

// caseSensitive is an RE2 pattern for capitals-only words ("IT" is not "it").
type caseSensitive struct{ re *regexp.Regexp }

func (c caseSensitive) lastEnd(s string) int {
	ms := c.re.FindAllStringIndex(s, -1)
	if len(ms) == 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:ms[len(ms)-1][1]])
}

type fieldRule struct {
	m   fieldMatcher
	cat job.Category
}

// Software, data and IT words: a title with one of them is never physical engineering.
const softwareWords = `software|developer|devops|sre\b|site reliability|cloud|data|machine learning|\bml\b|\bai\b|llm|web|front[- ]?end|back[- ]?end|full[- ]?stack|platform|firmware|embedded software|security|network|\bit\b|qa\b|test automation|salesforce|sap\b|power (bi|apps|automate|platform)|deep learning|computer vision|\bios\b|android|mobile|game|application|ux\b|ui\b|product design`

// Physical engineering fields, in the languages we see most. "Quality", "Test",
// "Systems", "Design", "Project" and "Automation" are left out: a quality or
// test engineer can be software or factory, so the posting decides.
const engineeringFields = `mechanical|mechatronic|civil|structural|geotechnical|electrical|electronics?|power (systems?|electronics)|power\b|hardware|rf\b|analog|pcb|asic|fpga|vlsi|silicon|semiconductor|chip|circuits?|physical design|design verification|dft\b|sram|mixed[- ]signal|rtl\b|flight test|ic\b|ate\b|package design|ingenieurbau|tragwerk\w*|hochbau|tiefbau|chemical|process|manufacturing|production|industrial|aerospace|aeronautic(al|s)?|a[ée]ronautique|roadway|hydraulics?|hydraulique|nucl[ée]aire|aerostructures?|airframe|avionics|automotive|marine|naval|petroleum|reservoir|drilling|mining|environmental|wastewater|water|hvac|mep\b|plumbing|piping|building services|facilities|maintenance|reliability|packaging|materials?|metallurg|welding|tooling|controls?|plc\b|scada|instrumentation|biomedical|agricultural|geological|construction|site|highway|traffic|transportation|railway|rail\b|bridge|drainage|fire protection|acoustic|optical|photonics|laser|robotics?|thermal|propulsion|nuclear|solar|wind\b|energy|substation|transmission|distribution|utility|cost\b|estimating|commissioning|field service|stress|composites?|ceramic|polymer|plastics?|mold|tool and die|maschinenbau|elektrotechnik|bau\b|verfahrenstechnik|versorgungstechnik|automatisierungstechnik|geb[äa]udetechnik|g[ée]nie (civil|m[ée]canique|[ée]lectrique|des proc[ée]d[ée]s|industriel)|m[ée]canique|[ée]lectrique|proc[ée]d[ée]s|mec[aâá]nic[oa]|el[ée]ctric[oa]|el[ée]tric[oa]|qu[ií]mic[oa]|chimic[oa]|meccanic[oa]|elettric[oa]|civile|produ[çc][ãa]o|mechanik|elektryk|budow|werktuigbouw|civiel|elektrotechnisch`

// Words for an engineer in the languages we see most.
const engineerWords = `engineer|engineering|ing[ée]nieur|ingenieur|ingenier[oa]|engenheir[oa]|ingegnere|in[żz]ynier`

var (
	engineerWord  = js(`\b(`+engineerWords+`)`, "i")
	softwareWord  = js(`\b(`+softwareWords+`)`, "i")
	engineerField = js(`\b(`+engineeringFields+`)`, "i")
)

// engineeringTitle matches an engineer of a physical field ("Mechanical Engineer",
// "Ingenieur Elektrotechnik") with nothing software-like in the title. Where it
// ends is where its last field word ends, so a closer field wins ("HVAC Sales Engineer").
type engineeringTitle struct{}

func (engineeringTitle) lastEnd(s string) int {
	if engineerWord.lastEnd(s) < 0 || softwareWord.lastEnd(s) >= 0 {
		return -1
	}
	return engineerField.lastEnd(s)
}

// The field words of each category, in tie order. Only words that name a field:
// "assistant", "coordinator" and "manager" alone are in genericRoles below.
var fieldRules = []fieldRule{
	// IT help desks are tech (below); this is helping customers.
	{js(`\b(customer (support|service|success|care|experience)|client (support|success|services|care)|support (specialist|agent|representative|rep|associate)|technical support|tech support|call cent(er|re)|contact cent(er|re)|chat (agent|support)|cx\b|csr\b|customer relations|kundenservice|kundenbetreuung|kundensupport|kundendienst(?!monteur|techniker)|servicio al cliente|atenci[oó]n al cliente|atendimento|service client|relation client|conseill[eè]re? client(?!e)|soporte t[ée]cnico|suporte t[ée]cnico|t[ée]cnico de (soporte|suporte))`, "i"), job.Support},
	// "Salesforce" is a product; "Lead Gen-AI Engineer" generates no leads; revenue cycle and revenue accounting are finance.
	{js(`\b(sales(?!force)|sdr\b|bdr\b|account executive|account manag|revenue(?! (cycle|accountant|accounting|integrity|recognition|audit))|upsell|business development|closer\b|appointment sett|lead gen(eration)?\b(?![-‑ ]?ai)|inside sales|outbound|cold call|telemarket|partnerships|\w*vertrieb|außendienstmitarbeiter|ventas|vendas|key account|insurance (agent|producer)|vendedor|(ejecutiv[oa]|asesor[a]?|agente|representante|gerente|director[a]?|coordinador[a]?|jefe|analista|consultor[a]?|t[eé]cnico|responsable|attach[ée]e?|technico)[- ]comercial|commercial(e)? (s[ée]dentaire|terrain|itin[ée]rant)|charg[ée]e? d['’]affaires|asesor(a)? de ventas|field applications? engineer|business developer|travel (agent|consultant|specialist|advisor))`, "i"), job.Sales},
	// "sem" not "Semiconductor", "brand" not "Brandschutz" (fire safety), "growth" as a job, not "growth potential".
	{js(`\b(marketing|marketer|seo|sem\b|ppc|content (writer|creator|strategist|manager|marketing)|copywrit|social media|community manager|growth(?! (potential|opportunit))|brand(?!schutz)(?! ambassador)|email market|paid (media|ads|social)|media buyer|digital market|influencer|public relations|pr (manager|specialist)|communications|kommunikation|redakteur|redacteur|r[ée]dacteur|redactie|journalist|press officer)`, "i"), job.Marketing},
	// "tax" not "taxi", "credit" not "credited".
	{js(`\b(account(ant|ing)|book ?keep|financ|payroll|accounts (payable|receivable)|(?<!document )controller|tax(?!i)|billing|cpa\b|audit|treasury|fp&a|credit\b|collections|(?<!(data|testing|specimen|sample|photo|toll) )collector\b|biller\b|revenue cycle|buchhalt|steuerfach|steuerberat|comptab|contab|underwrit|actuar|investment|loan (officer|processor)|mortgage|banker|(investment|corporate|retail|private|priority|branch|commercial) banking|kreditoren|debitoren|bilanz|controlling|trader\b|trading (analyst|assistant|desk)|private equity|equity (research|analyst)|wealth (manag|advis|plann)|portfolio manag|risk (analyst|manager|officer|specialist)|credit risk|claims (adjuster|examiner|specialist|processor|handler|representative)|financial advis|treasurer|fraud|aml\b|kyc\b|anti[- ]money|transaction monitoring|finanzberater|quantitative (researcher|analyst|trader)|quant\b|chargebacks?|dispute (management|analyst|specialist|resolution)|cost (management|analyst|accountant|accounting))`, "i"), job.Finance},
	// Retail stores, care, teaching, trades, kitchens, shops and warehouses: 'other', a real
	// answer. A store's sales associate or "part sales manager" sells over a counter.
	{js(`\b(retail (sales )?(associate|assistant|advisor|consultant|team member|worker|colleague|merchandiser)|sales (associate|advisor|floor|clerk|colleague|team member)|parts? sales (manager|associate|specialist|counter|person)|store (manager|associate|assistant|supervisor|lead|team|clerk|colleague|worker|employee|director|keyholder)|key ?holder|assistant store|asst\.? store|store mgr|shop (assistant|manager|floor)|cashier|beauty (advisor|consultant)|merchandiser|merchandiseu(r|se)|stock (associate|clerk)|verk[äa]ufer(in)?|vendeu(r|se)|conseill[eè]re? de vente|einzelhandel|filialleit\w*|product (demonstrator|ambassador)|brand ambassador|demonstrator|front end (associate|cashier|clerk|supervisor|manager|lead|entry)|shopmitarbeiter\w*|verkaufs(mitarbeiter|hilfe|berater|kraft)\w*|retail (bereich|store|shop)|im retail|addett[oa](\/a)? (alle|alla) vendit)`, "i"), job.Other},
	{js(`\b(attorney|lawyer|paralegal|legal|counsel(?!ing)|court report|nurse|nursing|medical|physician|therapist|therapy|teacher|teaching|tutor|pharmac|dental|clinical|caregiver|health ?care (assistant|worker|aide|support)|care (assistant|worker|aide|giver|coordinator|manager|home|team)|home care|(?<!(it|network|computer|desktop|support|help ?desk|service desk) )technician|mechanics?\b|m[ée]canicien|electrician|driver|warehouse|cook|kitchen|chef\b(?! de (projet|produit|service))|bar\b|waiting staff|waiter|waitress|(?<!(sql|web|windows|linux|application|database|mail|game) )server\b(?! (engineer|administrator|admin|developer|architect|technician|support))|host(ess)?\b|housekeep|janitor|custodian|(?<!(information|cyber|it|data|network|chief) )security (officer|guard)|teller|welder|machinist|plumber|carpenter|forklift|pflege|erzieher|lehrer|voice (actor|artist|talent)|actor|actress|curriculum|household|veterinar|maintenance (team member|worker|associate|assistant|helper|mechanic)|crew member|employ[ée]e? commercial|in-store shopper|retail (merchandising|inventory)|h[ôo]te(sse)? de caisse|responsable caisse|manager de rayon|(fruits et l[ée]gumes|rayon)\b|(produce|meat|seafood|bakery|dairy|frozen|deli) (clerk|associate|manager|team member)|merchandise (leader|associate)|sandwich artist|material handler|coiffeu(r|se)|hairdresser|hair stylist|aide [àa] domicile|verzorgende|support worker|(environmental|nutrition) services aide|dietitian|care professional|(basketball|soccer|football|tennis|swim|swimming|sports?) coach|automotive service (advisor|manager)|traffic management operatives?|streetworks|case manager|florist|floral design(er)?|cnc (programmer|machinist|operator)|fitter\b|lab(oratory)? (assistant|technician|aide)|assistant(e)? de vie|auxiliaire de vie|merchandising (rep|representative|associate|specialist)|vet tech\b|home health|health aide|barista|restaurant|catering|deli\b|speech[- ]language)`, "i"), job.Other},
	{js(`\b(rn\b|lpn\b|lvn\b|cna\b|nurse practitioner|physician assistant|surgeon|psychiatri|psycholog|counsel(l)?or|social work|sozialarbeit|sozialp[äa]dagog|optometr|optician|dentist|hygienist|phlebotom|sonograph|radiolog|radiograph|mammograph|(radiologic|imaging|surgical|nuclear medicine|ct|mri|x-ray|cardiovascular|histo|cytology) technologist|sterile processing|respiratory (therap|care)|paramedic|emt\b|midwife|hebamme|aide[- ]soignant|infirmi(er|[eè]re)|krankenpfleg|altenpfleg|[äa]rztin?\b|m[ée]decin|m[ée]dico|enfermer|ergotherap|logop[äa]d|physiotherap|occupational therap|speech (therap|patholog)|bcba\b|rbt\b|behavior(al)? technician|direct support professional|instructor|professor|lecturer|faculty|educator|paraeducator|paraprofessional|childcare|nanny|librarian|t[ée]chnicien(ne)?(?! (informatique|r[ée]seau|support|syst[eè]me))|techniker|servicetechniker|manutentionnaire|t[ée]cnico(?! (de )?(sistemas|inform[aá]tic|soporte|suporte|redes|ti\b|it\b))|mechatroniker|monteur|elektroniker|elektriker|[ée]lectricien|installateur|anlagenmechaniker|industriemechaniker|schlosser|schwei[ßs]er|soudeur|soldador|maurer|zimmerer|dachdecker|schreiner|tischler|fliesenleger|g[äa]rtner|(?<=zum |als |\/)koch\b|koch\s*[(/]|beikoch|jungkoch|chefkoch|k[öo]chin|cuisinier|cocinero|commis\b|chef de (partie|cuisine|rang)|sous[- ]chef|line cook|prep cook|dishwasher|bartender|barkeeper|sommelier|baker|b[äa]cker|boulang|butcher|boucher|metzger|fleischer|poissonnier|caissi[eè]re?|cajer[oa]|kassierer|grocery|stocker|order (picker|selector)|picker\b|packer\b|lagerist|lagerhelfer|lagerlogistik|magasinier|pr[ée]parateur|cariste|(machine|production|equipment|crane|plant|process|cnc|forklift|assembly|press|packaging|line|heavy equipment|excavator|loader) operator|maschinenbediener|anlagenf[üu]hrer|op[ée]rat(eur|rice)|operari[oa]|production (worker|associate|helper)|produktionshelfer|produktionsmitarbeiter|assembler|hvac|pipefitter|millwright|roofer|roofing|laborer|labourer|bricklayer|drywall|glazier|ironworker|lineman|groundskeeper|landscap|gardener|cleaner|cleaning|reinigung|nettoyage|limpieza|room attendant|porter\b|valet|sicherheitsmitarbeiter|agent de s[ée]curit[ée]|vigilante|lifeguard|fitness (trainer|instructor|coach)|personal trainer|fitnesstrainer|group fitness|yoga|pilates|cdl\b|truck|chauffeur|fahrer|courier|delivery (driver|associate)|police|sheriff|firefighter|correctional)`, "i"), job.Other},
	// Admin words that name the field ("Executive Assistant", "Recruiter", "Buyer").
	{js(`\b(virtual assistant|executive assistant|personal assistant|administrative|admin\b|office (manager|assistant|administrator|coordinator|support|clerk)|data entry|document control(ler)?|recruit|talent acquisition|sourcer|human resources|\bhr\b|people (ops|operations|partner|&|and)|transcription|receptionist|front desk|procurement|purchasing|strategic sourcing|buyer|supply chain|logistics|chief of staff|property manag|einkauf|eink[äa]ufer|personal(referent|sachbearbeiter)|sachbearbeiter|assistenz|recursos humanos|secretar(y|ia|io)|sekretär|secr[ée]taire|recepcionista|r[ée]ceptionniste|empfang|rezeption|b[üu]romanagement|b[üu]rokauf|(file|records|general|admin\w*) clerk|acheteu(r|se)|comprador|disponent|dispatcher|scheduler)`, "i"), job.Admin},
	// IT help desks and service desks are tech, like the rest of IT.
	{js(`\b(developer|software|devops|sre\b|(?<!cnc )programmer|data scien|data analyst|data engineer|machine learning|\bml\b|\bai\b|llm|qa\b|front[- ]?end (developer|engineer)|back[- ]?end|full[- ]?stack|it (support|specialist|administrator|technician|manager|director|analyst)|sysadmin|cloud|security (analyst|engineer|architect|research(er)?)|bioinformatic|hr (core )?(technolog\w*|systems?|information systems)|hris\b|(solutions?|software|cloud|data|enterprise|security|technical|systems?|it|platform|integration|salesforce|network|application|infrastructure|ai|devops|technology) architect|salesforce|entwickler|informatiker|d[ée]veloppeu(r|se)|desarrollador|desenvolvedor|product (manager|owner|management|lead)|scrum master|analytics|database|network (admin|engineer)|help ?desk|service desk|desktop support|deskside support|pc support|sap\b|dba\b|bi (developer|analyst|engineer|consultant|administrator)|business intelligence|power bi|cyber(?!park)|infosec|information security|it[- ]security|informati(k|cien|que)|systemadministrator|administrat(eur|or) (syst|r[ée]seau)|servicenow|sharepoint|java\b|python|kotlin|golang|android|ios\b|data (steward|governance|quality|platform|architect|warehouse|modell?er|annotat|label)|business (systems )?analyst|systems analyst|(?<!(clinical|medical|biomedical) )(research|applied|ml|ai) scientist|web|devsecops|soc (analyst|manager|lead|engineer)|security operations|mlops|site reliability|platform (engineer|engineering)|(?<!(water|civil|transport|rail|road|energy|power|utility) )infrastructure engineer|deep learning|computer vision|information technology|gen-?ai|forward deploy(ed|ment)|technical writ(er|ing)|firmware|embedded software|(?<!(hvac|field|service) )mobile (engineer|developer)|(?<!(mot|vehicle) )tester)`, "i"), job.Tech},
	{caseSensitive{regexp.MustCompile(`\b(IT|ICT)\b`)}, job.Tech},
	{engineeringTitle{}, job.Engineering},
	// Physical engineering roles without an engineer word: drafters, CAD designers, factory quality inspectors, architects of buildings.
	{js(`\b((structural|steel|rebar|mechanical|piping|precast) detailer|draft(er|sman|sperson)|draughts(man|person)|cad (designer|technician|operator)|(mechanical|electrical|piping|structural|hvac|mep|civil|roadway|drainage|transmission lines?|hardware|i&c|cad) design(er)?s?\b|design[- ]build|quality (control )?inspect(or|ion)|qc inspector|bauleiter(in)?|konstrukteur(in)?|technische[rn]? (zeichner|systemplaner)\w*|\w*(bau|maschinenbau|elektro|verfahrens|versorgungs|wirtschafts)ingenieur(in)?|(building|project|licensed|registered) architect|architect(ural)? (designer|technologist|project manager)|architectural|(quantity|land|building) surveyor|architekt(in)?|architecte\b|arquitect[oa])`, "i"), job.Engineering},
	{js(`\b(design(er)?(?<!\b(engineer|engineering|engineers|ingenieur|ingénieur)\b.*)(?!.*\b(engineer|ingenieur|ingénieur))|ux|ui\b|graphic|illustrat|video edit|motion|animator|creative director|art director|photograph|fotograf|videograf|videographer|grafiker|mediengestalter|(concept|3d|vfx|environment|character|game|technical|texture|lighting) artist|compositor)`, "i"), job.Design},
}

// Roles that say little about the field: they decide only when nothing else did,
// the department included. An assistant manager runs a shop shift, not an office.
var genericRoles = []fieldRule{
	{js(`\bassistant (store |restaurant |shift |general |fitness |kitchen |front office |kids club )?(manager|mgr)\b`, "i"), job.Other},
	{js(`\b(assistant(?! (store |restaurant |general |department |shift |branch |area |fitness |kitchen |front office |kids club )?(manager|mgr|director|professor|principal|superintendent|coach))|coordinator|coordinat(eur|rice|or[a]?)|operations|project (coordinator|manager|lead|leader)|projektleit\w*|projektmanag\w*|projektkoordinat\w*|chef de projets?|charg[ée]e? de projets?|jefe de proyectos?|gerente de proyectos?|gestora? de projetos?|projectleider|researcher|va\b)`, "i"), job.Admin},
}

// ATS department labels that say the field outright (the field words don't fit
// them: "R&D", "G&A", "People").
var departmentRules = []categoryRule{
	{re(`^(product( (and|&) (engineering|design|tech))?|technology|tech|it|data|platform)$`, "i"), job.Tech},
	{re(`^(people|talent|g\s?&\s?a|general (and|&) administrative|administration|office|facilities|supply chain|logistics)$`, "i"), job.Admin},
	{re(`^(cs|customer|customers|customer care)$`, "i"), job.Support},
	{re(`^(go[- ]to[- ]market|gtm)$`, "i"), job.Sales},
	{re(`^(creative|ux)$`, "i"), job.Design},
	{re(`^(legal|healthcare|clinical|nursing|medical|education)$`, "i"), job.Other},
	{re(`^(information technology|it & digital|cybersecurity|trust & cybersecurity|software)$`, "i"), job.Tech},
	{re(`^(people (&|and) culture|hr)$`, "i"), job.Admin},
	{re(`^(clinical care|allied health.*|advanced practice providers|physicians( and practitioners)?|culinary|kitchen|housekeeping|food (and|&) beverage.*|front of house|back of house|maintenance|manufacturing|production( & manufacturing)?|warehouse|construction|plant hourly)$`, "i"), job.Other},
	// A shop's own departments: everyone in them works in the store.
	{re(`^(stores?|retail|store operations|retail operations|stores? - retail|.* - retail operations|front end)$`, "i"), job.Other},
	{re(`^(hardware|mechanical|electrical|civil|manufacturing engineering|process engineering|hardware engineering)$`, "i"), job.Engineering},
}

type categoryRule struct {
	re  matcher
	cat job.Category
}

var (
	bracketed = re(`\([^()]*\)|\[[^\[\]]*\]|\{[^{}]*\}`, "")
	// Where a title's role ends: a comma, a spaced dash or bar, " at ", a colon.
	headEnd = re(`\s[-–—|/]\s|[-–—]\s|\s[-–—]|[,|:;]|\s(at|@|bei|chez)\s`, "")
	// A plant's department turns an engineer with no field into a plant engineer.
	plantDepartment = re(`manufactur|production|maintenance|construction|plant|operations`, "i")
)

// titleHead is the role a title names: the part before its first cut, brackets left out.
func titleHead(title string) (head, whole string) {
	whole = jsTrim(bracketed.ReplaceAllString(title, " "))
	head = whole
	if loc := headEnd.FindStringIndex(whole); loc != nil {
		head = jsTrim(whole[:loc[0]])
	}
	return head, whole
}

// fieldOf is the category whose field words end last in text ("" when none match).
func fieldOf(text string, rules []fieldRule) job.Category {
	best, at := job.Category(""), -1
	for _, r := range rules {
		if end := r.m.lastEnd(text); end > at {
			best, at = r.cat, end
		}
	}
	return best
}

// CategoryFrom is the job's field from its title, then its ATS department, then
// (for an engineer of no named field) its duties and requirements, or "".
func CategoryFrom(title, department string, parts JobParts) job.Category {
	head, whole := titleHead(title)
	// The whole title with its brackets last: "(BCBA)", "Koch (m/w/d)".
	// An engineer of no field in the head: the rest of the title may name the
	// field ("Engineer - Mechanical"), not another job ("Director of
	// Engineering, Communications" is not marketing).
	headEngineer := engineerWord.lastEnd(head) >= 0
	for _, text := range []string{head, whole, title} {
		c := fieldOf(text, fieldRules)
		if headEngineer && text != head && c != job.Engineering && c != job.Tech {
			continue
		}
		// A software word in brackets still says software: "Production Engineer (SRE / Python)".
		if c == job.Engineering && softwareWord.lastEnd(title) >= 0 && softwareWord.lastEnd(whole) < 0 {
			continue
		}
		if c != "" {
			return c
		}
	}
	engineer := engineerWord.lastEnd(whole) >= 0
	if dept := jsTrim(department); dept != "" {
		c := fieldOf(dept, fieldRules)
		if c == "" {
			for _, r := range departmentRules {
				if r.re.MatchString(dept) {
					c = r.cat
					break
				}
			}
		}
		switch {
		// An engineer in an engineering department: "Ingénieur qualité" in "Aeronautics".
		case engineer && c == "" && engineerField.lastEnd(dept) >= 0 && softwareWord.lastEnd(title+" "+dept) < 0:
			return job.Engineering
		// An engineer in the plant is a plant engineer; in a clinic or a shop, unclear.
		case engineer && c == job.Other:
			if plantDepartment.MatchString(dept) {
				return job.Engineering
			}
		case c != "":
			return c
		}
	}
	if engineer {
		return engineerFromText(parts)
	}
	return fieldOf(head, genericRoles)
}

// IsEngineering says whether a title alone is physical engineering (machines, buildings, power, plants, chips).
func IsEngineering(title string) bool {
	return CategoryFrom(title, "", JobParts{}) == job.Engineering
}

// What an engineer of no named field works with, as the posting's duties and
// requirements say: code and software tools, or machines, drawings and plants.
var (
	softwareEvidence = js(`\b(programming|source code|codebase|software (development|engineering|design)|ci\/cd|continuous (integration|delivery)|rest(ful)? apis?|apis?\b|microservices|github|gitlab|git\b|python|java(script)?\b|typescript|c\+\+|c#|golang|rust\b|kotlin|swift\b|ruby|php\b|scala\b|kubernetes|docker|terraform|aws\b|azure|gcp\b|google cloud|sql\b|postgres|mysql|mongodb|linux|react\b|node\.?js|backend|back-end|frontend|front-end|full[- ]stack|devops|unit tests?|code reviews?|distributed systems|machine learning|llms?\b|saas\b|web (applications?|services)|data pipelines?|developers?|developer tooling|observability|on-call|deployments?|scalability|technical debt|ios\b|android|mobile apps?|cloud|software)`, "i")
	physicalEvidence = js(`\b(cad\b|autocad|solidworks|catia|creo\b|siemens nx|inventor\b|ansys|revit|plc\b|plcs\b|scada|manufacturing|machining|cnc\b|materials|metallurg|welding|gd&t|fmea|hvac|piping|structural|mechanical|electrical (systems|design|engineering|drawings|schematics)|wiring|schematics?|circuits?\b|pcb\b|oscilloscope|tolerances?|injection mo(u)?ld|six sigma|lean manufacturing|iso 9001|iatf|as9100|production lines?|plant\b|factory|assembly line|tooling|thermal|fluid|hydraulic|pneumatic|civil|construction|site visits|engineering drawings|blueprints|prototyp(e|ing) (parts|hardware)|suppliers?\b|ppap|apqp|spc\b|root cause|8d\b|capa\b|vehicle|aircraft|machinery|equipment|semiconductor|verilog|systemverilog|rtl\b|asic|tape-?out|silicon)`, "i")
)

// engineerFromText decides an engineer of no named field from the evidence in
// the posting's own duties and requirements, only when it clearly points one
// way: at least three different words on one side and at most a quarter as
// many on the other.
func engineerFromText(p JobParts) job.Category {
	software, physical := map[string]bool{}, map[string]bool{}
	for _, part := range [][]string{p.Duties, p.Requirements, p.Preferred} {
		for _, line := range part {
			rs := []rune(line)
			for _, m := range softwareEvidence.all(rs) {
				software[strings.ToLower(m.String())] = true
			}
			for _, m := range physicalEvidence.all(rs) {
				physical[strings.ToLower(m.String())] = true
			}
		}
	}
	s, ph := len(software), len(physical)
	switch {
	case s >= 3 && ph*4 <= s:
		return job.Tech
	case ph >= 3 && s*4 <= ph:
		return job.Engineering
	}
	return ""
}
