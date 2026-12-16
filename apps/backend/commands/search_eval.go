package commands

import (
	"context"
	"net/url"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/directory"
)

// SearchEval runs searches the way the job board does and shows each lane:
// how long it took, how much it found, how far its vector hits are, and the
// first jobs of the fused list. For tuning the search (directory/relevance.go
// constants) by eye on real data: run it on the main server, where the
// embedding server is reachable and the vectors are, before and after a change.
type SearchEval struct{}

func (*SearchEval) Name() string { return "search:eval" }
func (*SearchEval) Description() string {
	return "Run searches and show each lane's time, hits and the top jobs (search:eval react,frontend)"
}

// evalSearches are what runs without arguments: short ones as people type
// them, a spelling variant of one thing, a role outside tech, and a long one.
var evalSearches = []string{
	"react", "reactjs", "front end", "frontend developer", "python", "data analyst",
	"product designer", "nurse", "customer support", "senior backend engineer remote",
	"someone who builds web apps with react and typescript",
}

func (*SearchEval) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "SEARCHES", Description: "Searches, separated by commas (default: a fixed set)"}}
}

func (*SearchEval) Run(ctx context.Context, c *console.Console) error {
	searches := evalSearches
	if len(c.Args) > 0 {
		searches = nil
		for _, words := range strings.Split(c.Args[0], ",") {
			if words = strings.TrimSpace(words); words != "" {
				searches = append(searches, words)
			}
		}
	}
	// A reader with no time limit and no plan delay: the lanes' own times show.
	reader := directory.Reader{Fresh: true, Now: time.Now()}
	for _, words := range searches {
		query, err := directory.ParseQuery(url.Values{"q": {words}, "sort": {"relevance"}})
		if err != nil {
			return err
		}
		c.Infof("== %s", words)
		explained, err := directory.Explain(ctx, reader, query)
		for _, l := range explained.Lanes {
			c.Infof("  %-6s %5dms found %3d kept %3d late %-5t distance %v", l.Name, l.Took.Milliseconds(), l.Found, l.Kept, l.Late, roundAll(l.Distances))
		}
		if err != nil {
			c.Infof("  error: %v", err)
		}
		for i, job := range explained.Top {
			c.Infof("  %2d. %s — %s", i+1, strings.TrimSpace(job.Title), job.Employer.Name)
		}
	}
	return nil
}

func roundAll(values []float64) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		out[i] = float64(int(v*1000+0.5)) / 1000
	}
	return out
}
