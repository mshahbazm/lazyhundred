package rules

import (
	"strconv"
	"strings"

	"app/crawl/job"
	"app/crawl/text"
)

// A dollar marked with its country or code ("CA$", "AUD$", "R$"); a bare "$" is settled by where the job is (SalaryFrom).
var markedDollars = map[string]string{
	"US": "USD", "USD": "USD", "CA": "CAD", "CAD": "CAD", "C": "CAD", "AU": "AUD", "AUD": "AUD", "A": "AUD", "NZ": "NZD", "NZD": "NZD",
	"HK": "HKD", "HKD": "HKD", "SG": "SGD", "SGD": "SGD", "S": "SGD", "MX": "MXN", "MXN": "MXN", "AR": "ARS", "R": "BRL",
}

// The marks, longest first, so "AUD$" isn't read as "A" + "UD".
const dollarMarks = `USD|CAD|AUD|NZD|HKD|SGD|MXN|US|CA|AU|NZ|HK|SG|MX|AR|C|A|S|R`

var symbols = map[string]string{"€": "EUR", "£": "GBP", "₱": "PHP", "₹": "INR"}

// Codes in capitals only: "php" is a language, "eur" a typo.
const codes = `USD|EUR|GBP|PHP|CAD|AUD|NZD|SGD|HKD|INR|PKR|MXN|BRL|CHF|ZAR|AED`

