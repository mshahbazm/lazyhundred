package directory

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/task"

	"app/embedding"
	"app/pg"
	"app/services"
)

// Relevance: the jobs that best fit the search words, by meaning as well as
// by the words themselves. Three lanes, each over the jobs matching every
// other filter, are fused by weighted reciprocal rank:
//
//   - the words: jobs holding every word (in any of its spellings, words.go),
//     those with the words in the title first, then by ts_rank_cd;
//   - the title card's vector and the core's vector (package embedding), each
//     the nearest to the words' own vector.
//
// Then a cross-encoder (package embedding, Reranker) re-reads the first
// rerankDepth jobs against the search, one pair at a time, which the lanes
// can't (each scores a job on its own), and its order is blended with the
// fused one. It is optional and under its own short deadline too: without
// RERANK_URL, or late, the fused order stands.
//
// The lanes run side by side, each under its own deadline: one that runs out
// of time (the vectors, when the server's memory has lost them) is left out,
// and the others answer, instead of the whole search failing. Only a search
// with nothing from any lane says it took too long.
//
// A dry run (2,322 jobs, 32 searches, judged) scored nDCG@10 0.688 for the
// words alone, 0.782 fused with equal votes (k = 60). On 1.26M jobs the
// fusion had two faults that a small run hides: the vector lanes always give
// their nearest 300, however far, so a middling job in both lists beat the
// one job the words found on top; and a job that is only a vector's guess
// counted as much as one the words found. The weights, k and the vector
// cutoff below are for that: tune them with `search:eval`.

const (
	// relevantMax is the list's length: each lane gives at most this many,
	// and the fused list is cut to it. A ranked list ends where the ranking
	// stops meaning much; past it, newest first serves better.
	relevantMax = 300
	// rrfK is the reciprocal rank fusion constant: each job scores
	// weight/(rrfK + its place) in each lane it is in. Lower than the usual
	// 60 so the top of a lane counts for much more than its tail.
	rrfK = 30
	// A job the words found counts double a vector's pick; the title card
	// (what the job is called) counts more than the core (what the work is,
	// which says the same things about many jobs).
	wordsWeight = 2.0
	titleWeight = 1.0
	coreWeight  = 0.6
	// vectorKeep is how many of a vector lane's nearest jobs are fused, and
	// vectorGap how much farther than the nearest (cosine distance) one may be
	// and still count: a job near nothing in particular is only the nearest of
	// a poor lot. Measured distances sit close together (the model's cosine
	// distance between a job and its 300th neighbour in a title lane is about
	// 0.1), so the gap is small; check it against `search:eval` on real
	// searches.
	vectorKeep = 100
	vectorGap  = 0.08
	// titleProbe and textProbe are how many matches of the words each of the two
	// words reads are taken and ranked (matchesRanked): the title's are a rare
	// few, and cheap to rank, the text's cost a disk read each.
	titleProbe = 800
	textProbe  = 300
	// staleAfter is how old a posting is (by its posting date, else when we
	// first saw it) before a relevant job counts as probably stale: some
	// companies leave listings up for years (a 2020 posting still on its
	// board). staleShift is how many places such a job falls: it stays in the
	// list, behind the fresher jobs near it, and a clear winner stays on top.
	staleAfter = 365 * 24 * time.Hour
	staleShift = 40
	// embedWait is how long a search waits for its words' vector.
	embedWait = 1500 * time.Millisecond
	// vectorBudget is the most the two vector lanes (the embedding and the
	// nearest-neighbour reads) take together. The words' lane is quick and
	// ends first; a vector lane that is cold (its pages on disk: 0.4 to 4.6 s
	// measured on prod) must not hold the whole page up for the read's whole
	// time, so past this the words alone answer. A guest's read has
	// guestTimeout (4 s) less fetchReserve, so a guest's lanes can have the 2 s.
	vectorBudget = 2000 * time.Millisecond
	// nearCandidates is how many jobs the binary-quantized index proposes
	// (by Hamming distance) for re-ranking by exact cosine on the halfvec;
	// efSearch is the index's search width (at least that many).
	nearCandidates = 800
	efSearch       = 800
	// rerankDepth is how many of the fused list's first jobs the cross-encoder
	// reads: its cost grows with each pair, and what it fixes is the top of the
	// list (a page or so); a list read past them (a later page) isn't reranked.
	// Measured on the embed server (2 CPUs, 2026-12-15): 33 ms a job, so 20 jobs
	// are ~0.65 s the first time a search is made (then kept in headCache).
	rerankDepth = 20
	// rerankWait is the most a search waits for the cross-encoder.
	rerankWait = 1500 * time.Millisecond
	// The blend of the two orders is a reciprocal rank fusion of the
	// cross-encoder's order (weight 1.5) and the fused one (1), k = 10: the
	// cross-encoder leads, and a job the fused list put first and the
	// cross-encoder put a little lower stays near the top. A job's text for it is
	// at most rerankTextMax characters (title, employer, duties and
	// requirements: the same core as the embedding's).
	rerankWeight  = 1.5
	rerankK       = 10
	rerankTextMax = 500
	// The rerank server is a small box (2 CPUs, ~33 ms a job): at most
	// rerankInFlight searches ask it at once (the others keep the fused order),
	// and after rerankBreakAfter misses in a row it is left alone for rerankPause,
	// so a burst or a sick server costs no search the wait for nothing.
	rerankInFlight   = 2
	rerankBreakAfter = 3
	rerankPause      = 30 * time.Second
	// rerankMinTime is the least a read must have left for the server to be asked
	// (a read that spent its time on cold lanes is not the server's miss).
	rerankMinTime = 400 * time.Millisecond
	// englishShare is the part of the head that must be in English for it to be
	// reranked: the cross-encoder is English only, and a search in another
	// language brings mostly jobs in it.
	englishShare = 0.7
	// fetchReserve is kept from a read's deadline for fetching the page's
	// rows once the lanes are done; a read without a deadline gives each lane
	// openLaneBudget.
	// Leave room for stopEarly as well as the actual row fetch.
	fetchReserve   = 700 * time.Millisecond
	openLaneBudget = 5 * time.Second
)

