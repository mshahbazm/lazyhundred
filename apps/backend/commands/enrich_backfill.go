package commands

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"slices"
	"time"

	"go.laravel.com/console"

	"app/enrich"
	"app/services"
)

// EnrichBackfill fills in company details for the employers we already have,
// now, instead of waiting for the enricher's rounds: the same steps (facts,
// then homepages, then the industry call), each run until nothing is due or
// --limit employers were done. Resumable: what is due is kept in
// app.employers. Paced like the enricher.
//
// --missing-logo: the homepage step reads every company with a website and
// no logo (not read in the last day), due or not, to find a logo or its icon
// now; with --only homepage. --dry writes nothing: counts what is due, reads
// one batch of homepages and shows what they say, and shows what one batch
// of industry calls would read.
type EnrichBackfill struct {
	limit       int
	only        string
	missingLogo bool
	dry         bool
}

var enrichSteps = []string{"facts", "homepage", "industry"}

func (*EnrichBackfill) Name() string { return "enrich:backfill" }
func (*EnrichBackfill) Description() string {
	return "Fill in company details now: job facts, homepages, industry"
}

func (b *EnrichBackfill) Flags(f *flag.FlagSet) {
	f.IntVar(&b.limit, "limit", 0, "Stop each step after this many `employers` (0: all due)")
	f.StringVar(&b.only, "only", "", "Run one `step`: facts, homepage or industry")
	f.BoolVar(&b.missingLogo, "missing-logo", false, "Read every company with a website and no logo (with --only homepage)")
	f.BoolVar(&b.dry, "dry", false, "Write nothing: count what is due and show one batch")
}

func (b *EnrichBackfill) Run(ctx context.Context, c *console.Console) error {
	if b.limit < 0 {
		return fmt.Errorf("--limit must be a whole number above 0")
	}
	steps := enrichSteps
	if b.only != "" {
		if !slices.Contains(enrichSteps, b.only) {
			return fmt.Errorf("--only must be one of facts, homepage, industry")
		}
		steps = []string{b.only}
	}
	if b.missingLogo && b.only != "homepage" {
		return fmt.Errorf("--missing-logo goes with --only homepage")
	}
	limit := b.limit
	if limit == 0 {
		limit = math.MaxInt
	}
	s := services.From(ctx)
	e := enrich.New(s.Enrich, s.AI)
	for _, step := range steps {
		var err error
		switch step {
		case "facts":
			err = b.facts(ctx, c, limit)
		case "homepage":
			err = b.homepages(ctx, c, e, limit)
		case "industry":
			err = b.industries(ctx, c, e, limit)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (b *EnrichBackfill) facts(ctx context.Context, c *console.Console, limit int) error {
	due, err := enrich.CountFactsDue(ctx)
	if err != nil {
		return err
	}
	c.Linef("\nfacts from jobs: %d employers due", due)
	if b.dry {
		return nil
	}
	for done := 0; done < limit; {
		n, err := enrich.RefreshFacts(ctx, min(enrich.FactsBatch, limit-done))
		if err != nil || n == 0 {
			return err
		}
		done += n
		c.Linef("  %d counted", done)
	}
	return nil
}

func (b *EnrichBackfill) homepages(ctx context.Context, c *console.Console, e *enrich.Enricher, limit int) error {
	pick := enrich.Pick{MissingLogo: b.missingLogo}
	due, err := enrich.CountHomepagesDue(ctx, e.Cfg, pick)
	if err != nil {
		return err
	}
	which := "due"
	if b.missingLogo {
		which = "with a website and no logo"
	}
	c.Linef("\nhomepages: %d employers %s", due, which)
	var done, read, logos, icons, boards int
	started := time.Now()
	for done < limit {
		results, err := e.ReadHomepages(ctx, min(e.HomepageBatch(), limit-done), pick, b.dry)
		if err != nil || len(results) == 0 {
			return err
		}
		done += len(results)
		for _, r := range results {
			if r.Read {
				read++
			}
			if r.Facts != nil && r.Facts.Logo != "" {
				logos++
			}
			if r.Icon != "" {
				icons++
			}
			boards += r.Boards
		}
		if b.dry {
			for _, r := range results {
				if !r.Read {
					c.Linef("  %s: unread (%s)", r.Domain, r.Error)
					continue
				}
				shown, _ := json.Marshal(struct {
					*enrich.HomepageFacts
					Icon string `json:"icon,omitempty"`
				}{r.Facts, r.Icon})
				c.Linef("  %s: %s", r.Domain, shown)
			}
			return nil
		}
		perMinute := float64(done) / time.Since(started).Minutes()
		c.Linef("  %d looked at, %d read, %d logos, %d icons, %d boards found on careers pages (%.0f/min)", done, read, logos, icons, boards, perMinute)
	}
	return nil
}

func (b *EnrichBackfill) industries(ctx context.Context, c *console.Console, e *enrich.Enricher, limit int) error {
	due, err := enrich.CountIndustryDue(ctx)
	if err != nil {
		return err
	}
	off := ""
	if e.AI == nil {
		off = " (not asked: " + e.AIOff + ")"
	}
	c.Linef("\nindustry: %d employers due%s", due, off)
	if e.AI == nil && !b.dry {
		return nil
	}
	var done, failed int
	for done < limit {
		results, err := e.ClassifyCompanies(ctx, e.AI, min(e.IndustryBatch(), limit-done), b.dry)
		if err != nil || len(results) == 0 {
			return err
		}
		done += len(results)
		if b.dry {
			chars := 0
			for _, r := range results {
				in, _ := json.Marshal(r.Input)
				chars += len([]rune(string(in)))
			}
			example, _ := json.Marshal(results[0].Input)
			c.Linef("  one batch would read ~%d tokens of data per company, e.g.:", int(math.Round(float64(chars)/float64(len(results))/4)))
			c.Linef("  %s", clipRunes(string(example), 600))
			return nil
		}
		for _, r := range results {
			if r.Failed {
				failed++
				continue
			}
			line := "—"
			if r.Industry != nil {
				line = *r.Industry
			}
			if r.Kind != nil {
				line += ", " + *r.Kind
			}
			c.Linef("  %s: %s", r.Name, line)
		}
		c.Linef("  %d asked, %d failed", done, failed)
	}
	return nil
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
