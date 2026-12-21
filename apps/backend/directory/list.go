// Package directory is the job directory, read side: the list with its
// filters and orders, the newer-jobs count, one job with
// its company, and reports. Signed-in readers on /v1; guests too on the
// public job board (GuestReader: Early Access previews, time-limited, their
// searches capped at GuestMax and shared from a cache). Jobs aren't personal,
// so nothing is scoped by person except reports, saved and dismissed jobs,
// and the free plan's delay.
package directory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/pg"
	"app/plans"
	"app/profile"
)

// Page is one page of a list and the cursor of the next (nil on the last).
type Page[T any] struct {
	Items []T
	Next  *string
	// ProfileMatches counts the leading jobs actually ranked by profile on this page.
	ProfileMatches int
	// MoreMatches: the reader's ranked matches ended on this page because
	// their plan shows no more of them; more close matches open on Pro.
	MoreMatches bool
}

// listOpen is the open jobs one reader sees in the chosen order: their filters,
// what their plan shows, less what they dismissed.
func listOpen(ctx context.Context, r Reader, q Query) (_ Page[Summary], err error) {
	// No overlap between the requested window and this reader's access.
	// A newest-first scan can otherwise walk the entire board to find nothing.
	if q.PostedDays > 0 && time.Duration(q.PostedDays)*day <= r.Delay() {
		return Page[Summary]{Items: []Summary{}}, nil
	}
	ctx, done := r.boundFor(ctx, listTimeout(q))
	defer done(&err)
	f, err := currentEmployers(ctx, q.Filters)
	if err != nil {
		return Page[Summary]{}, err
	}
	if q.Sort == Relevance {
		// Its rankings run side by side, each limiting its own statements.
		return listRelevant(ctx, r, q, f)
	}
	return listInOrder(ctx, r, q, f)
}

// listInOrder is List in an order by time (for you, newest).
func listInOrder(ctx context.Context, r Reader, q Query, f Filters) (Page[Summary], error) {
	base := append(matching(r, f, true), mainT.visible(r)...)
	switch q.Sort {
	case ForYou:
		q.Filters = f
		return listForYou(ctx, r, q, f, base)
	default:
		after, err := decodeCursor(q.Cursor, postedPrefix)
		if err != nil {
			return Page[Summary]{}, err
		}
		rows, err := orderedRows(ctx, r, q, base, after, q.Limit+1)
		if err != nil {
			return Page[Summary]{}, err
		}
		return pageOf(rows, q.Limit, r.Now, postedPrefix, summaryRow.postedAt), nil
	}
}

func firstSeen(row summaryRow) time.Time { return row.FirstSeenAt }

// orderedRows reads a time-ordered page including its one lookahead row.
// On text searches, a backward walk of the date index can read thousands
// of large search vectors from disk to find a handful of hits. Try just
// the newest eligible day first. The equivalent sort expression in that
// small window lets Postgres intersect the date and text indexes instead.
// The second range is disjoint and unbounded below: no matches are lost.
func orderedRows(ctx context.Context, r Reader, q Query, cs []clause, after *cursorKey, count int) ([]summaryRow, error) {
	stamp, end := mainT.postedAt(), r.cutoff()
	if after != nil {
		end = after.at
	}
	query := func() *db.Query {
		rows := where(selectSummaries(r), cs)
		if after != nil {
			rows = rows.WhereRaw("("+stamp+", j.id) < (?::timestamptz, ?::uuid)", after.at, after.id)
		}
		return rows
	}
	order := stamp + " desc, j.id desc"
	if !r.board || q.Q == "" {
		return limited(ctx, query().OrderByRaw(order).Limit(count).Get[summaryRow])
	}
	start := end.Add(-day)
	recent := query().WhereRaw(stamp+" >= ?", start).OrderByRaw("(" + stamp + " + interval '0 seconds') desc, j.id desc")
	rows, err := limited(ctx, recent.Limit(count).Get[summaryRow])
	if err != nil || len(rows) == count {
		return rows, err
	}
	older := query().WhereRaw(stamp+" < ?", start).OrderByRaw(order)
	rest, err := limited(ctx, older.Limit(count - len(rows)).Get[summaryRow])
	if err != nil {
		return nil, err
	}
	return append(rows, rest...), nil
}