// relevancePrefix starts a relevance cursor: "r.<position>".
const relevancePrefix = "r."

// hit is a job a lane picked; distance is the vector lanes' cosine distance
// to the words (0 in the words' lane).
type hit struct {
	id       uuid.UUID
	distance float64
}

// lane is one of the three rankings and how it went.
type lane struct {
	name string
	hits []hit
	took time.Duration
	// late: the lane ran out of its time and is left out.
	late bool
}

func (l *lane) ids() []uuid.UUID {
	ids := make([]uuid.UUID, len(l.hits))
	for i, h := range l.hits {
		ids[i] = h.id
	}
	return ids
}

// nearest is a vector lane's hits worth fusing: the nearest vectorKeep, and
// none farther than vectorGap past the first.
func (l *lane) nearest() []hit {
	if len(l.hits) == 0 {
		return nil
	}
	limit := l.hits[0].distance + vectorGap
	kept := l.hits[:min(len(l.hits), vectorKeep)]
	for i, h := range kept {
		if h.distance > limit {
			return kept[:i]
		}
	}
	return kept
}

// laneContext is ctx with a lane's time: what the read has left, less the
// time to fetch its rows. Postgres is told the same (limitStatements), so a
// lane that runs out stops in the database too.
func laneContext(ctx context.Context) (context.Context, context.CancelFunc) {
	budget := openLaneBudget
	if deadline, ok := ctx.Deadline(); ok {
		budget = time.Until(deadline) - fetchReserve
	}
	return context.WithTimeout(ctx, max(budget, time.Millisecond))
}

// lateLoggedAt is when a lane last logged running out of time (unix seconds):
// a slow minute logs once per half minute, not once per search.
var lateLoggedAt atomic.Int64

func logLate(l *lane) {
	now := time.Now().Unix()
	if last := lateLoggedAt.Load(); now-last >= 30 && lateLoggedAt.CompareAndSwap(last, now) {
		slog.Warn("search_lane_late", "lane", l.name, "ms", l.took.Milliseconds())
	}
}

