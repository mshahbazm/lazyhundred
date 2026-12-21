package directory

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"go.laravel.com/db"

	"app/embedding"
	"app/pg"
	"app/profile"
	"app/services"
)

// Only an ordered prefix is promoted. Every other matching job, including
// jobs still waiting for a vector, stays available in saved-search order.
// The prefix is the jobs close to the profile, not a fixed number: those no
// farther than matchGap (cosine distance) from the closest one, at most
// relevantMax. A plan may show fewer (plans.Limits.ProfileMatches).
// matchGap was set from match:eval on a real profile (2026-12-21, a software
// and AI engineer): the nearest job 0.056, the 50th 0.090 (still close: AI and
// platform engineering), the 100th 0.107 (customer engineering), the 250th
// 0.126 (customer success). 0.05 keeps about the first 100 there.
const (
	matchGap    = 0.05
	exactPool   = 5000
	matchPrefix = "m."
)

// closeMatches keeps the hits within matchGap of the closest (hits are
// closest first).
func closeMatches(hits []hit) []hit {
	for i, h := range hits {
		if h.distance > hits[0].distance+matchGap {
			return hits[:i]
		}
	}
	return hits
}

// Keep only IDs and positions in the reader's skill list in the cache.
// The key includes the account and the ordered skills. Every page still
// checks visibility before a skill name goes to the board.
// ids are the matches the reader's plan shows in full, best first; locked
// the ones still in Early Access for them (Free), shown as locked previews.
type profileRanking struct {
	ids    []uuid.UUID
	locked []uuid.UUID
	hits   map[uuid.UUID][]int
}

// ready: the profile was ranked (an empty ranking is no profile, or no ranking).
func (p profileRanking) ready() bool { return len(p.ids)+len(p.locked) > 0 }

var matches = newSharedCache[profileRanking](10*time.Minute, 6*time.Second, 2000)

// recommendations ranks the open jobs matching base (the filters, any plan
// delay left out: the jobs a Free plan holds back are matches too, shown
// locked) by closeness to the reader's profile.
func recommendations(ctx context.Context, r Reader, q Query, base []clause, country string) (profileRanking, []string, error) {
	client := services.From(ctx).Embed
	if client == nil {
		return profileRanking{}, nil, nil
	}
	p, err := profile.Find(ctx, r.ID)
	if err != nil || p == nil {
		return profileRanking{}, nil, err
	}
	in := profileInput(p.Data)
	if in.full == "" {
		return profileRanking{}, nil, nil
	}
	// When the reader hasn't chosen another location, put jobs open
	// to their home country first. Explicit filters always win.
	if country != "" && q.From == "" && len(q.Location)+len(q.Country)+len(q.Region) == 0 && q.City == "" {
		base = append(slices.Clone(base), cond("j.applicant_locations && ?::text[]", textArray(applicantTokens(country))))
	}
	base = append(slices.Clone(base), cond(mainT.postedAt()+" <= ?", r.Now))
	profileKey := in.key(r.ID)
	key := profileKey + "|" + strconv.FormatBool(r.Fresh) + "|" + country + "|" + q.key()
	ranked, err := matches.get(ctx, key, func(ctx context.Context) (profileRanking, error) {
		v, err := in.vector(ctx, client, profileKey)
		if err != nil {
			return profileRanking{}, err
		}
		near, err := profileCandidates(ctx, base, v)
		if err != nil || len(near) == 0 {
			return profileRanking{}, err
		}
		candidates := ids(closeMatches(near))
		var hits map[uuid.UUID][]int
		if len(in.skills) > 0 {
			hits = make(map[uuid.UUID][]int)
			// If the description reads run out of time, keep the semantic
			// order instead of losing personalization for the whole page.
			if err := rankSkills(ctx, candidates, in.skills, hits); err != nil {
				if !tookTooLong(err) {
					return profileRanking{}, err
				}
				hits = nil
			}
		}
		return splitLocked(ctx, r, demoteStale(ctx, r, candidates), hits)
	})
	return ranked, in.skills, err
}