// After profile matches, the saved job search (kinds of work, where they live)
// splits the list into parts, best first: those kinds of work open to their
// country, those kinds anywhere, the rest. Each part is newest first, and a
// page runs on into the next part. The cursor names its part ("f1.", "f2.")
// so paging never goes back.
var forYouCursor = regexp.MustCompile(`^f(\d)\.`)

// forYouCountry is the reader's saved job search and the country "for you"
// takes them to live in: the saved one, else the app's guess (homeCountry).
func forYouCountry(ctx context.Context, r Reader, q Query) (profile.JobSearch, string, error) {
	var search profile.JobSearch
	if r.somebody() {
		var err error
		if search, err = savedSearch(ctx, r.ID); err != nil {
			return search, "", err
		}
	}
	if isCountry(search.Country) {
		return search, search.Country, nil
	}
	return search, q.HomeCountry, nil
}

func listForYou(ctx context.Context, r Reader, q Query, f Filters, base []clause) (Page[Summary], error) {
	search, country, err := forYouCountry(ctx, r, q)
	if err != nil {
		return Page[Summary]{}, err
	}
	// A "from" filter alone already enforces this exact eligibility test.
	// Repeating it can scan the whole board looking for an impossible tail.
	partCountry := country
	if r.board && q.From == country && len(q.Location) == 0 {
		partCountry = ""
	}
	parts := forYouParts(search, partCountry)
	// A plain f cursor began without recommendations. Don't insert them
	// halfway through a fallback list if the embed server comes back.
	if !r.somebody() || (q.Cursor != "" && !strings.HasPrefix(q.Cursor, matchPrefix)) {
		return savedOrder(ctx, r, q, base, parts)
	}
	ranking, skills, err := recommendations(ctx, r, q, matching(r, f, true), country)
	ranked := ranking.ids
	if err != nil {
		if ctx.Err() != nil {
			return Page[Summary]{}, ctx.Err()
		}
		// A failed embedding or slow index must not break the board.
		slog.WarnContext(ctx, "for_you_unavailable", "timeout", tookTooLong(err))
	}
	if len(ranked) == 0 && q.Cursor == "" {
		return savedOrder(ctx, r, q, base, parts)
	}
	// What the plan shows of the matches; the rest go back to the usual order.
	shown := plans.All[plans.Free].ProfileMatches
	if r.Fresh {
		shown = plans.All[plans.Pro].ProfileMatches
	}
	more := len(ranked) > shown
	ranked = ranked[:min(len(ranked), shown)]
	if q.NewestMatches && len(ranked) > 0 {
		// The same matches, by date. Paging counts positions in this order.
		if ranked, err = newestFirst(ctx, ranked); err != nil {
			return Page[Summary]{}, err
		}
	}
	q.Cursor = strings.TrimPrefix(q.Cursor, matchPrefix)
	var head []Summary
	lockedHere := false
	if !forYouCursor.MatchString(q.Cursor) {
		from := 0
		if q.Cursor != "" {
			from, err = strconv.Atoi(q.Cursor)
			if err != nil || from < 0 || from > relevantMax {
				return Page[Summary]{}, invalidCursor()
			}
		}
		if from < len(ranked) {
			pending := pg.UUIDs(ranked[from:])
			rows, err := where(selectSummaries(r), base).WhereRaw("j.id = any(?::uuid[])", pending).
				OrderByRaw("array_position(?::uuid[], j.id)", pending).Limit(q.Limit + 1).Get[summaryRow](ctx)
			if err != nil {
				return Page[Summary]{}, err
			}
			for _, row := range rows[:min(len(rows), q.Limit)] {
				item := row.summary(r.Now)
				if r.board {
					for _, index := range ranking.hits[row.ID] {
						item.MatchedSkills = append(item.MatchedSkills, skills[index])
					}
				}
				head = append(head, item)
			}
			if len(rows) > q.Limit {
				next := matchPrefix + strconv.Itoa(from+slices.Index(pending, rows[q.Limit].ID))
				return Page[Summary]{Items: head, Next: &next, ProfileMatches: len(head)}, nil
			}
		}
		q.Cursor = ""
		lockedHere = more
	}
	if q.MatchesOnly {
		return Page[Summary]{Items: head, ProfileMatches: len(head), MoreMatches: lockedHere}, nil
	}
	// Fill the remainder and keep excluding the promoted IDs on every
	// subsequent page, even when a job in the prefix has been dismissed.
	base = append(base, cond("j.id <> all(?::uuid[])", pg.UUIDs(ranked)))
	q.Limit -= len(head)
	tail, err := savedOrder(ctx, r, q, base, parts)
	if err != nil {
		return Page[Summary]{}, err
	}
	if tail.Next != nil {
		*tail.Next = matchPrefix + *tail.Next
	}
	tail.ProfileMatches = len(head)
	tail.MoreMatches = lockedHere
	tail.Items = append(head, tail.Items...)
	return tail, nil
}

