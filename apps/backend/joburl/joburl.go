// Package joburl is the identity of a job page: the key a URL the person
// brings (a saved job, an application) is matched on, and the one Postgres
// indexes on app.jobs.url and apply_url (jobs_url_key_expr_idx,
// jobs_apply_url_key_expr_idx). Key and KeySQL must stay the same rule, and
// the same as urlKey() in packages/shared/src/url.ts while the extension uses
// it for its own cache.
package joburl

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"uuid"

	"go.laravel.com/db"
)

// params are the query parameters that name the job on its page, in tiers: an
// ATS's own names win over the generic ones a page may use for something
// else (`?id=campaign&gh_jid=123`). Everything else in a query is tracking.
var params = [][]string{
	{"gh_jid", "ashby_jid"},
	{"jobid", "job_id", "jid", "id", "reqid", "req_id", "requisitionid", "postingid", "positionid"},
}

// Greenhouse's embedded form names the job `token`, and only there is a token
// the job; it ranks after the ATS tier, before the generic one.
var embedParams = []string{"token"}

const (
	embedHost = `(^|\.)greenhouse\.io$`
	embedPath = `^/embed/`
)

func paramPattern(names []string) string { return `&(` + strings.Join(names, "|") + `)=([^&]*)` }

var (
	tiers       = compileTiers(params)
	embedTiers  = append([]*regexp.Regexp{tiers[0], regexp.MustCompile(`(?i)` + paramPattern(embedParams))}, tiers[1:]...)
	isEmbedHost = regexp.MustCompile(embedHost)
	isEmbedPath = regexp.MustCompile(embedPath)
	rawQuery    = regexp.MustCompile(`^[^#?]*\?([^#]*)`)
)

func compileTiers(groups [][]string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(groups))
	for i, names := range groups {
		out[i] = regexp.MustCompile(`(?i)` + paramPattern(names))
	}
	return out
}

// Key is a job page's identity: lower-cased host + path without trailing
// slashes, plus its job-naming query parameter as `?name=value` (the name
// lower-cased). Text that isn't an absolute URL is its own key, trimmed.
func Key(raw string) string {
	// new URL() in the extension trims surrounding whitespace too.
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	host := strings.ToLower(u.Hostname())
	path := u.EscapedPath()
	key := host + strings.TrimRight(path, "/")

	// The value is read from the raw text, as Postgres reads it...
	query := rawQuery.FindStringSubmatch(raw)
	if query == nil {
		return key
	}
	use := tiers
	if isEmbedHost.MatchString(host) && isEmbedPath.MatchString(path) {
		use = embedTiers
	}
	for _, tier := range use {
		if m := tier.FindStringSubmatch("&" + query[1]); m != nil {
			return key + "?" + strings.ToLower(m[1]) + "=" + m[2]
		}
	}
	return key
}

// KeySQL is Key as a SQL expression over a column of app.jobs (url or
// apply_url), written exactly as the indexes are, so a comparison with it uses
// them. Unqualified: use it where app.jobs is the only table.
func KeySQL(column string) string {
	const parts = `^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)`
	const query = `^[^#?]*\?([^#]*)`
	host := `lower((regexp_match(` + column + `, '` + parts + `'))[1])`
	path := `(regexp_match(` + column + `, '` + parts + `'))[2]`
	param := func(names []string) string {
		m := `regexp_match('&' || (regexp_match(` + column + `, '` + query + `'))[1], '` + paramPattern(names) + `', 'i')`
		return `'?' || lower((` + m + `)[1]) || '=' || (` + m + `)[2]`
	}
	embed := `case when ` + host + ` ~ '` + embedHost + `' and ` + path + ` ~ '` + embedPath + `' then ` + param(embedParams) + ` end`
	choices := []string{param(params[0]), embed}
	for _, names := range params[1:] {
		choices = append(choices, param(names))
	}
	return `(` + host + ` || regexp_replace(` + path + `, '/+$', '') || coalesce(` + strings.Join(choices, ", ") + `, ''))`
}

var (
	urlKeySQL   = KeySQL("url")
	applyKeySQL = KeySQL("apply_url")
)

// FindJob is the directory job whose page or apply link is this URL,
// preferring an open one, then one its board still lists (fewest checks
// missed), then the newest. Nil when there is none.
func FindJob(ctx context.Context, raw string) (*uuid.UUID, error) {
	key := Key(raw)
	ids, err := db.Select[uuid.UUID](ctx, `select id from app.jobs
		where `+urlKeySQL+` = ? or `+applyKeySQL+` = ?
		order by status = 'open' desc, missed_checks asc, first_seen_at desc
		limit 1`, key, key)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return &ids[0], nil
}

// JobKey is what a saved job or an application is unique on, per person: the
// directory job when known (so two jobs that share a page are two rows, and a
// job's page and apply link are one), else the page's key.
func JobKey(jobID *uuid.UUID, raw string) string {
	if jobID != nil {
		return "job:" + jobID.String()
	}
	return Key(raw)
}
