// Package identity decides when two boards or employers are one company, logs
// every join, and follows merged employers to the one that stayed.
//
// We sell this data, so precision beats recall: a wrong merge is far worse
// than a missed one. Two boards or employers are joined only when at least two
// independent strong signals agree and none disagrees (Judge), or, within one
// ATS account, when nothing disagrees (its sites share one account):
//
//	website   the same company-owned website (site.BareDomain already refuses shared
//	          hosts, ATS hosts and reserved names); two different ones disagree
//	name      the names agree (SameCompanyName, also one starting the other), or, on one
//	          website, both start with its label ("huaweisweden" / "Huawei Technologies"
//	          on huawei.com); two given names that don't disagree, while a name read off
//	          an ATS id can agree but never disagree
//	linkedin  the same LinkedIn company page; two different ones disagree
//	tenant    the same ATS account (Workday/Oracle tenant, or one ATS company id)
//
// Names read off the same ATS id (Workday's "nvidia" → "Nvidia" on both sides)
// are the tenant again, not a signal of their own. When in doubt they stay
// apart, and the near-miss is logged. Every join, refusal, merge, split and
// restore is a row in crawl.employer_joins (Log), so each can be checked and undone.
package identity

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"golang.org/x/text/unicode/norm"

	"app/crawl/job"
	"app/crawl/site"
	"app/crawl/sources"
)

// Legal forms and filler that say nothing about which company it is.
var filler = set("the", "inc", "incorporated", "llc", "llp", "lp", "ltd", "limited", "corp", "corporation", "co", "company", "plc", "pllc",
	"gmbh", "mbh", "ag", "kg", "se", "sa", "sas", "sarl", "srl", "spa", "bv", "nv", "oy", "ab", "as", "asa", "aps", "pty", "pvt", "pte", "private")

// Words that don't tell one company from another: a name made of only these is no evidence.
var generic = set("and", "of", "for", "health", "healthcare", "careers", "career", "jobs", "job", "group", "holdings", "holding", "global",
	"international", "services", "service", "solutions", "systems", "technologies", "technology", "tech", "labs", "lab", "team",
	"partners", "consulting", "capital", "ventures", "industries", "enterprises", "digital", "media", "software", "hiring", "recruiting",
	"staffing", "talent", "usa", "us", "uk", "europe", "america", "americas", "north", "south", "east", "west", "new")

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// folded is s decomposed (NFKD) without combining marks, lowercase.
func folded(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.M, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// NameTokens is a company name's words, lowercase without accents, legal forms
// dropped: "Bürkert GmbH & Co. KG" → ["burkert", "and"].
func NameTokens(name string) []string {
	s := strings.ReplaceAll(folded(name), "&", " and ")
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return !isWordRune(r) }) {
		if !filler[t] {
			out = append(out, t)
		}
	}
	return out
}

// NameRule: Prefix false leaves out the bare "one starts the other" match ("Meta" / "Metabase").
type NameRule struct{ NoPrefix bool }

// SameCompanyName says whether two names can be one company. Either every word
// of one is in the other, and that one has a word of its own ("Notion" /
// "Notion Labs, Inc."; "Health" / "Mercy Health" doesn't count), or one name
// is a single word that runs the other's words together, at their boundaries
// ("madisonreed" / "Madison Reed"), or one name, written without spaces or
// symbols, starts the other ("1KOMMA5°" / "1komma5grad", "CoreWeave" /
// "CoreWeave Europe"; "Meta" / "Metabase" too). A name is one signal: alone it
// never joins (Judge wants a second), which is what makes the loose prefix safe.
func SameCompanyName(a, b string, rule NameRule) bool {
	ta, tb := NameTokens(a), NameTokens(b)
	return within(ta, tb) || within(tb, ta) || runTogether(ta, tb) || runTogether(tb, ta) ||
		(!rule.NoPrefix && (startsWith(ta, tb) || startsWith(tb, ta)))
}

// Shortest name, without spaces or symbols, that may start another: "acme" yes, "ibm" no.
const minPrefix = 4

func anyDistinct(tokens []string) bool {
	for _, t := range tokens {
		if !generic[t] {
			return true
		}
	}
	return false
}

