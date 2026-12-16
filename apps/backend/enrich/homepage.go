package enrich

// What a company's homepage says about it, read from the HTML only (no
// scripts run): its schema.org Organization JSON-LD (name, description, logo,
// founding date, headcount, address, sameAs profiles), the meta description,
// a logo, the site's icons and the links to its own profiles elsewhere. Only
// what the page states: anything unreadable is left out, never guessed.
//
// Lengths are counted as JavaScript counts them (UTF-16 units), so cuts land
// where the TypeScript enricher's did.

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dlclark/regexp2"

	"app/company"
	"app/crawl/text"
)

// HomepageFacts is what one homepage says.
type HomepageFacts struct {
	// Name is the company's own name for itself: its Organization's name, else og:site_name / application-name.
	Name        string `json:"name,omitzero"`
	Description string `json:"description,omitzero"`
	Logo        string `json:"logo,omitzero"`
	// Icons are the site's icons, best first, ending with /favicon.ico at its
	// root: a fallback logo, unconfirmed (favicon.go fetches one to check it's a real image).
	Icons         []string         `json:"icons"`
	Links         company.Links    `json:"links"`
	FoundedYear   int              `json:"foundedYear,omitzero"`
	EmployeeCount int              `json:"employeeCount,omitzero"`
	Address       *company.Address `json:"address,omitzero"`
}

const (
	// maxDescription: longer is cut at a sentence.
	maxDescription = 500
	// minDescription: shorter is a tagline or boilerplate, not a description.
	minDescription = 40
	maxDepth       = 4
	maxURL         = 500
)

// orgTypes are the schema.org types that describe the company itself (Organization and its usual subtypes).
var orgTypes = regexp.MustCompile(`^(Organization|Corporation|LocalBusiness|OnlineBusiness|OnlineStore|ProfessionalService|NGO|EducationalOrganization|MedicalOrganization|NewsMediaOrganization|GovernmentOrganization|SportsOrganization|Airline|Store|FinancialService|InsuranceAgency|EmploymentAgency|LegalService|AccountingService|RealEstateAgent|TravelAgency|AutomotiveBusiness|HealthAndBeautyBusiness|FoodEstablishment|LodgingBusiness|Hospital|Restaurant|SoftwareCompany)$`)

type ld = map[string]any

// ReadHomepage is everything the homepage at pageURL (the URL it was read
// from) says about the company on domain.
func ReadHomepage(html, pageURL, domain string) HomepageFacts {
	org := organizationLD(html, domain)
	meta := metaTags(html)
	description := cleanDescription(ldText(org["description"]))
	if description == "" {
		description = cleanDescription(meta["description"])
	}
	if description == "" {
		description = cleanDescription(meta["og:description"])
	}
	logo := imageURL(org["logo"], pageURL)
	if logo == "" {
		logo = imageURL(appleTouchIcon(html), pageURL)
	}
	if logo == "" {
		// A social card is a banner, not a logo, unless it says it is one.
		if u := imageURL(meta["og:image"], pageURL); u != "" && strings.Contains(strings.ToLower(u), "logo") {
			logo = u
		}
	}
	var linked []string
	for _, v := range list(org["sameAs"]) {
		if s, ok := v.(string); ok {
			linked = append(linked, s)
		}
	}
	linked = append(linked, anchors(html, pageURL)...)
	name := companyName(ldText(org["name"]))
	if name == "" {
		name = companyName(meta["og:site_name"])
	}
	if name == "" {
		name = companyName(meta["application-name"])
	}
	return HomepageFacts{
		Name:          name,
		Description:   description,
		Logo:          logo,
		Icons:         siteIcons(html, pageURL),
		Links:         profileLinks(linked),
		FoundedYear:   foundedYear(org["foundingDate"]),
		EmployeeCount: employees(org["numberOfEmployees"]),
		Address:       address(org["address"]),
	}
}

var notAName = regexp.MustCompile(`(?i)^(https?://|www\.)|\.[a-z]{2,}/|[<>{}]`)

// companyName is a name as a page states it: one line, a sensible length, not an address.
func companyName(raw string) string {
	if raw == "" {
		return ""
	}
	name := collapse(text.DecodeEntities(raw))
	if n := jsLen(name); n < 2 || n > 80 || notAName.MatchString(name) {
		return ""
	}
	return name
}

// ── schema.org Organization ──────────────────────────────────────────────────

