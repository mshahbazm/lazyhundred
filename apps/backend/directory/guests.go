package directory

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"uuid"
)

const (
	boardPageSize = 15
	GuestMax      = 60
	guestListFor  = 5 * time.Minute
)

// BoardPage keeps the underlying directory cursors private for guests.
type BoardPage struct {
	SearchPage
	Cursor        string
	SignInForMore bool
}

// BoardList uses the same page size for every plan. A guest supplies only
// a page number. Only server-generated keys can advance the actual query.
func BoardList(ctx context.Context, r Reader, q Query) (BoardPage, error) {
	r.board = true
	q.Limit = boardPageSize
	if !r.Guest {
		result, err := List(ctx, r, q)
		return BoardPage{SearchPage: result, Cursor: q.Cursor}, err
	}
	page, _ := strconv.Atoi(q.Cursor)
	if page < 2 || page > GuestMax/boardPageSize {
		page, q.Cursor = 1, ""
	}
	result, err := guestPage(ctx, r, q, page)
	// Cold reads can exhaust the first statement budget. Allow one more
	// bounded attempt on the same page, shared with any concurrent readers.
	if errors.Is(err, ErrTooSlow) && ctx.Err() == nil {
		logTooSlow(ctx, q, page, 1)
		if result, err = guestPage(ctx, r, q, page); errors.Is(err, ErrTooSlow) {
			logTooSlow(ctx, q, page, 2)
		}
	}
	if err != nil {
		return BoardPage{}, err
	}
	out := BoardPage{SearchPage: result, Cursor: q.Cursor}
	if result.Next != nil {
		if page*boardPageSize >= GuestMax {
			out.Next, out.SignInForMore = nil, true
		} else {
			next := strconv.Itoa(page + 1)
			out.Next = &next
		}
	}
	return out, nil
}

// logTooSlow records a guest's list that ran out of time: after attempt 2 they
// see "took too long". Never the words themselves, only how many.
func logTooSlow(ctx context.Context, q Query, page, attempt int) {
	slog.WarnContext(ctx, "board_too_slow", "attempt", attempt, "sort", q.Sort, "page", page,
		"words", len(tokens(q.Q)), "from", q.From, "location", q.Location, "posted_days", q.PostedDays)
}

func guestPage(ctx context.Context, r Reader, q Query, page int) (_ SearchPage, err error) {
	ctx, done := r.boundFor(ctx, listTimeout(q))
	defer done(&err)
	// Walking the cached keys keeps a pasted page number bounded even on a cold
	// server. A normal scroll reads one more page, with just one lookahead row.
	q.Cursor = ""
	key := q.key()
	cache := guestPages
	if q.Sort == Relevance {
		cache = guestRelevantPages
	}
	for n := 1; ; n++ {
		query := q
		result, err := cache.get(ctx, key+"|"+query.Cursor, func(ctx context.Context) (SearchPage, error) {
			return List(ctx, r, query)
		})
		if err != nil || n == page {
			return result, err
		}
		if result.Next == nil {
			return SearchPage{}, nil
		}
		q.Cursor = *result.Next
	}
}

var guestPages = newSharedCache[SearchPage](guestListFor, guestTimeout, 600)

var guestRelevantPages = newSharedCache[SearchPage](guestListFor, guestRelevanceTimeout, 300)

// Relevance already ranks a bounded set of IDs. Keep just that order across
// pages, fetching the summaries only for the requested slice. Don't cache
// a partial ranking when a search lane ran out of time.
type guestRanking struct {
	ids      []uuid.UUID
	degraded bool
}

var guestRanks = newSharedCache[guestRanking](guestListFor, guestRelevanceTimeout, 300).keeping(func(g guestRanking) bool { return !g.degraded })

func guestOrder(ctx context.Context, r Reader, q Query, f Filters) ([]uuid.UUID, error) {
	g, err := guestRanks.get(ctx, q.key(), func(ctx context.Context) (guestRanking, error) {
		rel, err := rankRelevant(ctx, r, q, f, 0)
		if err != nil {
			return guestRanking{}, err
		}
		return guestRanking{
			ids:      slices.Clone(rel.ranked[:min(len(rel.ranked), GuestMax+1)]),
			degraded: slices.ContainsFunc(rel.lanes, func(l *lane) bool { return l.late }),
		}, nil
	})
	return g.ids, err
}
