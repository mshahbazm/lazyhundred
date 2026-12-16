// Package normalize is the one place every job's pay and places are put in
// one form, whatever site it came from, and where a job as listed gets its
// listing hash. Readers map fields; filters need one way.
package normalize

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

// RulesVersion is part of every listing hash. Bump it when the rules
// (rules.Enrich, places, data/places.json) or Normalize change, or the mapping
// of a site asked with an ETag (Source.OneRequest: its 304 skips the mapping
// until the list changes): every job's listing hash changes with it, so each
// job is derived and saved again on its board's next check. That rewrites
// every job once over the next couple of days (the max interval): expect a
// wave of writes and autovacuum, and run VACUUM (ANALYZE) app.jobs after it.
// 6 is the TypeScript crawler's last version: a job mapped the same hashes
// the same, so the switch rewrites only what reads differently. 7: category
// read from the title's head, seniority from stated years, skills. 8: the
// company's own lines (customers, backers, its years) left out of the job's
// parts and years, "not_with" skills, more category words. 9: spoken
// languages (required and nice to have, the posting's own language among
// them), no longer listed as skills.
const RulesVersion = 9

var (
	emphasis = regexp.MustCompile(`\*{2,}|_{2,}`)
	httpLink = regexp.MustCompile(`(?i)^http://`)
)

// Posting puts one job as listed in our one form: title without markdown
// emphasis, https links, pay through rules.CleanSalary, countries as ISO
// codes (rules.IsoPlace), JobLocation never nil.
func Posting(j job.Posting) job.Posting {
	if t := text.Trim(text.SpaceRun.ReplaceAllString(emphasis.ReplaceAllString(j.Title, " "), " ")); t != "" {
		j.Title = t // "Housekeeper **HIRING BONUS**" → "Housekeeper HIRING BONUS": the words stay
	}
	// A site repeats the careers URL a company typed, sometimes as http (Greenhouse's
	// absolute_url on charliehealth.com), which browsers upgrade and the crawler never fetches.
	j.URL = httpLink.ReplaceAllString(j.URL, "https://")
	j.ApplyURL = httpLink.ReplaceAllString(j.ApplyURL, "https://")
	j.BaseSalary = rules.CleanSalary(j.BaseSalary)
	places := make([]job.Place, len(j.JobLocation))
	for i, p := range j.JobLocation {
		places[i] = rules.IsoPlace(p)
	}
	j.JobLocation = places
	return j
}

// Dedupe keeps one job per id, with every place: some sites list one posting
// once per location (Workable does, for agencies hiring in many countries).
func Dedupe(jobs []job.Posting) []job.Posting {
	at := map[string]int{}
	var out []job.Posting
	for _, j := range jobs {
		i, seen := at[j.Identifier]
		if !seen {
			at[j.Identifier] = len(out)
			j.JobLocation = append([]job.Place{}, j.JobLocation...)
			out = append(out, j)
			continue
		}
		for _, p := range j.JobLocation {
			if !containsPlace(out[i].JobLocation, p) {
				out[i].JobLocation = append(out[i].JobLocation, p)
			}
		}
	}
	return out
}

func containsPlace(places []job.Place, p job.Place) bool {
	for _, q := range places {
		if q == p {
			return true
		}
	}
	return false
}

// Listed is jobs as listed: in one form, one per id.
func Listed(jobs []job.Posting) []job.Posting {
	out := make([]job.Posting, len(jobs))
	for i, j := range jobs {
		out[i] = Posting(j)
	}
	return Dedupe(out)
}

// Derive is what a fetched board's jobs become: places located across the
// company's jobs (a town several countries share is settled by its other
// jobs), then the text rules.
func Derive(jobs []job.Posting) []job.Posting {
	located := rules.LocateJobs(jobs)
	for i := range located {
		located[i] = rules.Enrich(located[i])
	}
	return located
}

// ListingHash is the job as its site listed it, with its places' countries
// settled, and the rules' version: the same hash as last check means nothing
// about the job can have changed, so it is only counted as seen. Unread is not
// part of it. The bytes hashed are JSON with keys sorted at every level, as
// the TypeScript crawler hashed them.
func ListingHash(j job.Posting) string {
	j.Unread = nil
	b, err := json.Marshal(j)
	if err != nil {
		panic(err) // a Posting always marshals
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	writeSorted(&buf, v)
	sum := sha1.Sum(append([]byte(strconv.Itoa(RulesVersion)+"|"), buf.Bytes()...))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// writeSorted writes v as JavaScript's JSON.stringify would after sorting
// object keys: no HTML escaping, U+2028/2029 as is, numbers as written.
func writeSorted(buf *bytes.Buffer, v any) {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sortStrings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeString(buf, k)
			buf.WriteByte(':')
			writeSorted(buf, t[k])
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeSorted(buf, x)
		}
		buf.WriteByte(']')
	case string:
		writeString(buf, t)
	case json.Number:
		buf.WriteString(jsNumber(t))
	case bool:
		buf.WriteString(strconv.FormatBool(t))
	case nil:
		buf.WriteString("null")
	}
}

// jsNumber spells a number as JavaScript does (50000, 12.5, 1e+21).
func jsNumber(n json.Number) string {
	f, err := n.Float64()
	if err != nil {
		return n.String()
	}
	if f == float64(int64(f)) && f < 1e21 && f > -1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func writeString(buf *bytes.Buffer, s string) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	out := strings.TrimSuffix(b.String(), "\n")
	// encoding/json escapes these two; JSON.stringify doesn't.
	out = strings.ReplaceAll(strings.ReplaceAll(out, ` `, " "), ` `, " ")
	buf.WriteString(out)
}

func sortStrings(s []string) {
	// JavaScript sorts keys by UTF-16 code units; our keys are ASCII, where that is byte order.
	for i := 1; i < len(s); i++ {
		for k := i; k > 0 && s[k] < s[k-1]; k-- {
			s[k], s[k-1] = s[k-1], s[k]
		}
	}
}

// JSJSON is v as JavaScript's JSON.stringify writes it (no HTML escaping,
// U+2028/2029 as is, whole numbers without a fraction), with object keys
// sorted: the bytes the TypeScript crawler hashed. nil is null.
func JSJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var x any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&x); err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	writeSorted(&buf, x)
	return buf.Bytes()
}