// settle records how a lane's read went. A read that ran out of time leaves
// the lane late and is no error; a cancelled request or a failure is
// (request is the whole read's context, still alive when only the lane's own
// time ran out).
func (l *lane) settle(request context.Context, hits []hit, err error, started time.Time) error {
	l.took = time.Since(started)
	switch {
	case err == nil:
		l.hits = hits
	case request.Err() != nil:
		return request.Err()
	case tookTooLong(err):
		l.late = true
		logLate(l)
	default:
		return err
	}
	return nil
}

// relevance is a fused list with how each lane went.
type relevance struct {
	ranked []uuid.UUID
	lanes  []*lane
}

// rankRelevant works out the fused list for q.
func rankRelevant(ctx context.Context, r Reader, q Query, f Filters, from int) (relevance, error) {
	visible := mainT.visible(r)
	f.Q = ""
	cs := append(matching(r, f, true), visible...)
	words, titles, cores := &lane{name: "words"}, &lane{name: "title"}, &lane{name: "core"}

	err := task.Run(ctx,
		func(ctx context.Context) error { return wordsLane(ctx, words, cs, q.Q) },
		func(ctx context.Context) error { return meaningLanes(ctx, titles, cores, cs, q.Q) },
	)
	if err != nil {
		return relevance{}, err
	}
	rel := relevance{lanes: []*lane{words, titles, cores}}
	nearTitles, nearCores := titles.nearest(), cores.nearest()
	rel.ranked = fuse(
		weighted{words.ids(), wordsWeight},
		weighted{ids(nearTitles), titleWeight},
		weighted{ids(nearCores), coreWeight},
	)
	rel.ranked = demoteStale(ctx, r, rel.ranked)
	if len(rel.ranked) == 0 && (words.late || titles.late || cores.late) {
		return rel, ErrTooSlow
	}
	// Only a read of the list's head is reranked: the head's order is the only
	// thing the cross-encoder changes (the same jobs stay in it), so a later
	// page is the fused list's own.
	if from < rerankDepth && len(rel.ranked) > 1 {
		rerank := &lane{name: "rerank"}
		rel.lanes = append(rel.lanes, rerank)
		rel.ranked = rerankHead(ctx, r, rel.ranked, q.Q, rerank)
	}
	return rel, nil
}

// demoteStale moves the fused list's old postings staleShift places down (the
// order is otherwise kept). It reads one date per job of the list, by key; if
// that read fails the list is left as it is.
func demoteStale(ctx context.Context, r Reader, ranked []uuid.UUID) []uuid.UUID {
	if len(ranked) < 2 {
		return ranked
	}
	type dated struct {
		ID     uuid.UUID `db:"id"`
		Posted time.Time `db:"posted"`
	}
	rows, err := limited(ctx, func(ctx context.Context) ([]dated, error) {
		return db.Select[dated](ctx, `
			select id, coalesce(date_posted, first_seen_at) as posted
			from app.jobs where id = any(?::uuid[])`, pg.UUIDs(ranked))
	})
	if err != nil {
		return ranked
	}
	cutoff := r.Now.Add(-staleAfter)
	stale := map[uuid.UUID]bool{}
	for _, row := range rows {
		if row.Posted.Before(cutoff) {
			stale[row.ID] = true
		}
	}
	if len(stale) == 0 {
		return ranked
	}
	place := make(map[uuid.UUID]int, len(ranked))
	for i, id := range ranked {
		place[id] = i
		if stale[id] {
			place[id] += staleShift
		}
	}
	out := slices.Clone(ranked)
	slices.SortStableFunc(out, func(a, b uuid.UUID) int { return place[a] - place[b] })
	return out
}

func ids(hits []hit) []uuid.UUID {
	out := make([]uuid.UUID, len(hits))
	for i, h := range hits {
		out[i] = h.id
	}
	return out
}

