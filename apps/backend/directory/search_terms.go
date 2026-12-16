package directory

import (
	"cmp"
	"context"
	"database/sql"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
)

type searchTerm struct {
	Day  string `json:"day"`
	Term string `json:"term"`
}

// Bound memory and writes even if every request sends different words.
// Once full, keep counting terms already in the batch.
const maxSearchTerms = 256

var pendingSearches = struct {
	sync.Mutex
	counts map[searchTerm]int64
}{counts: make(map[searchTerm]int64)}

// CountSearch runs after a successful first page, outside the guest cache
// so a cache hit counts once and internal reads and retries don't count.
func CountSearch(q Query, now time.Time) {
	if q.Cursor != "" {
		return
	}
	words := cmp.Or(q.Q, q.Title)
	if words == "" || !utf8.ValidString(words) {
		return
	}
	term := strings.ToLower(strings.Join(strings.Fields(words), " "))
	// Skip obvious contact details, links and inputs without any words.
	if strings.ContainsAny(term, "@\x00") || strings.Contains(term, "://") ||
		strings.Contains(term, "www.") || strings.IndexFunc(term, unicode.IsLetter) < 0 {
		return
	}
	digits := 0
	for _, r := range term {
		if unicode.IsDigit(r) {
			digits++
			if digits >= 7 {
				return
			}
		}
	}
	key := searchTerm{now.UTC().Format(time.DateOnly), term}
	pendingSearches.Lock()
	defer pendingSearches.Unlock()
	if len(pendingSearches.counts) < maxSearchTerms || pendingSearches.counts[key] > 0 {
		pendingSearches.counts[key]++
	}
}

// FlushSearchTerms swaps out the batch before doing any I/O. A failed
// write loses that minute's counts instead of building up a retry queue.
func FlushSearchTerms(ctx context.Context) error {
	pendingSearches.Lock()
	counts := pendingSearches.counts
	if len(counts) > 0 {
		pendingSearches.counts = make(map[searchTerm]int64)
	}
	pendingSearches.Unlock()
	if len(counts) == 0 {
		return nil
	}

	type row struct {
		searchTerm
		Searches int64 `json:"searches"`
	}
	rows := make([]row, 0, len(counts))
	for key, count := range counts {
		rows = append(rows, row{key, count})
	}
	return writeSearchTerms(ctx, `
		insert into app.search_terms (day, term, searches)
		select day, term, searches
		from jsonb_to_recordset(?::jsonb) as batch(day date, term text, searches bigint)
		order by day, term
		on conflict (day, term) do update
		set searches = app.search_terms.searches + excluded.searches`, db.NewJSON(rows))
}

// ExpireSearchTerms keeps today and the previous 29 UTC days. Work through
// expired days in small batches, including after scheduler downtime.
func ExpireSearchTerms(ctx context.Context) error {
	return writeSearchTerms(ctx, `
		delete from app.search_terms where (day, term) in (
			select day, term from app.search_terms where day < current_date - 29
			order by day, term limit 5000
		)`)
}

func writeSearchTerms(ctx context.Context, query string, args ...any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := limited(ctx, func(ctx context.Context) (sql.Result, error) {
		return db.Exec(ctx, query, args...)
	})
	return err
}