func jsLen(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func startsWith(part, whole []string) bool {
	p := strings.Join(part, "")
	return jsLen(p) >= minPrefix && anyDistinct(part) && strings.HasPrefix(strings.Join(whole, ""), p)
}

func within(part, whole []string) bool {
	all := set(whole...)
	if !anyDistinct(part) {
		return false
	}
	for _, t := range part {
		if !all[t] {
			return false
		}
	}
	return true
}

// runTogether: one is a single word made of many's first two or more words run
// together ("madisonreed"), or of all of them plus a legal form of 3+ letters
// ("initechcorp"; not "novaco").
func runTogether(one, many []string) bool {
	if len(one) != 1 || len(many) == 0 || !anyDistinct(many) {
		return false
	}
	word := one[0]
	joined := many[0]
	for k := 1; k < len(many); k++ {
		joined += many[k]
		if word == joined {
			return true
		}
	}
	if !strings.HasPrefix(word, joined) {
		return false
	}
	rest := word[len(joined):]
	return jsLen(rest) >= 3 && filler[rest]
}

// JoinKind is what a crawl.employer_joins row records:
//
//	website / tenant: a board joined an employer (website + name, or its ATS account);
//	refused: two signals short, or one disagrees: kept apart (employer_id = the
//	  one it got or stays with, other_id = the one it was compared with);
//	merge: employer other_id folded into employer_id (details in crawl.employer_merges);
//	split: a board moved off employer other_id to a new employer employer_id;
//	unmerge: a board moved off employer other_id back to employer_id, restored
//	  from the merge that folded it away;
//	retired: a board deleted as another's duplicate (employer_id = the kept board's employer).
type JoinKind string

const (
	KindWebsite JoinKind = "website"
	KindTenant  JoinKind = "tenant"
	KindRefused JoinKind = "refused"
	KindMerge   JoinKind = "merge"
	KindSplit   JoinKind = "split"
	KindUnmerge JoinKind = "unmerge"
	KindRetired JoinKind = "retired"
)

// Signal is one kind of evidence two sides may share.
type Signal string

const (
	SignalWebsite  Signal = "website"
	SignalName     Signal = "name"
	SignalLinkedIn Signal = "linkedin"
	SignalTenant   Signal = "tenant"
)

// Evidence is what one side (a board, or an employer) shows about who it is. Unknown = "".
type Evidence struct {
	Website string
	Name    string
	// NameFromID: the name was read off the ATS id (NameOf, the slug), not given by the ATS or the jobs.
	NameFromID bool
	LinkedIn   string
	// Tenant is the ATS account: "workday:nvidia", or one ATS company id "smartrecruiters:abbvie".
	Tenant string
	// Host: a board on its own careers host: that host's company domain ("jobb.amendo.se" → "amendo.se", BoardHost).
	Host string
}

// Verdict is Judge's answer: join or not, the signals that agreed, the first that disagreed.
type Verdict struct {
	Join     bool
	Matched  []Signal
	Conflict Signal
}

func (v Verdict) has(s Signal) bool {
	for _, m := range v.Matched {
		if m == s {
			return true
		}
	}
	return false
}

// Signals needed to join.
const needed = 2

// Judge says whether two sides are one company: at least two strong signals agree and none disagrees.
func Judge(a, b Evidence) Verdict {
	var v Verdict
	compare := func(signal Signal, x, y string, same func(x, y string) bool) {
		if x == "" || y == "" {
			return
		}
		if same(x, y) {
			v.Matched = append(v.Matched, signal)
		} else if v.Conflict == "" {
			v.Conflict = signal
		}
	}
	compare(SignalWebsite, a.Website, b.Website, func(x, y string) bool { return x == y })
	// A board on a careers host of the other side's website (jobb.amendo.se on amendo.se) shows that website:
	// the website signal, never a second one. Not when the other side is on another careers host of its own.
	ownSite := func(x, y Evidence) bool {
		return x.Host != "" && x.Host == y.Website && (y.Host == "" || y.Host == x.Host)
	}
	if !v.has(SignalWebsite) && (ownSite(a, b) || ownSite(b, a)) {
		v.Matched = append(v.Matched, SignalWebsite)
	}
	compare(SignalLinkedIn, a.LinkedIn, b.LinkedIn, func(x, y string) bool { return linkedinKey(x) == linkedinKey(y) })
	// Different tenants say nothing (one company can run two accounts).
	sameTenant := a.Tenant != "" && a.Tenant == b.Tenant
	if sameTenant {
		v.Matched = append(v.Matched, SignalTenant)
	}
	// Two names read off the same ATS id are that id twice: no signal of their own.
	if a.Name != "" && b.Name != "" && !(a.NameFromID && b.NameFromID && sameTenant) {
		if NamesAgree(a, b, NameRule{}) || bothNameTheSite(a, b) {
			v.Matched = append(v.Matched, SignalName)
		} else if !a.NameFromID && !b.NameFromID && v.Conflict == "" {
			// A name read off an id ("Datadoghq", "acme-jobs") is a guess: it can agree, never disagree.
			v.Conflict = SignalName
		}
	}
	// One ATS account is one customer of that ATS: enough on its own while nothing disagrees.
	v.Join = v.Conflict == "" && (len(v.Matched) >= needed || sameTenant)
	return v
}

// Shortest website label the names may be read against ("wsp" of wsp.com).
const minLabel = 3

// bothNameTheSite: two sides on one website whose names both name it (label
// 3+ characters, not a generic word): a name starts with the label, or the
// label starts with a name of 4+ characters. On a careers-only domain the
// company's part of the label (site.SiteName) counts only whole.
func bothNameTheSite(a, b Evidence) bool {
	if a.Website == "" || a.Website != b.Website {
		return false
	}
	label := site.SiteLabel(a.Website)
	company := site.SiteName(a.Website)
	if jsLen(label) < minLabel || generic[label] {
		return false
	}
	namesSite := func(name string) bool {
		tokens := NameTokens(name)
		forms := []string{strings.Join(tokens, ""), compactName(name)}
		for _, n := range forms {
			if strings.HasPrefix(n, label) || (jsLen(n) >= minPrefix && strings.HasPrefix(label, n)) {
				return true
			}
		}
		if company == "" {
			return false
		}
		for _, n := range forms {
			if n == company {
				return true
			}
		}
		for _, t := range tokens {
			if t == company {
				return true
			}
		}
		return false
	}
	return namesSite(a.Name) && namesSite(b.Name)
}

// compactName is a name's letters and digits only, lowercase, without accents: "B&MINE Hotels" → "bminehotels".
func compactName(name string) string {
	var b strings.Builder
	for _, r := range folded(name) {
		if isWordRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NamesAgree says whether the names agree, a name read off an id also without a slug ending ("datadoghq" → "datadog").
func NamesAgree(a, b Evidence, rule NameRule) bool {
	an := []string{a.Name}
	if a.NameFromID {
		an = append(an, withoutSlugEnding(a.Name))
	}
	bn := []string{b.Name}
	if b.NameFromID {
		bn = append(bn, withoutSlugEnding(b.Name))
	}
	for _, x := range an {
		for _, y := range bn {
			if SameCompanyName(x, y, rule) {
				return true
			}
		}
	}
	return false
}

// NamesAgreeClosely: the names agree by more than one starting the other:
// every word of one in the other, one run together, or both starting the
// shared website's label. What keeps a board with its employer in crawl:rebuild-employers.
func NamesAgreeClosely(a, b Evidence) bool {
	return a.Name != "" && b.Name != "" && (NamesAgree(a, b, NameRule{NoPrefix: true}) || bothNameTheSite(a, b))
}

// What a company adds to its own name to make an ATS id: "datadoghq", "notionhq", "acmeapp", "acmecareers".
var slugEndings = []string{"hq", "app", "io", "careers", "career", "jobs", "team", "hiring", "recruiting"}

func withoutSlugEnding(name string) string {
	tokens := NameTokens(name)
	if len(tokens) != 1 {
		return name
	}
	word := tokens[0]
	for _, e := range slugEndings {
		if strings.HasSuffix(word, e) && jsLen(word)-jsLen(e) >= 4 {
			return word[:len(word)-len(e)]
		}
	}
	return name
}

// BoardHost is the company domain a board's id is a host on, when it is the
// company's own (a custom careers host): "jobb.amendo.se" → "amendo.se"; an
// ATS's or a shared host ("acme.teamtailor.com") → "".
func BoardHost(slug string) string {
	host, _, _ := strings.Cut(slug, "/")
	if !strings.Contains(host, ".") {
		return ""
	}
	return site.BareDomain(host)
}

// Host labels that say "careers site", not whose.
var hostFiller = set("www", "careers", "career", "jobs", "job", "apply", "join", "work", "hiring", "recruiting")

var idWordSplit = regexp.MustCompile(`[-_\s]+`)

// BoardIDName is a board's name read off its ATS id: the ATS's reading
// (Workday's "nvidia/wd5/…" → "Nvidia"), a custom careers host's domain label
// ("jobb.amendo.se" → "Amendo"), an ATS host's company label
// ("acme.teamtailor.com" → "Acme"), else the id ("notion-labs" → "Notion Labs").
func BoardIDName(source job.ATS, slug string) string {
	if s, err := sources.For(source); err == nil && s.NameOf != nil {
		if named := s.NameOf(slug); named != "" {
			return named
		}
	}
	first, _, _ := strings.Cut(slug, "/")
	var id string
	if own := BoardHost(slug); own != "" {
		id = site.SiteName(own)
		if id == "" {
			id = site.SiteLabel(own)
		}
	} else if strings.Contains(slug, ".") {
		id = slug
		for _, l := range strings.Split(first, ".") {
			if !hostFiller[strings.ToLower(l)] {
				id = l
				break
			}
		}
	} else {
		id = first
	}
	var words []string
	for _, w := range idWordSplit.Split(id, -1) {
		if w == "" {
			continue
		}
		r := []rune(w)
		words = append(words, strings.ToUpper(string(r[0]))+string(r[1:]))
	}
	return strings.Join(words, " ")
}

// Describe is a verdict for the log and the reports: "website+name", "refused: name disagrees (website)".
func Describe(v Verdict) string {
	names := make([]string, len(v.Matched))
	for i, m := range v.Matched {
		names[i] = string(m)
	}
	signals := strings.Join(names, "+")
	if signals == "" {
		signals = "none"
	}
	if v.Join {
		return signals
	}
	if v.Conflict != "" {
		return "refused: " + string(v.Conflict) + " disagrees (matched " + signals + ")"
	}
	if len(v.Matched) > 0 {
		return "refused: only " + signals
	}
	return "refused: no signal"
}

var linkedinPage = regexp.MustCompile(`(?i)linkedin\.com/(?:company|school|showcase)/([^/?#]+)`)

// linkedinKey: "https://www.linkedin.com/company/Acme-Inc/about" → "acme-inc"; anything else as it is, lowercase.
func linkedinKey(url string) string {
	if m := linkedinPage.FindStringSubmatch(url); m != nil {
		return strings.ToLower(m[1])
	}
	return strings.ToLower(url)
}

// Join is one crawl.employer_joins row.
type Join struct {
	Kind JoinKind
	// FeedID is the board joined, moved or retired ("" for an employer-to-employer merge or refusal).
	FeedID     string
	EmployerID string
	OtherID    string
	// Evidence: the signals and values compared: "website+name stripe.com".
	Evidence     string
	BoardName    string
	EmployerName string
	// Reason: who decided: "crawler", "crawl:websites jobs", "crawl:rebuild-employers", …
	Reason string
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Log writes one join to crawl.employer_joins, in the caller's transaction.
func Log(ctx context.Context, j Join) error {
	_, err := db.Exec(ctx, `insert into crawl.employer_joins (kind, feed_id, employer_id, other_id, evidence, board_name, employer_name, reason)
		values (?, ?, ?, ?, ?, ?, ?, ?)`,
		string(j.Kind), null(j.FeedID), j.EmployerID, null(j.OtherID), null(j.Evidence), null(j.BoardName), null(j.EmployerName), j.Reason)
	return err
}

// RefusedBefore says whether the latest join logged between these two employers, on this website, is a refusal.
func RefusedBefore(ctx context.Context, employerID, otherID, website string) (bool, error) {
	kind, err := db.SelectOne[string](ctx, `select kind::text from crawl.employer_joins
		where employer_id = ? and other_id = ? and evidence like ? order by created_at desc limit 1`,
		employerID, otherID, "% "+website)
	var none *db.NotFoundError
	if errors.As(err, &none) {
		return false, nil
	}
	return kind == string(KindRefused), err
}

// EmployerEvidence is an employer as evidence for Judge: its name, website and LinkedIn page.
type EmployerEvidence struct {
	Evidence
	ID string
}

// EmployerOf reads an employer's evidence; ok is false when there is no such employer (or id is "").
func EmployerOf(ctx context.Context, id string) (EmployerEvidence, bool, error) {
	if id == "" {
		return EmployerEvidence{}, false, nil
	}
	type row struct {
		ID       string  `db:"id"`
		Name     string  `db:"name"`
		Website  *string `db:"website"`
		LinkedIn *string `db:"linkedin"`
	}
	rows, err := db.Select[row](ctx, `select id::text, name, website, links->>'linkedin' as linkedin from app.employers where id = ?::uuid`, id)
	if err != nil || len(rows) == 0 {
		return EmployerEvidence{}, false, err
	}
	r := rows[0]
	return EmployerEvidence{ID: r.ID, Evidence: Evidence{Name: r.Name, Website: deref(r.Website), LinkedIn: deref(r.LinkedIn)}}, true, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