// listRelevant pages the fused list. Guests reuse a cached order. For accounts it is rebuilt for
// each page and paged by position: it is bounded (relevantMax) and ranked,
// so a position is the only key it has, and the cost of an offset is the
// same whatever the page. Jobs found or closed between two pages can shift
// it by a place or two; a list of newest jobs would need a key, this one
// doesn't.
func listRelevant(ctx context.Context, r Reader, q Query, f Filters) (Page[Summary], error) {
	from, err := relevanceCursor(q.Cursor)
	if err != nil {
		return Page[Summary]{}, err
	}
	var ranked []uuid.UUID
	if r.Guest && r.board {
		ranked, err = guestOrder(ctx, r, q, f)
	} else {
		var rel relevance
		rel, err = rankRelevant(ctx, r, q, f, from)
		ranked = rel.ranked
	}
	if err != nil {
		return Page[Summary]{}, err
	}
	if from >= len(ranked) {
		return Page[Summary]{Items: []Summary{}}, nil
	}
	pageIDs := ranked[from:min(from+q.Limit, len(ranked))]
	items, err := summariesOf(ctx, r, pageIDs)
	if err != nil {
		return Page[Summary]{}, err
	}
	page := Page[Summary]{Items: items}
	if end := from + len(pageIDs); end < len(ranked) {
		next := relevancePrefix + strconv.Itoa(end)
		page.Next = &next
	}
	return page, nil
}

// summariesOf are the jobs with these ids, in this order.
func summariesOf(ctx context.Context, r Reader, order []uuid.UUID) ([]Summary, error) {
	cs := []clause{cond("j.id = any(?::uuid[])", pg.UUIDs(order))}
	// A job can close or be reposted between ranking and reading its details.
	cs = append(cs, mainT.visible(r)...)
	cs = append(cs, cond("j.status = 'open'"))
	rows, err := limited(ctx, where(selectSummaries(r), cs).Get[summaryRow])
	if err != nil {
		return nil, err
	}
	at := make(map[uuid.UUID]int, len(order))
	for i, id := range order {
		at[id] = i
	}
	slices.SortFunc(rows, func(a, b summaryRow) int { return at[a.ID] - at[b.ID] })
	items := make([]Summary, len(rows))
	for i, row := range rows {
		items[i] = row.summary(r.Now)
	}
	return items, nil
}

// headCache keeps the reranked head of recent searches (the order is
// worked out again for each page of a search, and the cross-encoder takes a
// few hundred milliseconds): keyed by the words and the head's jobs, at most
// headCacheMax of them, one dropped at random when it is full.
var headCache = struct {
	sync.Mutex
	order map[string][]uuid.UUID
}{order: map[string][]uuid.UUID{}}

const headCacheMax = 1000

// rerankFailing is set while the rerank server is failing, so a burst of
// failed searches logs once (cleared by the next that gets scores).
var rerankFailing atomic.Bool

var (
	// rerankSlots has a place for each search asking the rerank server now.
	rerankSlots = make(chan struct{}, rerankInFlight)
	// rerankMisses counts the server's misses in a row; rerankPausedUntil (unix
	// nanoseconds) is when the server is asked again after too many.
	rerankMisses      atomic.Int32
	rerankPausedUntil atomic.Int64
)

// rerankMissed counts a miss of the rerank server and pauses it after
// rerankBreakAfter in a row.
func rerankMissed() {
	if rerankMisses.Add(1) >= rerankBreakAfter {
		rerankMisses.Store(0)
		rerankPausedUntil.Store(time.Now().Add(rerankPause).UnixNano())
		slog.Warn("search_rerank_paused", "seconds", int(rerankPause.Seconds()))
	}
}

