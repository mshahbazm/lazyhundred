package directory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"go.laravel.com/db"

	"app/embedding"
	"app/profile"
	"app/resumes"
)

// Read only professional fields. In particular, never embed the whole account
// document (identity, photo, links, application answers and contact details).
type matchProfile struct {
	Headline string          `json:"headline"`
	Summary  string          `json:"summary"`
	Skills   []profile.Skill `json:"skills"`
	Work     []profile.Work  `json:"work"`
}

type matchInput struct {
	full, brief string
	skills      []string
}

func clipped(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	r := []rune(text)
	if len(r) <= limit {
		return text
	}
	text = string(r[:limit])
	if i := strings.LastIndexAny(text, " \n"); i > len(text)*3/4 {
		text = text[:i]
	}
	return text
}

// The brief gives the two most detailed roles room even on a long CV.
// Keep the full work history in its original order for the other embedding.
func profileInput(data json.RawMessage) matchInput {
	var p matchProfile
	if json.Unmarshal(data, &p) != nil {
		return matchInput{}
	}
	var in matchInput
	seen := map[string]bool{}
	for _, s := range p.Skills {
		name := strings.TrimSpace(s.Name)
		key := strings.ToLower(name)
		if !seen[key] && utf8.RuneCountInString(name) >= 2 && len(name) <= 120 {
			seen[key] = true
			in.skills = append(in.skills, name)
			if len(in.skills) == 150 {
				break
			}
		}
	}
	header := strings.TrimSpace(p.Headline + "\n" + p.Summary)
	var jobs []string
	for _, w := range p.Work {
		job := strings.TrimSpace(w.Title + "\n" + strings.Join(w.Highlights, "\n") + "\n" + strings.Join(w.Skills, ", "))
		if job != "" {
			jobs = append(jobs, job)
		}
	}
	in.full = resumes.RedactContacts(clipped(strings.TrimSpace(header+"\n"+strings.Join(jobs, "\n")+"\n"+strings.Join(in.skills, ", ")), 12000))
	slices.SortStableFunc(jobs, func(a, b string) int { return utf8.RuneCountInString(b) - utf8.RuneCountInString(a) })
	brief := clipped(header, 800)
	for _, job := range jobs[:min(2, len(jobs))] {
		brief += "\n" + clipped(job, 360)
	}
	in.brief = resumes.RedactContacts(brief)
	return in
}

// Cache only the vector, by account and a digest of the actual inputs. Changes
// from any client or CV import take effect on the next read. No profile text
// goes into the search-word cache, the crawler database role or a queue.
var profileVectors = newSharedCache[db.Vector](24*time.Hour, 3*time.Second, 4000)

func (in matchInput) key(id uuid.UUID) string {
	return fmt.Sprintf("%s:%x", id, sha256.Sum256([]byte(in.full+"\x00"+in.brief+"\x00"+strings.Join(in.skills, "\x00"))))
}

func (in matchInput) vector(ctx context.Context, client *embedding.Client, key string) (db.Vector, error) {
	return profileVectors.get(ctx, key, func(ctx context.Context) (db.Vector, error) {
		texts := []string{in.full}
		if in.brief != "" && in.brief != in.full {
			texts = append(texts, in.brief)
		}
		vectors, err := client.Embed(ctx, texts)
		if err != nil {
			return nil, err
		}
		// TEI returns unit vectors. Cosine with their mean has the same
		// ordering as averaging the two cosines, with one index search.
		v := vectors[0]
		if len(vectors) == 2 {
			for i := range v {
				v[i] = (v[i] + vectors[1][i]) / 2
			}
		}
		return v, nil
	})
}

// ReadyForMatching uses exactly the professional text the ranker sees.
// A saved document with only contact details or preferences isn't enough.
func ReadyForMatching(data json.RawMessage) bool {
	return profileInput(data).full != ""
}

// MatchSetup tells the board whether to offer a CV upload. Send just the
// next step to the browser, never the profile or CV. A manually written
// profile counts exactly when the ranker can use it.
func MatchSetup(ctx context.Context, userID uuid.UUID) (string, error) {
	p, err := profile.Find(ctx, userID)
	if err != nil || (p != nil && ReadyForMatching(p.Data)) {
		return "", err
	}
	// Only the first CV becomes the default. A generated CV doesn't tell
	// us anything about the progress of an uploaded one.
	type state struct {
		HasCV  bool    `db:"has_cv"`
		Status *string `db:"status"`
	}
	rows, err := db.Select[state](ctx, `
		select exists (select 1 from app.resumes where user_id = ?) as has_cv,
		(select status from app.resumes where user_id = ? and source = 'uploaded' and status is not null
		order by created_at desc, id desc limit 1) as status`, userID, userID)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	if !rows[0].HasCV {
		return "first", nil
	}
	if rows[0].Status == nil {
		return "upload", nil
	}
	return *rows[0].Status, nil
}
