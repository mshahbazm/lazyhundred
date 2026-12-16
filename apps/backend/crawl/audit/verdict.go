package audit

// What one audited job came to, and the pure rules that decide it. No I/O
// here: check.go reads the live source and hands the facts to judge.
//
// Fields are compared only against a reference that doesn't go through our
// own mapping: the job page's schema.org JobPosting, or an ATS's raw field
// read by the audit itself (raw.go). Comparing with our own rules run again
// would only prove they are deterministic.

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"app/crawl/job"
	"app/crawl/text"
)

// Sample is which sample a job was drawn in: open here, or closed here in the last few days.
type Sample string

const (
	SampleOpen   Sample = "open"
	SampleClosed Sample = "closed"
)

// Verdict is what one job came to.
//
// field_mismatch: a value of ours is wrong, or the link is broken;
// field_missing: we have none where the source states one (nothing wrong);
// unreachable: we couldn't verify the job (the ATS or its page didn't
// answer, or answered with a wall).
type Verdict string

const (
	VerdictOK                Verdict = "ok"
	VerdictGoneButOpenHere   Verdict = "gone_but_open_here"
	VerdictOpenButClosedHere Verdict = "open_but_closed_here"
	VerdictFieldMismatch     Verdict = "field_mismatch"
	VerdictFieldMissing      Verdict = "field_missing"
	VerdictUnreachable       Verdict = "unreachable"
)

// Field is a field a verdict names. url / apply_url: the link a person would
// follow is gone or lands on the careers home.
type Field string

const (
	FieldTitle     Field = "title"
	FieldCountry   Field = "country"
	FieldWorkplace Field = "workplace"
	FieldPay       Field = "pay"
	FieldURL       Field = "url"
	FieldApplyURL  Field = "apply_url"
)

// ValueFields are the fields compared against a reference, in order.
var ValueFields = []Field{FieldTitle, FieldCountry, FieldWorkplace, FieldPay}

// PageState is how a job page or apply link answered (one GET, redirects followed):
// up = 200 on the job; gone = 404/410 or a host DNS says doesn't exist; home =
// redirected away from the job (the careers home); login = a sign-in wall;
// blocked = 403/429; error = no answer. Only gone and home are a broken link;
// the last three can't say.
type PageState string

const (
	PageUp      PageState = "up"
	PageGone    PageState = "gone"
	PageHome    PageState = "home"
	PageLogin   PageState = "login"
	PageBlocked PageState = "blocked"
	PageError   PageState = "error"
)

func unsure(s PageState) bool { return s == PageLogin || s == PageBlocked || s == PageError }

// Facts are the fields compared, as one side has them ("" / nil: not stated).
type Facts struct {
	Title     string
	Countries []string
	Workplace job.WorkplaceType
	Pay       *job.Salary
}

// FactRef is where a live value came from: an ATS's raw field (raw.go), or the page's own JobPosting markup.
type FactRef string

const (
	RefATSRaw FactRef = "ats_raw"
	RefPage   FactRef = "page"
)

// Outcome is one field's comparison: agrees, wrong, missing (ours empty), or
// unverified (the reference is too coarse to say).
type Outcome string

const (
	Agrees     Outcome = "agrees"
	Wrong      Outcome = "wrong"
	Missing    Outcome = "missing"
	Unverified Outcome = "unverified"
)

// ATS list states: listed, not listed, the board itself gone (404), a list read in part, or an error.
const (
	ATSListed    = "listed"
	ATSNotListed = "not_listed"
	ATSBoardGone = "board_gone"
	ATSPartial   = "partial"
	ATSError     = "error"
)

// Check is one value field's comparison, with both values unless it agrees.
type Check struct {
	Outcome Outcome `json:"outcome"`
	Ref     FactRef `json:"ref"`
	Ours    any     `json:"ours,omitempty"`
	Live    any     `json:"live,omitempty"`
}