// newestFirst is the jobs ids names, newest first, by the date the list shows.
func newestFirst(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return limited(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		return db.Select[uuid.UUID](ctx, "select j.id from app.jobs j where j.id = any(?::uuid[]) order by "+
			mainT.postedAt()+" desc, j.id desc", pg.UUIDs(ids))
	})
}

func savedOrder(ctx context.Context, r Reader, q Query, base, parts []clause) (Page[Summary], error) {
	// On the public board show the most recently unlocked postings first
	// within each eligibility group. The cursor must use the same timestamp.
	stamp := summaryRow.postedAt
	part := 0
	var after *cursorKey
	var err error
	if q.Cursor != "" {
		m := forYouCursor.FindStringSubmatch(q.Cursor)
		if m == nil {
			return Page[Summary]{}, otherSort()
		}
		if part, _ = strconv.Atoi(m[1]); part >= len(parts) {
			return Page[Summary]{}, otherSort()
		}
		if after, err = decodeCursor(q.Cursor[len(m[0]):], ""); err != nil {
			return Page[Summary]{}, err
		}
	}

	var items []Summary
	for ; part < len(parts); part, after = part+1, nil {
		want := q.Limit - len(items)
		if want == 0 {
			// The page filled exactly at the end of a part: the next page
			// starts at the top of this part ("f<n>." with no key).
			next := "f" + strconv.Itoa(part) + "."
			return Page[Summary]{Items: items, Next: &next}, nil
		}
		cs := append(slices.Clone(base), parts[part])
		rows, err := orderedRows(ctx, r, q, cs, after, want+1)
		if err != nil {
			return Page[Summary]{}, err
		}
		page := pageOf(rows, want, r.Now, "f"+strconv.Itoa(part)+".", stamp)
		items = append(items, page.Items...)
		if page.Next != nil {
			return Page[Summary]{Items: items, Next: page.Next}, nil
		}
	}
	return Page[Summary]{Items: items}, nil
}

