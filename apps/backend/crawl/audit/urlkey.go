package audit

import (
	"net/url"
	"regexp"
	"strings"
)

// Query parameters that name the job on its page (packages/shared url.ts
// URL_KEY_PARAMS): the ATSs' own names win over the generic ones.
var (
	keyTiers = []*regexp.Regexp{
		regexp.MustCompile(`(?i)&(gh_jid|ashby_jid)=([^&]*)`),
		regexp.MustCompile(`(?i)&(jobid|job_id|jid|id|reqid|req_id|requisitionid|postingid|positionid)=([^&]*)`),
	}
	// Greenhouse's embedded form names the job `token`, and only there is a token the job.
	embedTiers      = []*regexp.Regexp{keyTiers[0], regexp.MustCompile(`(?i)&(token)=([^&]*)`), keyTiers[1]}
	greenhouseHost  = regexp.MustCompile(`(^|\.)greenhouse\.io$`)
	greenhouseEmbed = regexp.MustCompile(`^/embed/`)
)

// urlKey is the identity of a job page, as packages/shared url.ts urlKey
// computes it: lower-cased host + path, no trailing slash, no hash, and its
// job-naming query parameter as ?name=value. The audit compares two links
// with it (did a page land somewhere else? is the apply link the page?).
func urlKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	host := strings.ToLower(u.Hostname())
	path := u.EscapedPath()
	tiers := keyTiers
	if greenhouseHost.MatchString(host) && greenhouseEmbed.MatchString(path) {
		tiers = embedTiers
	}
	key := host + strings.TrimRight(path, "/")
	// From the raw text, as Postgres reads it.
	if q, ok := rawQuery(raw); ok {
		for _, re := range tiers {
			if m := re.FindStringSubmatch("&" + q); m != nil {
				return key + "?" + strings.ToLower(m[1]) + "=" + m[2]
			}
		}
	}
	return key
}

// rawQuery is the query as written (before any #), ok false when there is none.
func rawQuery(raw string) (string, bool) {
	if i := strings.IndexAny(raw, "#?"); i >= 0 && raw[i] == '?' {
		q := raw[i+1:]
		if j := strings.IndexByte(q, '#'); j >= 0 {
			q = q[:j]
		}
		return q, true
	}
	return "", false
}
