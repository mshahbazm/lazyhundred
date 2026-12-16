package employers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/sources"
	"app/pg"
)

// MinTwinJobs is the fewest jobs two boards must share to be one board twice:
// below it, a list matches by chance too easily.
const MinTwinJobs = 3

// GlobalJobIDSources are the ATSs whose job ids are unique across the ATS
// (Source.GlobalJobIDs): only there can two boards list the same jobs by id.
// In job.AllATS order.
func GlobalJobIDSources() []job.ATS {
	var out []job.ATS
	for _, id := range job.AllATS {
		if s := sources.All[id]; s != nil && s.GlobalJobIDs {
			out = append(out, id)
		}
	}
	return out
}

// RefreshPlaces recomputes, over all an employer's open jobs (every feed of
// it), where it is and hires from, and how many open jobs it has
// (employers.open_jobs, what company pages and lists show: kept in step here,
// in the transaction that changed its jobs, not only by the enricher's facts
// round). Every save that opens or closes a job, or moves one between
// employers, calls it. Runs in ctx's transaction, if any. The employer's row
// is locked first, so its jobs are read after any other save of the same
// employer committed (READ COMMITTED: each statement sees what committed
// before it began): two boards saved at once can't each write a count or
// places missing the other's change. updated_at is left alone (these aren't
// what the company says).
func RefreshPlaces(ctx context.Context, employerID string) error {
	websites, err := db.Select[*string](ctx, `select website from app.employers where id = ?::uuid for update`, employerID)
	if err != nil || len(websites) == 0 {
		return err // merged away meanwhile: nothing to refresh
	}
	website := ""
	if websites[0] != nil {
		website = *websites[0]
	}
	type row struct {
		Country *string `db:"country"`
		City    *string `db:"city"`
		Jobs    int     `db:"jobs"`
	}
	rows, err := db.Select[row](ctx, `
		select upper(l->>'addressCountry') as country, nullif(trim(l->>'addressLocality'), '') as city, count(distinct j.id)::int as jobs
		from app.jobs j cross join lateral jsonb_array_elements(j.locations) l
		where j.employer_id = ?::uuid and j.status = 'open'
		group by 1, 2`, employerID)
	if err != nil {
		return err
	}
	open, err := db.SelectOne[int](ctx, `select count(*)::int from app.jobs where employer_id = ?::uuid and status = 'open'`, employerID)
	if err != nil {
		return err
	}
	counts := make([]rules.JobPlaceCount, len(rows))
	for i, r := range rows {
		counts[i] = rules.JobPlaceCount{Country: deref(r.Country), City: deref(r.City), Jobs: r.Jobs}
	}
	p := rules.PlacesOfEmployer(website, counts)
	_, err = db.Exec(ctx, `update app.employers set hq_country = ?, hq_city = ?, hires_from = ?::text[], open_jobs = ? where id = ?::uuid`,
		null(p.HQCountry), null(p.HQCity), pg.Strings(p.HiresFrom), open, employerID)
	return err
}

// RefreshKind tells an agency or staffing firm by its name or its jobs'
// wording (rules.EmployerKindFrom). Only an employer still 'unknown' is set,
// so a kind set by hand or by a later pass is never overwritten. Returns the
// kind found ("" when none, or the employer isn't 'unknown').
func RefreshKind(ctx context.Context, employerID string, descriptions []string) (string, error) {
	type row struct {
		Name string `db:"name"`
		Kind string `db:"kind"`
	}
	rows, err := db.Select[row](ctx, `select name, kind from app.employers where id = ?::uuid`, employerID)
	if err != nil || len(rows) == 0 || rows[0].Kind != "unknown" {
		return "", err
	}
	kind := rules.EmployerKindFrom(rows[0].Name, descriptions)
	if kind != "" {
		if _, err := db.Exec(ctx, `update app.employers set kind = ? where id = ?::uuid and kind = 'unknown'`, kind, employerID); err != nil {
			return "", err
		}
	}
	return kind, nil
}

var notWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// Fingerprint is the same job posted twice (two feeds, two ids): employer +
// cleaned title + first country. It must match the TypeScript crawler's
// (pgStore.ts fingerprint) byte for byte while both write one database.
func Fingerprint(employerID, title string, places []job.Place) string {
	clean, _, _ := transform.String(transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.M))), title)
	// cases.Lower, not strings.ToLower: it ends a word's sigma as JavaScript's toLowerCase does.
	clean = strings.TrimSpace(notWord.ReplaceAllString(cases.Lower(language.Und).String(clean), " "))
	country := ""
	for _, p := range places {
		if p.AddressCountry != "" {
			country = strings.ToUpper(p.AddressCountry)
			break
		}
	}
	sum := sha256.Sum256([]byte(employerID + "|" + clean + "|" + country))
	return hex.EncodeToString(sum[:])
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}