// forYouParts are this reader's parts, best first, each a condition; the
// last is everything left, and each leaves out the parts before it.
func forYouParts(search profile.JobSearch, country string) []clause {
	var kinds []string
	for _, c := range search.Categories {
		for _, known := range categories {
			if c == string(known) {
				kinds = append(kinds, c)
			}
		}
	}
	var best []clause
	// coalesce: a job with no category is simply not a match, never left out of every part.
	kind := cond("coalesce(j.category in (?), false)", db.In(kinds))
	openToMe := cond("j.applicant_locations && ?::text[]", textArray(applicantTokens(country)))
	switch {
	case len(kinds) > 0 && country != "":
		best = []clause{joined([]clause{kind, openToMe}), kind}
	case len(kinds) > 0:
		best = []clause{kind}
	case country != "":
		best = []clause{openToMe}
	}
	parts := make([]clause, 0, len(best)+1)
	for i, c := range append(best, cond("true")) {
		cs := []clause{c}
		for _, before := range best[:min(i, len(best))] {
			cs = append(cs, before.not())
		}
		parts = append(parts, joined(cs))
	}
	return parts
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

func isCountry(s string) bool { return countryCode.MatchString(s) }

// savedSearch is the person's saved job search (profile.jobSearch), read
// leniently: a profile written by an old client may hold anything there.
func savedSearch(ctx context.Context, userID uuid.UUID) (profile.JobSearch, error) {
	raws, err := db.Select[*string](ctx, "select (data->'jobSearch')::text from app.profiles where user_id = ?", userID)
	if err != nil || len(raws) == 0 || raws[0] == nil {
		return profile.JobSearch{}, err
	}
	var loose struct {
		Categories []any `json:"categories"`
		Role       any   `json:"role"`
		Country    any   `json:"country"`
	}
	if json.Unmarshal([]byte(*raws[0]), &loose) != nil {
		return profile.JobSearch{}, nil
	}
	var out profile.JobSearch
	for _, c := range loose.Categories {
		if s, ok := c.(string); ok {
			out.Categories = append(out.Categories, s)
		}
	}
	out.Role, _ = loose.Role.(string)
	out.Country, _ = loose.Country.(string)
	return out, nil
}

// SavedSearch is the reader's saved job search, for the dashboard's first
// filters.
func SavedSearch(ctx context.Context, userID uuid.UUID) (profile.JobSearch, error) {
	return savedSearch(ctx, userID)
}

// Newer is how many open jobs matching the filters a free reader can't see
// yet, and the cutoff: jobs posted after Since are hidden. Always 0 on a
// plan with fresh jobs.
type Newer struct {
	Count int       `json:"count"`
	Since time.Time `json:"since"`
}

// CountNewer counts the jobs the plan's delay hides.
func CountNewer(ctx context.Context, r Reader, f Filters) (Newer, error) {
	out := Newer{Since: r.cutoff().UTC()}
	if r.Fresh {
		return out, nil
	}
	f, err := currentEmployers(ctx, f)
	if err != nil {
		return out, err
	}
	cs := newerConditions(r, f)
	out.Count, err = where(mainT.from(), cs).Count(ctx)
	return out, err
}

// Find is one job, open or closed (people who saved or applied still read
// it), once the reader's plan shows it.
func Find(ctx context.Context, r Reader, id uuid.UUID) (_ Detail, err error) {
	ctx, done := r.bound(ctx)
	defer done(&err)
	cs := append([]clause{cond("j.id = ?", id)}, mainT.visible(r)...)
	rows, err := limited(ctx, where(selectDetails(r), cs).Limit(1).Get[detailRow])
	if err != nil {
		return Detail{}, err
	}
	if len(rows) == 0 {
		return Detail{}, api.Fail(api.NotFound, "No such job")
	}
	return rows[0].detail(r.Now), nil
}

// ---- cursors ----
// A cursor is base64url of the last row's [time, id] (what the old API wrote,
// so cursors carry across). The posted order prefixes "p.", for you "f<n>.",
// and relevance is "r.<position>" (relevance.go); a cursor from another
// order is refused (base64url never holds a dot).

const postedPrefix = "p."

type cursorKey struct {
	at time.Time
	id uuid.UUID
}

func otherSort() error { return cursorError("Cursor is from another sort") }

// cursorError is a bad cursor, as a field error like any other bad parameter.
func cursorError(message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: "cursor", Messages: []string{message}}}}
}

func decodeCursor(cursor, prefix string) (*cursorKey, error) {
	if cursor == "" {
		return nil, nil
	}
	if strings.HasPrefix(cursor, postedPrefix) != (prefix == postedPrefix) || forYouCursor.MatchString(cursor) ||
		strings.HasPrefix(cursor, relevancePrefix) {
		return nil, otherSort()
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, prefix))
	var pair []string
	if err == nil {
		err = json.Unmarshal(raw, &pair)
	}
	if err != nil || len(pair) != 2 {
		return nil, invalidCursor()
	}
	at, err := time.Parse(time.RFC3339Nano, pair[0])
	if err != nil || at.Year() < 1 || at.Year() > 9999 {
		return nil, invalidCursor()
	}
	id, err := uuid.Parse(pair[1])
	if err != nil {
		return nil, invalidCursor()
	}
	return &cursorKey{at: at, id: id}, nil
}

func invalidCursor() error { return cursorError("Invalid cursor") }

func encodeCursor(at time.Time, id uuid.UUID) string {
	raw, _ := json.Marshal([]string{at.UTC().Format("2006-01-02T15:04:05.000Z"), id.String()})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// pageOf trims the extra row (rows were read with limit + 1) and makes the
// next cursor from the last kept one.
func pageOf(rows []summaryRow, limit int, now time.Time, prefix string, at func(summaryRow) time.Time) Page[Summary] {
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	items := make([]Summary, len(rows))
	for i, row := range rows {
		items[i] = row.summary(now)
	}
	page := Page[Summary]{Items: items}
	if more && len(rows) > 0 {
		last := rows[len(rows)-1]
		next := prefix + encodeCursor(at(last), last.ID)
		page.Next = &next
	}
	return page
}
