package commands

import (
	"context"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"uuid"

	"app/directory"
)

// MatchEval shows how close a person's nearest jobs are to their profile:
// the distance at a few places, how many the "for you" gap keeps, and the
// job titles around those places. For tuning directory.matchGap by eye on
// real data: run it on the main server, where the embedding server is.
type MatchEval struct{}

func (*MatchEval) Name() string { return "match:eval" }
func (*MatchEval) Description() string {
	return "Show how close a person's nearest jobs are to their profile (match:eval <email>)"
}

func (*MatchEval) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The person's email address"}}
}

func (*MatchEval) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 {
		return fmt.Errorf("give an email address")
	}
	found, err := db.Select[uuid.UUID](ctx, "select id from app.users where lower(email) = lower(?)", strings.TrimSpace(c.Args[0]))
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return fmt.Errorf("no such person")
	}
	m, err := directory.ExplainMatches(ctx, found[0])
	if err != nil {
		return err
	}
	if len(m.Distances) == 0 {
		c.Infof("no matches (no profile text, or no embedding server)")
		return nil
	}
	c.Infof("nearest %d, kept by the gap %d", len(m.Distances), m.Kept)
	for _, place := range []int{1, 10, 20, 50, 100, 150, 200, 250, 300} {
		if place <= len(m.Distances) {
			i := place - 1
			c.Infof("  %3d. %.3f  %s", place, m.Distances[i], strings.TrimSpace(m.Titles[i]))
		}
	}
	return nil
}