// Detail is what was read for one job, kept as crawl.audit_results.detail (the same keys the TypeScript audit wrote).
type Detail struct {
	// The ATS's list (ATSListed …).
	ATS string `json:"ats"`
	// "record": said by the job's own record (raw.go DecidesOpen: there, listed = it answered, not_listed = 404), not the list.
	ATSBy    string    `json:"atsBy,omitempty"`
	ATSError string    `json:"atsError,omitempty"`
	Page     PageState `json:"page,omitempty"`
	// Where the page ended up, when not where we pointed.
	PageURL        string    `json:"pageUrl,omitempty"`
	PageError      string    `json:"pageError,omitempty"`
	Apply          PageState `json:"apply,omitempty"`
	ApplyLandedURL string    `json:"applyLandedUrl,omitempty"`
	ApplyError     string    `json:"applyError,omitempty"`
	// The ATS's raw values the audit read (raw.go), e.g. Workday's remoteType.
	Raw map[string]string `json:"raw,omitempty"`
	// The ATS's raw field couldn't be read.
	RawError string `json:"rawError,omitempty"`
	// Our stored validThrough is past while the job is open here.
	Expired bool `json:"expired,omitzero"`
	// Every value field compared (set, maybe empty, on every listed open job).
	Checks map[Field]Check `json:"checks,omitzero"`
}

func gone(ats string) bool { return ats == ATSNotListed || ats == ATSBoardGone }

// judge is the verdict for one job. The ATS's own list (or job record)
// decides open or gone (a job page can stay up after the job closes; the
// list can't). Then a wrong value or a broken link is a mismatch, a value we
// lack is missing, and a page we couldn't read leaves the job unverified.
func judge(sample Sample, d Detail, ours Facts, refs map[FactRef]Facts) (Verdict, []Field, Detail) {
	listed := d.ATS == ATSListed
	if sample == SampleClosed {
		switch {
		case listed:
			return VerdictOpenButClosedHere, nil, d
		case gone(d.ATS):
			return VerdictOK, nil, d
		}
		return VerdictUnreachable, nil, d
	}
	if gone(d.ATS) {
		return VerdictGoneButOpenHere, nil, d
	}
	if !listed {
		return VerdictUnreachable, nil, d
	}

	checks := map[Field]Check{}
	for _, field := range ValueFields {
		// The ATS's raw field first where the audit reads one (it is the source), else the page's markup.
		var ref FactRef
		for _, r := range []FactRef{RefATSRaw, RefPage} {
			if f, ok := refs[r]; ok && stated(f, field) {
				ref = r
				break
			}
		}
		if ref == "" {
			continue
		}
		live := refs[ref]
		o := compare(field, ours, live, ref)
		if o == Agrees {
			checks[field] = Check{Outcome: o, Ref: ref}
		} else {
			checks[field] = Check{Outcome: o, Ref: ref, Ours: value(ours, field), Live: value(live, field)}
		}
	}
	d.Checks = checks
	by := func(o Outcome) []Field {
		var out []Field
		for _, f := range ValueFields {
			if c, ok := checks[f]; ok && c.Outcome == o {
				out = append(out, f)
			}
		}
		return out
	}
	wrong := by(Wrong)
	if d.Page == PageGone || d.Page == PageHome {
		wrong = append(wrong, FieldURL)
	}
	if d.Apply == PageGone || d.Apply == PageHome {
		wrong = append(wrong, FieldApplyURL)
	}
	missing := by(Missing)
	if len(wrong) > 0 {
		return VerdictFieldMismatch, append(wrong, missing...), d
	}
	if len(missing) > 0 {
		return VerdictFieldMissing, missing, d
	}
	if unsure(d.Page) || (d.Apply != "" && unsure(d.Apply)) {
		return VerdictUnreachable, nil, d
	}
	return VerdictOK, nil, d
}

func stated(f Facts, field Field) bool {
	switch field {
	case FieldTitle:
		return f.Title != ""
	case FieldCountry:
		return len(f.Countries) > 0
	case FieldWorkplace:
		return f.Workplace != ""
	}
	return payStated(f.Pay)
}

// payStated: a figure is given (a zero figure is unknown, job.Salary).
func payStated(p *job.Salary) bool { return p != nil && (p.MinValue != 0 || p.MaxValue != 0) }

