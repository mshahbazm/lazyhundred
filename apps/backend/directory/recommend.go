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
const (
	matchCount  = 100
	exactPool   = 5000
	matchPrefix = "m."
)

// Keep only IDs and positions in the reader's skill list in the cache.
// The key includes the account and the ordered skills. Every page still
// checks visibility before a skill name goes to the board.
type profileRanking struct {
	ids  []uuid.UUID
	hits map[uuid.UUID][]int
}

var matches = newSharedCache[profileRanking](10*time.Minute, 6*time.Second, 2000)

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
	profileKey := in.key(r.ID)
	key := profileKey + "|" + strconv.FormatBool(r.Fresh) + "|" + country + "|" + q.key()
	ranked, err := matches.get(ctx, key, func(ctx context.Context) (profileRanking, error) {
		v, err := in.vector(ctx, client, profileKey)
		if err != nil {
			return profileRanking{}, err
		}
		candidates, err := profileCandidates(ctx, base, v)
		if err != nil || len(candidates) == 0 {
			return profileRanking{}, err
		}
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
		candidates = demoteStale(ctx, r, candidates)
		promoted := candidates[:min(len(candidates), matchCount)]
		for _, id := range candidates[len(promoted):] {
			delete(hits, id)
		}
		return profileRanking{ids: promoted, hits: hits}, nil
	})
	return ranked, in.skills, err
}

// A selective filter (e.g. remote tech jobs open to a small country) can
// exhaust HNSW's scan before it finds even a page. Score these sets exactly.
// For broad filters use the same indexed retrieval as meaning search.
func profileCandidates(ctx context.Context, base []clause, v db.Vector) ([]uuid.UUID, error) {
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
				return ids(hits), nil
			}
		}
		// Bound the extra random reads on an already busy server.
		pool = pool[:nearCandidates]
	}
	return limited(ctx, func(ctx context.Context) ([]uuid.UUID, error) {
		return db.Select[uuid.UUID](ctx, `
			select job_id from app.job_vectors where job_id = any(?::uuid[]) and model = ?
			order by core_vec <=> ?::halfvec(384), job_id limit ?`, pg.UUIDs(pool), embedding.Model, v, relevantMax)
	})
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