var ldScript = regexp.MustCompile(`(?i)<script\b[^>]*type=["']?application/ld\+json["']?[^>]*>([\s\S]*?)</script>`)

// organizationLD is the page's Organization: the one whose url or @id is on
// this domain, else the only one (a page describing several organizations,
// none of them on this domain, says nothing sure about this company). nil when none.
func organizationLD(html, domain string) ld {
	var found []ld
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if depth > maxDepth || v == nil {
			return
		}
		if arr, ok := v.([]any); ok {
			for _, x := range arr {
				walk(x, depth+1)
			}
			return
		}
		o, ok := v.(map[string]any)
		if !ok {
			return
		}
		for _, t := range list(o["@type"]) {
			if s, ok := t.(string); ok && orgTypes.MatchString(s) {
				found = append(found, o)
				break
			}
		}
		if g, ok := o["@graph"]; ok && truthy(g) {
			walk(g, depth+1)
		}
		// A WebSite or WebPage names its publisher / owner.
		for _, k := range []string{"publisher", "author", "about", "provider", "mainEntity"} {
			if x, ok := o[k]; ok && truthy(x) {
				walk(x, depth+1)
			}
		}
	}
	for _, m := range ldScript.FindAllStringSubmatch(html, -1) {
		var v any
		if json.Unmarshal([]byte(m[1]), &v) == nil {
			walk(v, 0)
		}
	}
	onDomain := func(u any) bool {
		s, ok := u.(string)
		if !ok {
			return false
		}
		p, err := url.Parse(strings.TrimSpace(s))
		if err != nil || p.Scheme == "" {
			return false
		}
		host := strings.ToLower(p.Hostname())
		return host == domain || strings.HasSuffix(host, "."+domain)
	}
	// An @id-only reference ({"@id": "#org"}) has nothing to read: prefer a full one.
	var full []ld
	for _, o := range found {
		for k := range o {
			if !strings.HasPrefix(k, "@") {
				full = append(full, o)
				break
			}
		}
	}
	for _, o := range full {
		if onDomain(o["url"]) || onDomain(o["@id"]) {
			return o
		}
	}
	if len(full) == 1 {
		return full[0]
	}
	return nil
}

var leadingYear = regexp.MustCompile(`^\s*(\d{4})\b`)

func foundedYear(v any) int {
	var s string
	if n, ok := v.(float64); ok {
		s = strconv.FormatFloat(n, 'f', -1, 64)
	} else {
		s = text.Str(v)
	}
	m := leadingYear.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	year, _ := strconv.Atoi(m[1])
	if year >= 1600 && year <= time.Now().UTC().Year() {
		return year
	}
	return 0
}

// employees reads numberOfEmployees: a number, or a QuantitativeValue (value,
// else the middle of min–max).
func employees(v any) int {
	var n float64
	if o := obj(v); o != nil {
		n = text.Num(o["value"])
		if n == 0 {
			a, b := text.Num(o["minValue"]), text.Num(o["maxValue"])
			switch {
			case a != 0 && b != 0:
				n = (a + b) / 2
			case a != 0:
				n = a
			default:
				n = b
			}
		}
	} else {
		n = text.Num(v)
	}
	if n != 0 && n < 5_000_000 {
		return int(math.Floor(n + 0.5)) // as JavaScript's Math.round
	}
	return 0
}

func address(v any) *company.Address {
	items := list(v)
	if len(items) == 0 {
		return nil
	}
	a := obj(items[0])
	if a == nil {
		return nil
	}
	country := ldText(a["addressCountry"])
	if c := obj(a["addressCountry"]); c != nil {
		country = ldText(c["name"])
	}
	out := company.Address{}
	put := func(dst *string, value string) {
		if value != "" && jsLen(value) <= 120 {
			*dst = value
		}
	}
	put(&out.StreetAddress, ldText(a["streetAddress"]))
	put(&out.AddressLocality, ldText(a["addressLocality"]))
	put(&out.AddressRegion, ldText(a["addressRegion"]))
	put(&out.PostalCode, ldText(a["postalCode"]))
	if country != "" {
		put(&out.AddressCountry, text.CountryCode(country)) // a name or an ISO code
	}
	// A street alone doesn't say where; a city or country does.
	if out.AddressLocality == "" && out.AddressCountry == "" {
		return nil
	}
	return &out
}

// ── meta tags, icons, links ──────────────────────────────────────────────────