// rerankHead is ranked with its first rerankDepth jobs in the cross-encoder's
// order (blended with their fused one); ranked as it was when there is no
// rerank server, or it didn't answer in time.
func rerankHead(request context.Context, r Reader, ranked []uuid.UUID, words string, l *lane) []uuid.UUID {
	client := services.From(request).Rerank
	if client == nil {
		return ranked
	}
	head := ranked[:min(rerankDepth, len(ranked))]
	parts := make([]string, len(head))
	for i, id := range head {
		parts[i] = id.String()
	}
	key := words + "|" + strings.Join(parts, ",")
	headCache.Lock()
	cached, ok := headCache.order[key]
	headCache.Unlock()
	if ok {
		return slices.Concat(cached, ranked[len(head):])
	}

	// Not asked: the server is paused, busy with other searches, or this read
	// has too little time left to wait for it.
	if time.Now().UnixNano() < rerankPausedUntil.Load() {
		return ranked
	}
	select {
	case rerankSlots <- struct{}{}:
		defer func() { <-rerankSlots }()
	default:
		return ranked
	}
	started := time.Now()
	ctx, cancel := laneContext(request)
	ctx, cancelWait := context.WithTimeout(ctx, rerankWait)
	defer cancel()
	defer cancelWait()
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < rerankMinTime {
		return ranked
	}
	reordered, asked, err := reorder(ctx, client, r, head, words)
	l.took = time.Since(started)
	if err != nil {
		switch {
		case request.Err() != nil:
		case tookTooLong(err) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
			l.late = true
			logLate(l)
			rerankMissed()
		default:
			rerankMissed()
			if !rerankFailing.Swap(true) {
				slog.Warn("search_rerank_failed", "error", err.Error())
			}
		}
		return ranked
	}
	if asked {
		rerankMisses.Store(0)
		if rerankFailing.Swap(false) {
			slog.Info("search_rerank_back")
		}
	}
	l.hits = make([]hit, len(reordered))
	for i, id := range reordered {
		l.hits[i] = hit{id: id}
	}
	headCache.Lock()
	if len(headCache.order) >= headCacheMax {
		for old := range headCache.order {
			delete(headCache.order, old)
			break
		}
	}
	headCache.order[key] = reordered
	headCache.Unlock()
	return slices.Concat(reordered, ranked[len(head):])
}

// reorder is head with its English jobs in the order the cross-encoder and
// the fused order agree on: each job's place by the cross-encoder's score, and
// its place among the English jobs, blended by reciprocal rank (rerankWeight,
// rerankK). The cross-encoder reads English only, so a job in any other
// language is never scored: it keeps its place, and the English jobs take the
// places English jobs held. A head that is mostly not English (the search is
// not either) is left as it is, and nothing is asked of the server.
func reorder(ctx context.Context, client *embedding.Reranker, r Reader, head []uuid.UUID, words string) (order []uuid.UUID, asked bool, err error) {
	type textRow struct {
		ID          uuid.UUID `db:"id"`
		Title       string    `db:"title"`
		Description string    `db:"description"`
		Employer    string    `db:"employer"`
		Language    string    `db:"language"`
	}
	rows, err := limited(ctx, func(ctx context.Context) ([]textRow, error) {
		return db.Select[textRow](ctx, `
			select j.id, j.title, coalesce(j.description, '') as description, coalesce(e.name, '') as employer,
			       coalesce(j.language, '') as language
			from app.jobs j left join app.employers e on e.id = j.employer_id
			where j.id = any(?::uuid[])`, pg.UUIDs(head))
	})
	if err != nil {
		return nil, false, err
	}
	byID := make(map[uuid.UUID]textRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	// slots are the places in head of the English jobs; english their ids.
	var slots []int
	var english []uuid.UUID
	for i, id := range head {
		if byID[id].Language == "en" {
			slots = append(slots, i)
			english = append(english, id)
		}
	}
	if len(english) < 2 || float64(len(english)) < englishShare*float64(len(head)) {
		return head, false, nil
	}
	texts := make([]string, len(english))
	for i, id := range english {
		row := byID[id]
		text := strings.TrimSpace(row.Employer + " — " + embedding.Core(row.Title, row.Description, row.Employer))
		if runes := []rune(text); len(runes) > rerankTextMax {
			text = string(runes[:rerankTextMax])
		}
		texts[i] = text
	}
	scores, err := client.Scores(ctx, words, texts)
	if err != nil {
		return nil, true, err
	}
	byScore := make([]int, len(english))
	for i := range byScore {
		byScore[i] = i
	}
	slices.SortStableFunc(byScore, func(a, b int) int {
		switch {
		case scores[a] > scores[b]:
			return -1
		case scores[a] < scores[b]:
			return 1
		}
		return a - b
	})
	blend := make([]float64, len(english))
	for place, i := range byScore {
		blend[i] = rerankWeight/float64(rerankK+place+1) + 1/float64(rerankK+i+1)
	}
	byBlend := make([]int, len(english))
	for i := range byBlend {
		byBlend[i] = i
	}
	slices.SortStableFunc(byBlend, func(a, b int) int {
		switch {
		case blend[a] > blend[b]:
			return -1
		case blend[a] < blend[b]:
			return 1
		}
		return a - b
	})
	out := slices.Clone(head)
	for k, i := range byBlend {
		out[slots[k]] = english[i]
	}
	return out, true, nil
}

// relevanceCursor is the position a relevance cursor names (0 without one).
func relevanceCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	if !strings.HasPrefix(cursor, relevancePrefix) {
		return 0, otherSort()
	}
	n, err := strconv.Atoi(cursor[len(relevancePrefix):])
	if err != nil || n < 0 || n >= relevantMax {
		return 0, invalidCursor()
	}
	return n, nil
}

