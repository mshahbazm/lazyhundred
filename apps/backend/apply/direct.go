package apply

import (
	_ "embed"
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"app/profile"
)

// The extension and the API recognize the same short requests in all UI languages.
// Only complete requests are answered. A keyword alone must not turn an unrelated
// question, e.g. "How did you find us on LinkedIn?", into a profile field.
//
//go:embed profile-fields.json
var fieldDictionary []byte

type words map[string]bool

func (w *words) UnmarshalJSON(data []byte) error {
	var list string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*w = words{}
	for _, word := range strings.Fields(list) {
		(*w)[word] = true
	}
	return nil
}

var direct struct {
	LinkedinWords, PayWords, WantedWords, NeutralWords, BareWords words
	HourWords, MonthWords, YearWords                              words
	CurrencyAliases                                               map[string]string
}

func init() {
	if err := json.Unmarshal(fieldDictionary, &direct); err != nil {
		panic(err)
	}
}

var (
	spellings    = strings.NewReplacer("ł", "l", "ß", "ss", "€", " eur ", "£", " gbp ")
	usDollars    = regexp.MustCompile("\\bus\\$")
	reais        = regexp.MustCompile("\\br\\$")
	parAn        = regexp.MustCompile("\\bpar\\s+an\\b")
	fieldWords   = regexp.MustCompile("[a-z]+")
	currencyCode = regexp.MustCompile("^[a-z]{3}$")
)

func linkedInURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if (host != "linkedin.com" && !strings.HasSuffix(host, ".linkedin.com")) ||
		len(parts) < 2 || (parts[0] != "in" && parts[0] != "pub") || parts[1] == "" || strings.ContainsAny(raw, " \n\r\t") {
		return ""
	}
	return raw
}

// DirectValue returns (value, true) for a LinkedIn or pay question. An empty
// value with true means leave this one to the person, never ask AI to guess.
func DirectValue(q Question, p *profile.Profile) (string, bool) {
	label := q.Label
	if q.Description != nil {
		label += " " + *q.Description
	}
	s := spellings.Replace(strings.ToLower(norm.NFD.String(label)))
	s = usDollars.ReplaceAllString(s, " usd ")
	s = reais.ReplaceAllString(s, " brl ")
	s = parAn.ReplaceAllString(s, "annuel")
	unsafe := q.Demographic || IsDemographic(label)
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if unicode.IsNumber(r) || unicode.Is(unicode.Sc, r) || (r > 127 && unicode.IsLetter(r)) {
			unsafe = true
		}
		return r
	}, s)
	tokens := fieldWords.FindAllString(s, -1)
	var link, pay, rate, want, neutral, hour, month, year bool
	for _, word := range tokens {
		link = link || word == "linkedin"
		rate = rate || word == "rate"
		pay = pay || (word != "rate" && direct.PayWords[word])
		want = want || direct.WantedWords[word]
		hour = hour || direct.HourWords[word]
		month = month || direct.MonthWords[word]
		year = year || direct.YearWords[word]
	}
	if !link && !pay && !(rate && (hour || month || year || want)) {
		return "", false
	}
	if unsafe || p == nil || len(q.Options) > 0 {
		return "", true
	}
	text := q.Type == "" || q.Type == "text" || q.Type == "textarea"
	var value string
	if link {
		if !text && q.Type != "url" {
			return "", true
		}
		for _, word := range tokens {
			if !direct.LinkedinWords[word] {
				return "", true
			}
		}
		value = linkedInURL(p.Links.LinkedIn)
	} else {
		ccy := strings.ToLower(strings.TrimSpace(p.Facts.SalaryCurrency))
		if (!text && q.Type != "number") || !currencyCode.MatchString(ccy) {
			return "", true
		}
		for _, word := range tokens {
			switch {
			case direct.HourWords[word], direct.MonthWords[word], direct.YearWords[word],
				direct.PayWords[word], direct.WantedWords[word], direct.BareWords[word],
				word == ccy, direct.CurrencyAliases[word] == ccy:
			case direct.NeutralWords[word]:
				neutral = true
			default:
				// Other currencies, current/previous pay, gross/net, ranges,
				// and unfamiliar instructions all need the person's input.
				return "", true
			}
		}
		if !want && neutral {
			return "", true
		}
		// Never assume a working schedule or mix two requested periods.
		var amount *float64
		switch {
		case hour && !month && !year:
			amount = p.Facts.SalaryHourly
		case !hour && month != year:
			amount = p.Facts.SalaryMonthly
		}
		if amount == nil || *amount <= 0 || math.IsNaN(*amount) || math.IsInf(*amount, 0) {
			return "", true
		}
		v := *amount
		if year {
			v = math.Round(v*1200) / 100
			if v <= 0 || math.IsInf(v, 0) {
				return "", true
			}
		}
		value = strconv.FormatFloat(v, 'f', -1, 64)
	}
	if q.MaxLength != nil && len([]rune(value)) > *q.MaxLength {
		return "", true
	}
	return value, true
}

// IsDirect keeps sensitive facts out of the generic answer and rewrite paths.
func IsDirect(q Question) bool {
	_, direct := DirectValue(q, nil)
	return direct
}