var (
	metaTag = regexp.MustCompile(`(?i)<meta\b[^>]*>`)
	linkTag = regexp.MustCompile(`(?i)<link\b[^>]*>`)
	aTag    = regexp.MustCompile(`(?i)<a\b[^>]*>`)
)

// metaTags is <meta name|property=… content=…>, by lower-cased name; the first of each wins.
func metaTags(html string) map[string]string {
	out := map[string]string{}
	for _, tag := range metaTag.FindAllString(html, -1) {
		name := attr(tag, "name")
		if name == "" {
			name = attr(tag, "property")
		}
		content := attr(tag, "content")
		if name == "" || content == "" {
			continue
		}
		if _, seen := out[strings.ToLower(name)]; !seen {
			out[strings.ToLower(name)] = content
		}
	}
	return out
}

var (
	appleRel  = regexp.MustCompile(`(?i)^apple-touch-icon(-precomposed)?$`)
	firstSize = regexp.MustCompile(`(\d+)x\d+`)
)

// appleTouchIcon is the largest apple-touch-icon: square, usually 180px, the site's own logo mark.
func appleTouchIcon(html string) any {
	best, bestSize := "", 0
	for _, tag := range linkTag.FindAllString(html, -1) {
		if !appleRel.MatchString(attr(tag, "rel")) {
			continue
		}
		href := attr(tag, "href")
		size := 180
		if m := firstSize.FindStringSubmatch(attr(tag, "sizes")); m != nil {
			size, _ = strconv.Atoi(m[1])
		}
		if href != "" && (best == "" || size > bestSize) {
			best, bestSize = href, size
		}
	}
	if best == "" {
		return nil
	}
	return best
}

// siteIcons is the site's icons as a logo of last resort, best first: <link
// rel="icon"> (and "shortcut icon") by kind (svg, then png and the rest, then
// ico) and then size (`sizes`, "any" = scalable), then Safari's one-colour
// mask-icon, then /favicon.ico at the page's root. Only those goodImageURL
// passes, each once.
func siteIcons(html, pageURL string) []string {
	type icon struct {
		url        string
		rank, size int
	}
	var found []icon
	for _, tag := range linkTag.FindAllString(html, -1) {
		rel := strings.Fields(strings.ToLower(attr(tag, "rel")))
		mask := contains(rel, "mask-icon")
		if !mask && !contains(rel, "icon") {
			continue
		}
		u := imageURL(attr(tag, "href"), pageURL)
		if u == "" {
			continue
		}
		kind := strings.ToLower(attr(tag, "type"))
		p, _ := url.Parse(u)
		path := strings.ToLower(p.EscapedPath())
		svg := strings.Contains(kind, "svg") || strings.HasSuffix(path, ".svg")
		ico := strings.Contains(kind, "icon") || strings.HasSuffix(path, ".ico")
		sizes := strings.ToLower(attr(tag, "sizes"))
		size := 0
		if sizes == "any" {
			size = 1024
		} else {
			for _, m := range firstSize.FindAllStringSubmatch(sizes, -1) {
				n, _ := strconv.Atoi(m[1])
				size = max(size, n)
			}
		}
		rank := 1
		switch {
		case mask:
			rank = 3
		case svg:
			rank = 0
		case ico:
			rank = 2
		}
		found = append(found, icon{u, rank, size})
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].rank != found[j].rank {
			return found[i].rank < found[j].rank
		}
		return found[i].size > found[j].size
	})
	out := []string{}
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, f := range found {
		add(f.url)
	}
	add(imageURL("/favicon.ico", pageURL))
	return out
}

// anchors is every link on the page, absolute.
func anchors(html, pageURL string) []string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var out []string
	for _, tag := range aTag.FindAllString(html, -1) {
		href := attr(tag, "href")
		if href == "" {
			continue
		}
		if ref, err := url.Parse(href); err == nil {
			out = append(out, base.ResolveReference(ref).String())
		}
	}
	return out
}

var attrRes = map[string]*regexp.Regexp{}

