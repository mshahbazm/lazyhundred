package text

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// intl.json is what a JavaScript runtime's Intl data knows: every region name
// in English and the languages job posts in our markets are written in
// (de fr es it nl pl pt), as countryKey → ISO code, and the ISO 4217 codes.
// Regenerate it only from Intl.DisplayNames / Intl.supportedValuesOf.
//
//go:embed intl.json
var intlJSON []byte

// Names the runtime spells differently ("China mainland", "Czechia", "Türkiye") or not at all (official and old names).
var countryAliases = map[string]string{
	"usa": "US", "u.s.": "US", "u.s.a.": "US", "united states of america": "US",
	"uk": "GB", "u.k.": "GB", "england": "GB", "scotland": "GB", "wales": "GB", "northern ireland": "GB", "great britain": "GB",
	"china": "CN", "mainland china": "CN", "prc": "CN", "people's republic of china": "CN",
	"hong kong": "HK", "hong kong sar": "HK", "macau": "MO", "macau sar": "MO", "macao sar": "MO",
	"taiwan": "TW", "taiwan, province of china": "TW",
	"czech republic": "CZ", "slovak republic": "SK", "turkey": "TR", "turkiye": "TR",
	"macedonia": "MK", "republic of macedonia": "MK", "republic of north macedonia": "MK",
	"myanmar": "MM", "burma": "MM", "uae": "AE", "u.a.e.": "AE", "ksa": "SA", "kingdom of saudi arabia": "SA",
	"south korea": "KR", "korea": "KR", "republic of korea": "KR", "korea, republic of": "KR", "korea (south)": "KR",
	"russia": "RU", "russian federation": "RU", "vietnam": "VN", "viet nam": "VN", "ivory coast": "CI",
	"holland": "NL", "palestine": "PS", "state of palestine": "PS", "republic of ireland": "IE",
	"democratic republic of the congo": "CD", "dr congo": "CD", "drc": "CD", "republic of the congo": "CG",
	"lao": "LA", "lao pdr": "LA", "lao people's democratic republic": "LA", "swaziland": "SZ", "east timor": "TL",
	"brunei darussalam": "BN", "iran, islamic republic of": "IR", "syrian arab republic": "SY",
	"republic of moldova": "MD", "moldova, republic of": "MD", "united republic of tanzania": "TZ", "tanzania, united republic of": "TZ",
	"bolivia, plurinational state of": "BO", "venezuela, bolivarian republic of": "VE", "us virgin islands": "VI",
}

var (
	intlOnce   sync.Once
	countries  map[string]string
	codes      map[string]bool
	currencies map[string]bool
)

func loadIntl() {
	var data struct {
		Names      [][2]string `json:"names"`
		Currencies []string    `json:"currencies"`
	}
	if err := json.Unmarshal(intlJSON, &data); err != nil {
		panic("text: intl.json: " + err.Error())
	}
	countries = map[string]string{}
	for name, code := range countryAliases {
		countries[countryKey(name)] = code
	}
	for _, nc := range data.Names {
		if _, ok := countries[nc[0]]; !ok {
			countries[nc[0]] = nc[1]
		}
	}
	codes = map[string]bool{}
	for _, c := range countries {
		codes[c] = true
	}
	currencies = map[string]bool{}
	for _, c := range data.Currencies {
		currencies[c] = true
	}
}

var (
	notLetterOrDigit = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	twoLetters       = regexp.MustCompile(`^[a-z]{2}$`)
)

// StripAccents removes combining marks after canonical decomposition ("München" → "Munchen").
func StripAccents(s string) string {
	out, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC), s)
	if err != nil {
		return s
	}
	return out
}

// countryKey is the spelling country names are matched in: lower case, no accents, "&" as "and", no "the", no punctuation.
func countryKey(name string) string {
	k := strings.ToLower(StripAccents(name))
	k = strings.ReplaceAll(k, "&", " and ")
	k = strings.TrimSpace(notLetterOrDigit.ReplaceAllString(k, " "))
	return strings.TrimPrefix(k, "the ")
}

// CountryCode turns a country as a site writes it ("Thailand", "USA", "us",
// "UK", "Deutschland") into its ISO 3166-1 alpha-2 code, or "" when it isn't one.
func CountryCode(name string) string {
	intlOnce.Do(loadIntl)
	n := strings.ToLower(strings.TrimSpace(name))
	if twoLetters.MatchString(n) {
		code := strings.ToUpper(n)
		if n == "uk" {
			code = "GB"
		}
		if codes[code] {
			return code
		}
		return ""
	}
	return countries[countryKey(n)]
}

// IsCurrency says whether code is an ISO 4217 code (upper case).
func IsCurrency(code string) bool {
	intlOnce.Do(loadIntl)
	return currencies[code]
}
