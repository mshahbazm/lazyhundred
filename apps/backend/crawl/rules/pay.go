package rules

// Pay, one way for every source and rule: the currency as an ISO 4217 code,
// the unit as a schema.org unitText, the range in order, and figures no job
// pays dropped. Every job's pay runs through CleanSalary (normalize, and
// SalaryFrom for pay read from text).
//
// Unknown stays empty, never a guess: a currency that isn't ISO, a unit
// nobody wrote (except a yearly-sized figure, below), a figure out of bounds.

import (
	"math"
	"regexp"
	"strings"

	"github.com/dlclark/regexp2"

	"app/crawl/job"
	"app/crawl/text"
)

var unitWords = map[string]job.SalaryUnit{
	"hour": job.Hour, "hours": job.Hour, "hourly": job.Hour,
	"day": job.Day, "days": job.Day, "daily": job.Day,
	"week": job.Week, "weeks": job.Week, "weekly": job.Week,
	"month": job.Month, "months": job.Month, "monthly": job.Month,
	"year": job.Year, "years": job.Year, "yearly": job.Year, "annual": job.Year, "annually": job.Year, "annum": job.Year,
}

// Short forms only count written alone ("$20/h"): in a label they are other words ("St. Louis, MO").
var unitAbbreviations = map[string]job.SalaryUnit{"h": job.Hour, "hr": job.Hour, "hrs": job.Hour, "wk": job.Week, "mo": job.Month, "yr": job.Year}

// A unit word that is a pay period, not a length ("12-month fixed term", "2 years": a noun
// after a count; "2025 Hourly Pay" keeps its unit) or a different period ("semi-monthly",
// "bi-weekly": twice a month, every two weeks).
var periodWord = regexp2.MustCompile(
	`(?<!\b(?:semi|bi)[\s-]*)\b(?:(?<!\d[\s-]*)(hour|hours|day|days|week|weeks|month|months|year|years)|(hourly|daily|weekly|monthly|yearly|annual|annually|annum))\b`,
	regexp2.ECMAScript)

var onePeriod = regexp.MustCompile(`^1 (\w+)$`)

// UnitOf is the pay unit a label names, in any site's spelling: "YEAR", "1 YEAR",
// "per-year-salary", "per-hour-wage", "Annual Pay Range", "hourly", "hr".
// Empty when it names none ("one-time", "Salary Range", "Semi-monthly").
func UnitOf(label string) job.SalaryUnit {
	l := strings.ToLower(strings.TrimSpace(label))
	if l == "" {
		return ""
	}
	if u, ok := unitAbbreviations[l]; ok {
		return u
	}
	// "1 YEAR" (Ashby) is one period, written with its count.
	if m := onePeriod.FindStringSubmatch(l); m != nil {
		return unitWords[m[1]]
	}
	m, _ := periodWord.FindStringMatch(l)
	if m == nil {
		return ""
	}
	word := m.GroupByNumber(1).String()
	if word == "" {
		word = m.GroupByNumber(2).String()
	}
	return unitWords[word]
}

var threeLetters = regexp.MustCompile(`^[A-Z]{3}$`)

// CurrencyOf is an ISO 4217 code in upper case ("usd" → USD), or "" for anything else ("$", "US Dollar", "XYZ").
func CurrencyOf(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if !threeLetters.MatchString(c) || !text.IsCurrency(c) {
		return ""
	}
	return c
}

// Countries whose own money is the US dollar: where a bare "$" means USD.
var usdCountries = set("US PR GU VI AS MP UM EC SV PA TL FM MH PW BQ TC VG IO")

// DollarIn says what a bare "$" is in a job in these countries (ISO codes): USD when every one uses it, else "".
func DollarIn(countries []string) string {
	if len(countries) == 0 {
		return ""
	}
	for _, c := range countries {
		if !usdCountries[c] {
			return ""
		}
	}
	return "USD"
}