func init() {
	for _, name := range []string{"name", "property", "content", "rel", "href", "sizes", "type"} {
		attrRes[name] = regexp.MustCompile(`(?i)\b` + name + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	}
}

// attr is an attribute's decoded value in one tag, "" when absent or blank.
func attr(tag, name string) string {
	m := attrRes[name].FindStringSubmatchIndex(tag)
	if m == nil {
		return ""
	}
	for g := 1; g <= 3; g++ {
		if m[2*g] >= 0 {
			return text.Trim(text.DecodeEntities(tag[m[2*g]:m[2*g+1]]))
		}
	}
	return ""
}

// profileShape is each site's company-profile URL shape: host, and a path
// that names one account (not a share button, a post, a search, or the
// site's own pages).
type profileShape struct {
	site string
	host *regexp.Regexp
	path *regexp2.Regexp // lookaheads: regexp2, JavaScript syntax
}

func jsRe(pattern string, ignoreCase bool) *regexp2.Regexp {
	opts := regexp2.RegexOptions(regexp2.ECMAScript)
	if ignoreCase {
		opts |= regexp2.IgnoreCase
	}
	return regexp2.MustCompile(pattern, opts)
}

// profiles is in company.Links' site order: the first link per site wins.
var profiles = []profileShape{
	{"linkedin", regexp.MustCompile(`^([a-z]{2,3}\.)?linkedin\.com$`), jsRe(`^\/(company|school|showcase)\/[^/?#]+\/?$`, true)},
	{"x", regexp.MustCompile(`^(twitter|x)\.com$`), jsRe(`^\/(?!(intent|share|home|search|hashtag|i|login|signup|privacy|tos)\b)[A-Za-z0-9_]{1,15}\/?$`, false)},
	{"facebook", regexp.MustCompile(`^([a-z]{2,3}\.)?facebook\.com$`), jsRe(`^\/(?!(sharer|share|dialog|tr|plugins|login|policies|help)\b)[A-Za-z0-9.\-]{3,}\/?$|^\/profile\.php$`, true)},
	{"instagram", regexp.MustCompile(`^instagram\.com$`), jsRe(`^\/(?!(p|reel|explore|accounts)\b)[A-Za-z0-9._]{1,30}\/?$`, false)},
	{"youtube", regexp.MustCompile(`^youtube\.com$`), jsRe(`^\/(@[\w.-]+|c\/[\w.-]+|channel\/[\w-]+|user\/[\w.-]+)\/?$`, false)},
	{"tiktok", regexp.MustCompile(`^tiktok\.com$`), jsRe(`^\/@[\w.]+\/?$`, false)},
	{"github", regexp.MustCompile(`^github\.com$`), jsRe(`^\/(?!(features|about|pricing|login|join|sponsors|marketplace|orgs)\b)[A-Za-z0-9-]{1,39}\/?$`, false)},
	{"glassdoor", regexp.MustCompile(`^([a-z]{2,3}\.)?glassdoor\.[a-z.]+$`), jsRe(`^\/(Overview|Reviews|Jobs)\/[^?#]+\.htm$`, true)},
	{"crunchbase", regexp.MustCompile(`^crunchbase\.com$`), jsRe(`^\/organization\/[a-z0-9-]+\/?$`, true)},
}

var (
	linkedinTab  = regexp.MustCompile(`(?i)^(/(?:company|school|showcase)/[^/?#]+)/(?:about|admin|mycompany|life|jobs|posts|people|videos|insights)(?:/.*)?$`)
	linkedinHost = regexp.MustCompile(`^[a-z]{2,3}\.linkedin\.com$`)
	hostPrefix   = regexp.MustCompile(`^(www|m|mobile)\.`)
	facebookID   = regexp.MustCompile(`^\?id=\d+$`)
)

func matches(re *regexp2.Regexp, s string) bool {
	ok, _ := re.MatchString(s)
	return ok
}

// profileLinks is the first profile link per site, tidied (https, no query, no www).
func profileLinks(urls []string) company.Links {
	links := company.Links{}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}
		host := hostPrefix.ReplaceAllString(strings.ToLower(u.Hostname()), "")
		// A LinkedIn company page's own tabs ("/company/acme/about", "/company/123/admin/") are that page.
		path := u.EscapedPath()
		if profiles[0].host.MatchString(host) {
			path = linkedinTab.ReplaceAllString(path, "$1")
		}
		for _, shape := range profiles {
			if _, done := links[shape.site]; done || !shape.host.MatchString(host) || !matches(shape.path, path) {
				continue
			}
			// facebook.com/profile.php keeps its ?id=; every other profile is its path.
			query := ""
			if shape.site == "facebook" && path == "/profile.php" {
				if u.RawQuery != "" {
					query = "?" + u.RawQuery
				}
				if !facebookID.MatchString(query) {
					continue
				}
			}
			h := host
			if host == "linkedin.com" || linkedinHost.MatchString(host) {
				h = "www.linkedin.com"
			}
			href := "https://" + h + strings.TrimSuffix(path, "/") + query
			if jsLen(href) <= maxURL {
				links[shape.site] = href
			}
		}
	}
	return links
}