// anyCase writes words (no regex escapes) to match in any case: "per Hour", "Monthly".
func anyCase(words string) string {
	var b strings.Builder
	for _, c := range words {
		if c >= 'a' && c <= 'z' {
			b.WriteString("[" + string(c) + strings.ToUpper(string(c)) + "]")
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

var (
	// Not inside a word: "CA$" but not "ACA$"; "CI$" (no dollar we can name) is no match at all.
	cur = `((?<![A-Za-z])(?:` + dollarMarks + `)?\$|[€£₱₹]|(?:` + codes + `)(?![A-Za-z]))`
	// Pence after thousands ("£29,741.40", "€2.500,50") are part of the figure: cut there, "£29,741.40 – £32,000" isn't a range.
	amt      = `(\d{1,3}(?:[,.]\d{3})+(?:[.,]\d{1,2}(?!\d))?|\d+(?:\.\d{1,2})?)\s*([kK])?`
	unitPart = `(?:\s*(?:\/|` + anyCase("per|an?|each") + `)\s*(` + anyCase("hour|hr|h|day|week|wk|month|mo|year|yr|annum|annually") + `)\b|\s*\b(` + anyCase("hourly|daily|weekly|monthly|yearly|annually") + `)\b)?`
	salaryRe = js(cur+`\s*`+amt+`(?:\s*(?:-|–|—|`+anyCase("to")+`)\s*`+cur+`?\s*`+amt+`)?\s*`+cur+`?`+unitPart, "")

	// A US posting without a place: its benefits and legal lines say so.
	usContext  = js(`\b(401\(?k\)?|W-?2|EEOC?|U\.S\.|United States|USA)(?![\w.])`, "")
	codeBefore = re(`\b(`+codes+`)\s*$`, "")
	upTo       = re(`\bup to\s*$`, "i")
	grouped    = re(`^(\d{1,3}(?:[,.]\d{3})+)(?:[.,](\d{1,2}))?$`, "")

	// Money that isn't pay, named straight after the figure: "$2,000,000 seed funding", "$50,000 relocation",
	// "$50,000 Company Funded Life Policy", "$1.5M in revenue". Not "$90,000 plus bonus" or
	// "$80,000 and bonus": that is pay with a bonus on top.
	notPayAfter = re(`^\s*(?:in\s+)?(?:seed|series [a-e]\b|funding|raised?\b|raising|investment|valuation|bonus|signing|relocation|revenue|arr\b|sales|budget|grant|company[- ]?(?:paid|funded)|life\b|insurance|polic(?:y|ies)\b|coverage)`, "i")
)

func amount(digits, k string) float64 {
	// "1,200" / "1.200" are thousands separators; "7.50" is a decimal; "29,741.40" / "2.500,50" are both.
	var n float64
	if g := grouped.FindStringSubmatch(digits); g != nil {
		frac := g[2]
		if frac == "" {
			frac = "0"
		}
		n, _ = strconv.ParseFloat(strings.NewReplacer(",", "", ".", "").Replace(g[1])+"."+frac, 64)
	} else {
		n, _ = strconv.ParseFloat(digits, 64)
	}
	if k != "" {
		return n * 1000
	}
	return n
}

// currencyIn is the currency a figure is written in: its code or symbol, else a bare "$" by where the job is.
func currencyIn(written []string, before, full string, countries []string) string {
	// A code or a marked dollar anywhere in the figure wins over a bare "$" ("$60,000 USD").
	for _, token := range written {
		if token == "" || token == "$" {
			continue
		}
		if strings.HasSuffix(token, "$") {
			return markedDollars[strings.TrimSuffix(token, "$")]
		}
		if c, ok := symbols[token]; ok {
			return c
		}
		return CurrencyOf(token)
	}
	// A code just before: "CAD $50".
	if m := codeBefore.FindStringSubmatch(before); m != nil {
		return m[1]
	}
	var known []string
	for _, c := range countries {
		if c == "" {
			continue
		}
		if code := text.CountryCode(c); code != "" {
			known = append(known, code)
		}
	}
	if len(known) > 0 {
		return DollarIn(known)
	}
	if usContext.MatchString(full) {
		return "USD"
	}
	return ""
}

// SalaryFrom is the pay in the text: the first figure or range that passes
// CleanSalary, preferring one with a written unit or a range over a lone
// yearly-sized figure ("$2,000,000 raised … $40-$50 per hour" is $40–50 an
// hour). A figure named as funding, a bonus, relocation or revenue is skipped.
// countries are where the job is (ISO codes or names): "$" is shared by many
// currencies, so a bare one is USD only for a job in a dollar country, or,
// with no place at all, in a US-style text; otherwise unknown.
func SalaryFrom(s string, countries []string) *job.Salary {
	var lone *job.Salary
	rs := []rune(s)
	for _, m := range salaryRe.all(rs) {
		g := groupsOf(m)
		cur1, a1, k1, cur2, a2, k2, cur3, per, unitWord := g[1], g[2], g[3], g[4], g[5], g[6], g[7], g[8], g[9]
		end := m.Index + m.Length
		if notPayAfter.MatchString(string(rs[end:unitsForward(rs, end, 40)])) {
			continue
		}
		before := string(rs[unitsBack(rs, m.Index, 8):m.Index])
		k := k1 // "$50-60k" = 50k–60k
		if k == "" && a2 != "" && k2 != "" {
			k = k2
		}
		min := amount(a1, k)
		var max float64
		if a2 != "" {
			max = amount(a2, k2)
		}
		unitWritten := per
		if unitWritten == "" {
			unitWritten = unitWord
		}
		unit := UnitOf(unitWritten)
		pay := CleanSalary(&job.Salary{Currency: currencyIn([]string{cur1, cur2, cur3}, before, s, countries), MinValue: min, MaxValue: max, UnitText: unit})
		if pay == nil || pay.UnitText == "" {
			continue // in text, a figure with no unit and not yearly-sized isn't safe to read
		}
		// "Up to $20" is a ceiling, not a floor.
		if upTo.MatchString(before) && pay.MaxValue == 0 {
			pay = &job.Salary{Currency: pay.Currency, MaxValue: pay.MinValue, UnitText: pay.UnitText}
		}
		if unit != "" || a2 != "" {
			return pay
		}
		if lone == nil {
			lone = pay
		}
	}
	return lone
}

var (
	perWeek    = re(`(\d{1,2})(?:\s*(?:-|–|to)\s*(\d{1,2}))?\+?\s*(?:hours|hrs)\s*(?:\/|per|a|each)\s*week`, "i")
	zoneHours  = js(`\b(U\.?S\.?|EST|EDT|PST|PDT|CST|CDT|MST|ET|PT|CT|Eastern|Pacific|Central|Mountain|UK|GMT|CET|AEST|Australian)(?![A-Za-z])\s*(?:standard\s*)?(?:business\s*|working\s*|office\s*)?(?:hours|time\s*zones?|time|timezone|shift)`, "i")
	nightShift = re(`\bnight shift|graveyard shift\b`, "i")
)

// HoursFrom is the hours the text states ("40 hours/week, EST hours, night shift"), or "".
func HoursFrom(text string) string {
	var parts []string
	if m := perWeek.FindStringSubmatch(text); m != nil {
		h := m[1]
		if m[2] != "" {
			h += "–" + m[2]
		}
		parts = append(parts, h+" hours/week")
	}
	if m := zoneHours.submatch(text); m != nil {
		parts = append(parts, strings.ToUpper(strings.ReplaceAll(m[1], ".", ""))+" hours")
	}
	if nightShift.MatchString(text) {
		parts = append(parts, "night shift")
	}
	return strings.Join(parts, ", ")
}