// wordsLane is the jobs holding the search words, best first.
func wordsLane(request context.Context, l *lane, cs []clause, search string) error {
	wq, ok := parseWords(search)
	if !ok {
		return nil
	}
	ctx, cancel := laneContext(request)
	defer cancel()
	started := time.Now()
	found, late, err := wordsRanking(ctx, cs, wq)
	hits := make([]hit, len(found))
	for i, id := range found {
		hits[i] = hit{id: id}
	}
	err = l.settle(request, hits, err, started)
	if late && !l.late {
		// Half the lane answered: used, but the list isn't kept (guestRanks).
		l.late = true
		logLate(l)
	}
	return err
}

// wordsRanking is the jobs matching cs and the words, best first: the jobs
// with every word in the title first, then those with every word anywhere
// (the title's matches are looked for apart, by the title's own index, since
// among a common word's tens of thousands of matches the newest 2,000 hold
// few of them), each group by ts_rank_cd. When no job holds every word, one
// that holds any is better than nothing. When one of the two reads runs out
// of time the other's jobs are the ranking, and late says so; an error only
// when neither found any in time.
func wordsRanking(ctx context.Context, cs []clause, wq wordsQuery) (_ []uuid.UUID, late bool, err error) {
	var titled, anywhere []uuid.UUID
	var titledErr, anywhereErr error
	// Its own time running out must not stop the other read.
	unlessLate := func(err error) error {
		if tookTooLong(err) {
			return nil
		}
		return err
	}
	err = task.Run(ctx,
		func(ctx context.Context) error {
			titled, titledErr = matchesRanked(ctx, cs, inTitle, wq.title, wq.all)
			return unlessLate(titledErr)
		},
		func(ctx context.Context) error {
			anywhere, anywhereErr = matchesRanked(ctx, cs, inText, wq.all, wq.all)
			return unlessLate(anywhereErr)
		},
	)
	if err != nil {
		return nil, false, err
	}
	if err = cmp.Or(titledErr, anywhereErr); err != nil && len(titled)+len(anywhere) == 0 {
		return nil, true, err
	}
	late = err != nil
	out := titled
	seen := make(map[uuid.UUID]bool, len(titled))
	for _, id := range titled {
		seen[id] = true
	}
	for _, id := range anywhere {
		if !seen[id] {
			out = append(out, id)
		}
	}
	if len(out) == 0 && wq.any != wq.all {
		out, err = matchesRanked(ctx, cs, inText, wq.any, wq.any)
		if err != nil {
			return nil, false, err
		}
	}
	return out[:min(len(out), relevantMax)], late, nil
}

// What a words query is read against, and how its matches are ranked: the
// title alone (jobs_title_words_idx, the same expression; ranked by
// ts_rank_cd over the title with its length counting, so "React Developer"
// comes before "Senior Staff Platform Engineer (React, remote, 6 month
// contract)": a title is short, so ranking it reads nothing else of the job),
// or the job's text and title together (jobs.search), not ranked, only newest
// first: a job's search vector is stored out of line (TOASTed), so ranking
// 500 of them read some 10,000 pages from disk (2.5 to 4.5 s cold on the main
// server, 2026-12-15). What the meaning lanes and the title tier don't give is
// the words' lowest tier anyway.
type readsFrom struct {
	where, rank string
	probe       int
}

var (
	inText  = readsFrom{where: "j.search", probe: textProbe}
	inTitle = readsFrom{
		where: "to_tsvector('simple', j.title)",
		rank:  "ts_rank_cd(to_tsvector('simple', j.title), to_tsquery('simple', ?), 2)",
		probe: titleProbe,
	}
)