// Roughly how many of each currency a US dollar buys (late 2025). Only for the
// bounds below, whose margins are wide, so a rough figure is enough. A
// currency not here gets no bounds.
var perUSD = map[string]float64{
	"USD": 1, "EUR": 0.92, "GBP": 0.79, "CHF": 0.88, "CAD": 1.38, "AUD": 1.53, "NZD": 1.7, "SGD": 1.34, "HKD": 7.8, "JPY": 150,
	"CNY": 7.2, "TWD": 32, "KRW": 1380, "INR": 85, "PKR": 280, "BDT": 120, "LKR": 300, "NPR": 135, "PHP": 57, "IDR": 16_000,
	"MYR": 4.5, "THB": 35, "VND": 25_000, "AED": 3.67, "SAR": 3.75, "QAR": 3.64, "KWD": 0.31, "BHD": 0.38, "OMR": 0.38,
	"ILS": 3.7, "EGP": 49, "TRY": 34, "ZAR": 18, "NGN": 1500, "KES": 130, "GHS": 15, "MAD": 10, "SEK": 10.5, "NOK": 10.8,
	"DKK": 6.9, "ISK": 138, "PLN": 4, "CZK": 23, "HUF": 360, "RON": 4.6, "BGN": 1.8, "RSD": 108, "UAH": 41, "MXN": 18,
	"BRL": 5.5, "ARS": 1000, "CLP": 950, "COP": 4000, "PEN": 3.7, "UYU": 40, "CRC": 510, "DOP": 60, "GTQ": 7.7,
}

// What one unit of pay can be, in US dollars, with a wide margin: below is a
// typo or a placeholder ("1"), above is a yearly figure under another unit or
// a total, not pay. Outside them the pay is unknown.
var boundsUSD = map[job.SalaryUnit][2]float64{
	job.Hour:  {0.25, 1_000}, // PKR 250 an hour is pay in Pakistan
	job.Day:   {2, 4_000},
	job.Week:  {10, 15_000},
	job.Month: {40, 40_000}, // above, a yearly figure under the wrong unit
	job.Year:  {500, 1_000_000},
}

// No unit written: a figure this big is yearly (no month or week pays it). In US dollars when the rate is known.
const (
	yearlyFrom    = 20_000
	yearlyFromUSD = 10_000
	// The highest a range's top can be over its bottom: "$15 – $150,000" is two figures, not one range.
	maxSpread = 10
)

func inUSD(n float64, currency string) (float64, bool) {
	rate, ok := perUSD[currency]
	if !ok {
		return 0, false
	}
	return n / rate, true
}

func yearlySized(top float64, currency string) bool {
	usd, known := inUSD(top, currency)
	return top >= yearlyFrom && (!known || usd >= yearlyFromUSD)
}

func inBounds(n float64, unit job.SalaryUnit, currency string) bool {
	usd, known := inUSD(n, currency)
	if !known {
		return true
	}
	b := boundsUSD[unit]
	return usd >= b[0] && usd <= b[1]
}

// CleanSalary puts pay in our one form: an ISO currency or none, min ≤ max (a
// single figure is MinValue; "up to" is MaxValue alone), no max equal to min,
// a unit, or YEAR for a yearly-sized figure with none; another range with no
// unit keeps it unknown, and a lone figure with none is dropped. A figure out
// of bounds for its unit (with none: for every unit), or a range too wide to
// be one, makes the whole salary unknown (nil). Safe to run twice.
func CleanSalary(s *job.Salary) *job.Salary {
	if s == nil {
		return nil
	}
	ok := func(n float64) float64 {
		if n > 0 && !math.IsInf(n, 0) && !math.IsNaN(n) {
			return n
		}
		return 0
	}
	lo, hi := ok(s.MinValue), ok(s.MaxValue)
	if lo == 0 && hi == 0 {
		return nil
	}
	if lo != 0 && hi != 0 && lo > hi {
		lo, hi = hi, lo
	}
	if hi == lo {
		hi = 0
	}
	if lo != 0 && hi != 0 && hi > lo*maxSpread {
		return nil
	}
	currency := CurrencyOf(s.Currency)
	top := hi
	if top == 0 {
		top = lo
	}
	unit := s.UnitText
	if unit == "" && yearlySized(top, currency) {
		unit = job.Year
	}
	fits := func(u job.SalaryUnit) bool {
		return (lo == 0 || inBounds(lo, u, currency)) && (hi == 0 || inBounds(hi, u, currency))
	}
	// With a unit, it must fit it. Without one (and not yearly-sized), a range is kept with its unit
	// unknown if some unit fits it; a lone figure ("$1") could be any period, so it is dropped.
	if unit != "" {
		if !fits(unit) {
			return nil
		}
	} else {
		if hi == 0 {
			return nil
		}
		any := false
		for _, u := range job.SalaryUnits {
			any = any || fits(u)
		}
		if !any {
			return nil
		}
	}
	return &job.Salary{Currency: currency, MinValue: lo, MaxValue: hi, UnitText: unit}
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}