func value(f Facts, field Field) any {
	switch field {
	case FieldTitle:
		return f.Title
	case FieldCountry:
		return f.Countries
	case FieldWorkplace:
		return f.Workplace
	}
	if f.Pay == nil {
		return nil
	}
	return f.Pay
}

// compare is our value against a live one that is stated.
func compare(field Field, ours, live Facts, ref FactRef) Outcome {
	switch field {
	case FieldTitle:
		if NormTitle(ours.Title) == NormTitle(live.Title) {
			return Agrees
		}
		return Wrong
	case FieldCountry:
		if len(ours.Countries) == 0 {
			return Missing
		}
		// Several places: one shared country is enough.
		for _, c := range live.Countries {
			if slices.Contains(ours.Countries, c) {
				return Agrees
			}
		}
		return Wrong
	case FieldWorkplace:
		if ours.Workplace == "" {
			return Missing
		}
		// Page markup can only say TELECOMMUTE, and ATSs write it for hybrid jobs too (Workday's "Flex",
		// Ashby's hybrid with remote places): it confirms REMOTE, contradicts ONSITE, can't judge HYBRID.
		if ref == RefPage && live.Workplace == job.Remote {
			switch ours.Workplace {
			case job.Remote:
				return Agrees
			case job.Onsite:
				return Wrong
			}
			return Unverified
		}
		if ours.Workplace == live.Workplace {
			return Agrees
		}
		return Wrong
	}
	a, b := ours.Pay, live.Pay
	if !payStated(a) {
		return Missing
	}
	if a.Currency != "" && b.Currency != "" && a.Currency != b.Currency {
		return Wrong
	}
	if a.UnitText != "" && b.UnitText != "" && a.UnitText != b.UnitText {
		return Wrong
	}
	// One figure each: the same pay however each side writes it (schema.org's `value` is neither a floor nor a ceiling).
	x, y := figures(a), figures(b)
	if len(x) == 1 && len(y) == 1 {
		if closeTo(x[0], y[0]) {
			return Agrees
		}
		return Wrong
	}
	if closeTo(a.MinValue, b.MinValue) && closeTo(a.MaxValue, b.MaxValue) {
		return Agrees
	}
	return Wrong
}

// figures are a salary's figures in our one form (rules.CleanSalary): a range whose ends are equal is one figure.
func figures(p *job.Salary) []float64 {
	var xs []float64
	for _, n := range []float64{p.MinValue, p.MaxValue} {
		if n != 0 {
			xs = append(xs, n)
		}
	}
	if len(xs) == 2 && xs[0] == xs[1] {
		return xs[:1]
	}
	return xs
}

// closeTo: equal within 1% (rounding), or the live side doesn't state it (0).
func closeTo(ours, live float64) bool {
	return live == 0 || (ours != 0 && math.Abs(ours-live) <= math.Max(1, math.Abs(live)*0.01))
}

var (
	genderMarker = regexp.MustCompile(`(?i)\(\s*(?:[mwfdxi]\s*/\s*){1,3}[mwfdxi]\s*\)|\(\s*all genders\s*\)`)
	notWordChar  = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	stripMarks   = transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.M)))
)

// NormTitle is a title as compared: case, accents, punctuation, spacing and a
// gender marker ("(m/f/d)", German law) don't count.
func NormTitle(s string) string {
	s = genderMarker.ReplaceAllString(s, " ")
	if t, _, err := transform.String(stripMarks, s); err == nil {
		s = t
	}
	s = strings.ReplaceAll(strings.ToLower(s), "&amp;", "&")
	return strings.TrimSpace(notWordChar.ReplaceAllString(s, " "))
}

var isoCountry = regexp.MustCompile(`^[A-Z]{2}$`)

// CountriesOf are the ISO countries of a job's places, as stored or as a source gives them.
func CountriesOf(places []job.Place) []string {
	var out []string
	for _, p := range places {
		if p.AddressCountry == "" {
			continue
		}
		c := text.CountryCode(p.AddressCountry)
		if c == "" {
			c = p.AddressCountry
		}
		if isoCountry.MatchString(c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}