// matchesRanked is the jobs matching cs and the tsquery match, at most
// relevantMax, best first by how they rank for the tsquery rank. Only a slice
// of the matches is ever read: the first from.probe the index gives (by the
// filters' own indexes, bitmap scans only, as the admin's job list does:
// Postgres guesses a word's count blindly and would otherwise walk the date
// index for a rare word). Never every match, however common the word: sorting
// the 72,000 jobs that say "python" by date read every one from disk (11 s on
// the main server, 2026-12-15), and the newest-first walk was slower still.
// A word with more matches than the slice is ranked among the slice; the
// meaning lanes (vectors) cover the rest.
func matchesRanked(ctx context.Context, cs []clause, from readsFrom, match, rank string) ([]uuid.UUID, error) {
	all := joined(slices.Concat(cs, []clause{cond(from.where+" @@ to_tsquery('simple', ?)", match)}))
	matches, err := db.TransactionValue(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		if err := limitStatements(ctx); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "set local enable_indexscan = off"); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "set local enable_seqscan = off"); err != nil {
			return nil, err
		}
		return db.Select[uuid.UUID](ctx,
			"select j.id from app.jobs j join crawl.feeds f on f.id = j.feed_id left join app.employers e on e.id = j.employer_id where "+
				all.sql+" limit ?", append(all.args, from.probe)...)
	})
	if err != nil || len(matches) == 0 {
		return nil, err
	}
	return limited(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		if from.rank == "" {
			return db.Select[uuid.UUID](ctx,
				"select j.id from app.jobs j where j.id = any(?::uuid[]) order by j.first_seen_at desc, j.id desc limit ?",
				pg.UUIDs(matches), relevantMax)
		}
		return db.Select[uuid.UUID](ctx,
			"select j.id from app.jobs j where j.id = any(?::uuid[]) order by "+from.rank+" desc, j.first_seen_at desc, j.id desc limit ?",
			pg.UUIDs(matches), rank, relevantMax)
	})
}

// embedFailing is set while the embedding server is failing, so a burst of
// failed searches logs once (cleared by the next search that gets a vector).
var embedFailing atomic.Bool

// meaningLanes are the jobs matching cs nearest to the words' meaning, by
// their title card and by their core; both empty when there is no embedding
// server, and late when it or the database didn't answer in time.
func meaningLanes(request context.Context, titles, cores *lane, cs []clause, words string) error {
	client := services.From(request).Embed
	if client == nil {
		return nil
	}
	ctx, cancel := laneContext(request)
	defer cancel()
	ctx, cancelBudget := context.WithTimeout(ctx, vectorBudget)
	defer cancelBudget()
	started := time.Now()
	wait, cancelWait := context.WithTimeout(ctx, embedWait)
	vector, err := client.Query(wait, words)
	cancelWait()
	if err != nil {
		if request.Err() != nil {
			return request.Err()
		}
		titles.took, cores.took = time.Since(started), time.Since(started)
		// A search without the embedding server is the words' lane alone;
		// told once per failure burst.
		if tookTooLong(err) || wait.Err() != nil {
			titles.late, cores.late = true, true
		}
		if !embedFailing.Swap(true) {
			slog.Warn("search_embed_failed", "error", err.Error())
		}
		return nil
	}
	if embedFailing.Swap(false) {
		slog.Info("search_embed_back")
	}
	read := func(l *lane, column string) func(context.Context) error {
		return func(ctx context.Context) error {
			readStarted := time.Now()
			hits, err := nearest(ctx, column, cs, vector)
			err = l.settle(request, hits, err, readStarted)
			l.took = time.Since(started)
			return err
		}
	}
	return task.Run(ctx, read(titles, "title_vec"), read(cores, "core_vec"))
}

