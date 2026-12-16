package commands

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/crawl/audit"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/logline"
)

var auditCommands = []laravel.Command{&CrawlAudit{}}

// CrawlAudit runs the truth audit now (the crawler runs one a day by itself).
// A new run; crawl:stats shows each ATS's latest finished one. Settings: AUDIT_* (crawl/audit/config.go).
type CrawlAudit struct {
	only string
}

func (*CrawlAudit) Name() string { return "crawl:audit" }
func (*CrawlAudit) Description() string {
	return "Run the truth audit now: sample held jobs per ATS and check them against the live source"
}

func (a *CrawlAudit) Flags(flags *flag.FlagSet) {
	flags.StringVar(&a.only, "only", "", "Audit only these ATSs (comma-separated `ats,…`)")
}

func (a *CrawlAudit) Run(ctx context.Context, c *console.Console) error {
	var only []job.ATS
	if a.only != "" {
		for _, s := range strings.Split(a.only, ",") {
			id := job.ATS(strings.TrimSpace(s))
			if !slices.Contains(job.AllATS, id) {
				return fmt.Errorf("unknown ATS: %s", id)
			}
			only = append(only, id)
		}
	}
	cfg, err := audit.LoadConfig()
	if err != nil {
		return err
	}
	// A client of its own with the crawler's default settings (the TypeScript audit's createHttp()).
	s, err := audit.Run(ctx, fetch.New(fetch.Config{}), cfg, only, logline.Write)
	if err != nil {
		return err
	}
	if s.Cut {
		c.Line("stopped at AUDIT_MAX_REQUESTS: the boards left were not checked or counted")
	}
	c.Line("results: crawl:stats (accuracy section)")
	return nil
}