// splitLocked parts the ranked jobs into those the reader's plan shows and
// those it holds back (posted after its cutoff), each keeping its order.
func splitLocked(ctx context.Context, r Reader, ranked []uuid.UUID, hits map[uuid.UUID][]int) (profileRanking, error) {
	if r.Fresh {
		return profileRanking{ids: ranked, hits: hits}, nil
	}
	held, err := limited(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		return db.Select[uuid.UUID](ctx, "select j.id from app.jobs j where j.id = any(?::uuid[]) and "+
			mainT.postedAt()+" > ?", pg.UUIDs(ranked), r.cutoff())
	})
	if err != nil {
		return profileRanking{}, err
	}
	out := profileRanking{hits: hits}
	for _, id := range ranked {
		if slices.Contains(held, id) {
			out.locked = append(out.locked, id)
		} else {
			out.ids = append(out.ids, id)
		}
	}
	return out, nil
}

// lockedMatches are the jobs a Free reader's "for you" previews may show:
// their profile matches still in Early Access, newest first. ok is false
// when there is no ranking (no profile yet, or it failed): then the previews
// are every new job, as without "for you".
func lockedMatches(ctx context.Context, r Reader, q Query) (ids []uuid.UUID, ok bool) {
	f, err := currentEmployers(ctx, q.Filters)
	if err != nil {
		return nil, false
	}
	q.Filters = f
	_, country, err := forYouCountry(ctx, r, q)
	if err != nil {
		return nil, false
	}
	ranking, _, err := recommendations(ctx, r, q, matching(r, f, true), country)
	if err != nil || !ranking.ready() {
		return nil, false
	}
	return ranking.locked, true
}

// A selective filter (e.g. remote tech jobs open to a small country) can
// exhaust HNSW's scan before it finds even a page. Score these sets exactly.
// For broad filters use the same indexed retrieval as meaning search.
// The hits are closest first, each with its distance from the profile.
func profileCandidates(ctx context.Context, base []clause, v db.Vector) ([]hit, error) {
	all := joined(base)
	pool, err := limited(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		return db.Select[uuid.UUID](ctx, `
			select j.id from app.jobs j join crawl.feeds f on f.id = j.feed_id
			left join app.employers e on e.id = j.employer_id
			where `+all.sql+` limit ?`, append(all.args, exactPool+1)...)
	})
	if err != nil || len(pool) == 0 {
		return nil, err
	}
	if len(pool) > exactPool {
		// A cold index may spend the entire request reading from disk.
		// Reserve time for exact scoring of the filtered sample we already
		// have if HNSW runs late or exhausts its scan without a match.
		budget := 3 * time.Second
		if deadline, ok := ctx.Deadline(); ok {
			budget = min(budget, time.Until(deadline)-2*time.Second)
		}
		if budget > stopEarly {
			scan, cancel := context.WithTimeout(ctx, budget)
			hits, err := nearest(scan, "core_vec", append(slices.Clone(base), cond("v.model = ?", embedding.Model)), v)
			cancel()
			if err != nil && !tookTooLong(err) {
				return nil, err
			}
			if len(hits) > 0 {
				return hits, nil
			}
		}
		// Bound the extra random reads on an already busy server.
		pool = pool[:nearCandidates]
	}
	type row struct {
		ID       uuid.UUID `db:"job_id"`
		Distance float64   `db:"distance"`
	}
	rows, err := limited(ctx, func(ctx context.Context) ([]row, error) {
		return db.Select[row](ctx, `
			select job_id, core_vec <=> ?::halfvec(384) as distance from app.job_vectors
			where job_id = any(?::uuid[]) and model = ?
			order by distance, job_id limit ?`, v, pg.UUIDs(pool), embedding.Model, relevantMax)
	})
	hits := make([]hit, len(rows))
	for i, row := range rows {
		hits[i] = hit{id: row.ID, distance: row.Distance}
	}
	return hits, err
}

// Exact phrases preserve punctuation in skills such as C++ and Node.js.
// Don't credit Java for JavaScript, or Go for MongoDB.
func mentions(text, skill string) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }
	for from := 0; from < len(text); {
		at := strings.Index(text[from:], skill)
		if at < 0 {
			return false
		}
		at += from
		left, _ := utf8.DecodeLastRuneInString(text[:at])
		right, _ := utf8.DecodeRuneInString(text[at+len(skill):])
		if !word(left) && !word(right) {
			return true
		}
		from = at + len(skill)
	}
	return false
}