// nearest is the jobs matching cs whose vector (column of app.job_vectors) is
// nearest the words' vector, with their distance. The index
// (embedding.BuildIndexes) holds each vector's binary quantization: it
// proposes nearCandidates jobs by Hamming distance, scanning on (iterative
// scan) until that many pass the filters, and those are ranked by exact
// cosine on the halfvec. Materialized, so the re-ranking can't be folded into
// the index scan's order.
func nearest(ctx context.Context, column string, cs []clause, v db.Vector) ([]hit, error) {
	all := joined(cs)
	type row struct {
		ID       uuid.UUID `db:"job_id"`
		Distance float64   `db:"distance"`
	}
	rows, err := db.TransactionValue(ctx, func(ctx context.Context) ([]row, error) {
		if err := limitStatements(ctx); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "set local hnsw.ef_search = "+strconv.Itoa(efSearch)); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "set local hnsw.iterative_scan = relaxed_order"); err != nil {
			return nil, err
		}
		args := append([]any{v}, all.args...)
		args = append(args, v, nearCandidates, relevantMax)
		return db.Select[row](ctx, `
			with near as materialized (
				select v.job_id, v.`+column+` <=> ?::halfvec(384) as distance
				from app.job_vectors v
				join app.jobs j on j.id = v.job_id
				join crawl.feeds f on f.id = j.feed_id
				left join app.employers e on e.id = j.employer_id
				where `+all.sql+`
				order by binary_quantize(v.`+column+`)::bit(384) <~> binary_quantize(?::halfvec(384))
				limit ?
			)
			select job_id, distance from near order by distance limit ?`, args...)
	})
	if err != nil {
		return nil, err
	}
	hits := make([]hit, len(rows))
	for i, row := range rows {
		hits[i] = hit{id: row.ID, distance: row.Distance}
	}
	return hits, nil
}

// weighted is a lane's ids, best first, with its weight in the fusion.
type weighted struct {
	ids    []uuid.UUID
	weight float64
}

// fuse is the lanes' weighted reciprocal rank fusion, best first, at most
// relevantMax; a tie goes to the job the earlier lane (the words, then the
// title, then the core) placed first, so the order is the same on every page.
func fuse(lanes ...weighted) []uuid.UUID {
	type scored struct {
		score float64
		first int // the earliest lane, then place, it was seen at
	}
	scores := map[uuid.UUID]*scored{}
	var order []uuid.UUID
	for lane, l := range lanes {
		for place, id := range l.ids {
			s, ok := scores[id]
			if !ok {
				s = &scored{first: lane*relevantMax + place}
				scores[id] = s
				order = append(order, id)
			}
			s.score += l.weight / float64(rrfK+place+1)
		}
	}
	slices.SortStableFunc(order, func(a, b uuid.UUID) int {
		sa, sb := scores[a], scores[b]
		switch {
		case sa.score > sb.score:
			return -1
		case sa.score < sb.score:
			return 1
		}
		return sa.first - sb.first
	})
	return order[:min(len(order), relevantMax)]
}

// LaneStats is how one lane of a relevance search went (Explain).
type LaneStats struct {
	Name string
	Took time.Duration
	// Late: the lane ran out of its time and was left out.
	Late bool
	// Found is what the lane returned; Kept what of it was fused (a vector
	// lane's cutoff, vectorKeep and vectorGap, drops the rest).
	Found, Kept int
	// Distances are a vector lane's cosine distance at its 1st, 10th, 50th and
	// 100th place, for tuning vectorGap.
	Distances []float64
}

// Explanation is a relevance search laid open for `search:eval`.
type Explanation struct {
	Lanes []LaneStats
	// Top is the fused list's first jobs.
	Top []Summary
}

// Explain runs the relevance search for q as List would, and says how each
// lane went. An error that is the search's own (ErrTooSlow) comes with what
// the lanes did.
func Explain(ctx context.Context, r Reader, q Query) (Explanation, error) {
	ctx, done := r.bound(ctx)
	var err error
	defer done(&err)
	f, err := currentEmployers(ctx, q.Filters)
	if err != nil {
		return Explanation{}, err
	}
	rel, err := rankRelevant(ctx, r, q, f, 0)
	var out Explanation
	for _, l := range rel.lanes {
		stats := LaneStats{Name: l.name, Took: l.took, Late: l.late, Found: len(l.hits), Kept: len(l.hits)}
		if l.name != "words" {
			stats.Kept = len(l.nearest())
			for _, place := range []int{0, 9, 49, 99} {
				if place < len(l.hits) {
					stats.Distances = append(stats.Distances, l.hits[place].distance)
				}
			}
		}
		out.Lanes = append(out.Lanes, stats)
	}
	if err != nil {
		return out, err
	}
	out.Top, err = summariesOf(ctx, r, rel.ranked[:min(len(rel.ranked), 10)])
	return out, err
}