// ── values ───────────────────────────────────────────────────────────────────

func obj(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

// list is v as a list: [] for nothing, [v] for one value, v for an array.
func list(v any) []any {
	switch x := v.(type) {
	case nil:
		return nil
	case []any:
		return x
	default:
		return []any{x}
	}
}

// truthy is JavaScript's truthiness, for the JSON values a page holds.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	default:
		return true
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var anyTag = regexp.MustCompile(`<[^>]*>`)

// ldText is a JSON-LD value as plain text: tags out, entities decoded, one line; "" when not text.
func ldText(v any) string {
	s := text.Str(v)
	if s == "" {
		return ""
	}
	return collapse(text.DecodeEntities(anyTag.ReplaceAllString(s, " ")))
}

// collapse is s with every run of whitespace one space, trimmed (JavaScript's \s).
func collapse(s string) string {
	return strings.Join(strings.FieldsFunc(s, text.IsSpace), " ")
}

var boilerplate = regexp.MustCompile(`(?i)\b((we|this (site|website)) uses? cookies|cookie (policy|settings|consent)|(enable|requires?) javascript|javascript is (disabled|required)|lorem ipsum|just another wordpress site|coming soon|under construction|(domain|website) (is )?for sale)\b`)

// cleanDescription is a description worth keeping: long enough, not a cookie
// notice or template text, cut at a sentence. "" otherwise.
func cleanDescription(raw string) string {
	s := ldText(raw)
	if s == "" || jsLen(s) < minDescription || boilerplate.MatchString(s) {
		return ""
	}
	units := utf16.Encode([]rune(s))
	if len(units) <= maxDescription {
		return s
	}
	cut := units[:maxDescription]
	end := max(lastIndex(cut, ". "), lastIndex(cut, "! "), lastIndex(cut, "? "))
	if end > minDescription {
		return string(utf16.Decode(cut[:end+1]))
	}
	return string(utf16.Decode(cut[:max(0, lastIndex(cut, " "))])) + "…"
}

// lastIndex is JavaScript's lastIndexOf over UTF-16 units; -1 when absent.
func lastIndex(units []uint16, sub string) int {
	needle := utf16.Encode([]rune(sub))
	for i := len(units) - len(needle); i >= 0; i-- {
		match := true
		for k, u := range needle {
			if units[i+k] != u {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// jsLen is a string's length as JavaScript counts it (UTF-16 units).
func jsLen(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// imageURL is a JSON-LD logo (a URL or an ImageObject) or an href, as a usable image URL; "" otherwise.
func imageURL(v any, pageURL string) string {
	var raw string
	if s, ok := v.(string); ok {
		raw = s
	} else if o := obj(v); o != nil {
		raw = text.Str(o["url"])
		if raw == "" {
			raw = text.Str(o["contentUrl"])
		}
	}
	if raw == "" {
		return ""
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return goodImageURL(base.ResolveReference(ref).String())
}

// Hosts and paths that serve tracking pixels, not pictures.
var (
	tracking = regexp.MustCompile(`(?i)(^|\.)(facebook\.com|doubleclick\.net|google-analytics\.com|googletagmanager\.com|bat\.bing\.com|linkedin\.com/px|analytics\.|pixel\.|t\.co$)|/(pixel|spacer|blank|transparent|tracking|1x1)[^/]*\.(gif|png)$|/tr/?$`)
	onePixel = regexp.MustCompile(`[?&](w|width|h|height)=1(&|$)`)
	ipv4Host = regexp.MustCompile(`^\d+(\.\d+){3}$`)
)

// goodImageURL is an image URL we may show: https, a public-looking host, no
// credentials, not data: or a tracking pixel, and of sane length; "" otherwise.
// (The image itself isn't fetched.)
func goodImageURL(raw string) string {
	if raw == "" || jsLen(raw) > maxURL {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || ipv4Host.MatchString(host) || strings.Contains(host, ":") {
		return ""
	}
	path := u.EscapedPath()
	if tracking.MatchString(host+path) || tracking.MatchString(path) {
		return ""
	}
	if u.RawQuery != "" && onePixel.MatchString("?"+u.RawQuery) {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" && u.RawPath == "" {
		u.Path = "/" // as JavaScript's URL writes a bare origin
	}
	return u.String()
}