// A skill counts once per posting. Give uncommon matches more weight, then
// combine ranks, not raw scores (cosine and skill counts have different scales).
func rankSkills(ctx context.Context, ranked []uuid.UUID, skills []string, hits map[uuid.UUID][]int) error {
	type job struct {
		ID   uuid.UUID `db:"id"`
		Text string    `db:"body"`
	}
	rows, err := limited(ctx, func(ctx context.Context) ([]job, error) {
		return db.Select[job](ctx, `
			select id, concat_ws(' ', title, array_to_string(skills, ' '), left(description,13000)) as body
			from app.jobs where id = any(?::uuid[])`, pg.UUIDs(ranked))
	})
	if err != nil {
		return err
	}
	for i := range rows {
		rows[i].Text = strings.ToLower(rows[i].Text)
	}
	score := make(map[uuid.UUID]float64, len(rows))
	for index, skill := range skills {
		skill = strings.ToLower(skill)
		if err := ctx.Err(); err != nil {
			return err
		}
		var matched []uuid.UUID
		for _, row := range rows {
			if mentions(row.Text, skill) {
				matched = append(matched, row.ID)
			}
		}
		weight := min(4, math.Log(float64(len(rows)+1)/float64(len(matched)+1)))
		for _, id := range matched {
			score[id] += weight
			if weight > 0 && len(hits[id]) < 3 {
				hits[id] = append(hits[id], index)
			}
		}
	}
	bySkill := slices.Clone(ranked)
	slices.SortStableFunc(bySkill, func(a, b uuid.UUID) int { return cmp.Compare(score[b], score[a]) })
	combined := make(map[uuid.UUID]float64, len(ranked))
	for i, id := range ranked {
		combined[id] = 0.7 / (20 + float64(i+1))
	}
	// All ties (especially jobs with zero hits) share their mean rank.
	for i := 0; i < len(bySkill); {
		end := i + 1
		for end < len(bySkill) && score[bySkill[end]] == score[bySkill[i]] {
			end++
		}
		rank := float64(i+1+end) / 2
		for _, id := range bySkill[i:end] {
			combined[id] += 0.3 / (20 + rank)
		}
		i = end
	}
	slices.SortStableFunc(ranked, func(a, b uuid.UUID) int { return cmp.Compare(combined[b], combined[a]) })
	return nil
}

// MatchExplanation is how far a profile's nearest open jobs are (cosine
// distance, nearest first, at most relevantMax) with their titles, and how
// many matchGap keeps: for tuning the gap by eye (match:eval).
type MatchExplanation struct {
	Distances []float64
	Titles    []string
	Kept      int
}

// ExplainMatches finds a person's nearest jobs as "for you" does, open to
// their saved country when they have one, with no other filter or plan.
func ExplainMatches(ctx context.Context, userID uuid.UUID) (MatchExplanation, error) {
	client := services.From(ctx).Embed
	if client == nil {
		return MatchExplanation{}, nil
	}
	p, err := profile.Find(ctx, userID)
	if err != nil || p == nil {
		return MatchExplanation{}, err
	}
	in := profileInput(p.Data)
	if in.full == "" {
		return MatchExplanation{}, nil
	}
	r := Reader{ID: userID, Fresh: true, Now: time.Now()}
	base := matching(r, Filters{}, true)
	if search, err := savedSearch(ctx, userID); err == nil && isCountry(search.Country) {
		base = append(base, cond("j.applicant_locations && ?::text[]", textArray(applicantTokens(search.Country))))
	}
	v, err := in.vector(ctx, client, in.key(userID))
	if err != nil {
		return MatchExplanation{}, err
	}
	near, err := profileCandidates(ctx, base, v)
	if err != nil || len(near) == 0 {
		return MatchExplanation{}, err
	}
	type titled struct {
		ID    uuid.UUID `db:"id"`
		Title string    `db:"title"`
	}
	rows, err := db.Select[titled](ctx, "select id, title from app.jobs where id = any(?::uuid[])", pg.UUIDs(ids(near)))
	if err != nil {
		return MatchExplanation{}, err
	}
	title := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		title[row.ID] = row.Title
	}
	out := MatchExplanation{Kept: len(closeMatches(near))}
	for _, h := range near {
		out.Distances = append(out.Distances, h.distance)
		out.Titles = append(out.Titles, title[h.id])
	}
	return out, nil
}
