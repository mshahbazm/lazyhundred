package commands

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/crawl/discover"
	"app/crawl/job"
	"app/crawl/logline"
)

var discoverCommands = []laravel.Command{&CrawlDiscover{}, &Discoverer{}}

// CrawlDiscover finds companies and adds their boards to crawl.feeds:
//
//	crawl:discover <way…> [--only ats,ats] [--dry] [way flags]
//
// Each found board is saved with the way as its found_via. Existing feeds are
// left as they are, so every way is safe to rerun.
type CrawlDiscover struct {
	only  string
	dry   bool
	flags map[string]string
}

func (*CrawlDiscover) Name() string { return "crawl:discover" }
func (*CrawlDiscover) Description() string {
	return "Find companies and add their job boards to the crawl list"
}
func (*CrawlDiscover) Signals() []os.Signal { return console.ShutdownSignals() }

func (*CrawlDiscover) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "way", Description: "common_crawl, job_text, careers_page, ats_directory or stapply (none: list them)", Many: true}}
}

func (d *CrawlDiscover) Flags(flags *flag.FlagSet) {
	flags.StringVar(&d.only, "only", "", "Only these ATSs (comma-separated)")
	flags.BoolVar(&d.dry, "dry", false, "Write nothing: count what would be new")
	d.flags = map[string]string{}
	for _, name := range discover.WayFlags {
		flags.Func(name, "A way's own flag (see the list of ways)", func(v string) error {
			d.flags[name] = v
			return nil
		})
	}
}

func (d *CrawlDiscover) Run(ctx context.Context, c *console.Console) error {
	var ways []discover.Way
	for _, w := range c.Args {
		i := slices.IndexFunc(discover.Ways, func(x discover.Way) bool { return string(x.Name) == w })
		if i < 0 {
			return fmt.Errorf("unknown way: %s", w)
		}
		ways = append(ways, discover.Ways[i])
	}
	var only map[job.ATS]bool
	if d.only != "" {
		only = map[job.ATS]bool{}
		for _, s := range strings.Split(d.only, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if !slices.Contains(job.AllATS, job.ATS(s)) {
				return fmt.Errorf("unknown ATS in --only: %s", s)
			}
			only[job.ATS(s)] = true
		}
	}
	if len(ways) == 0 {
		c.Line("usage: crawl:discover <way…> [--only ats,ats] [--dry]\n\nways:")
		for _, w := range discover.Ways {
			c.Linef("  %-14s %s", w.Name, w.About)
		}
		return console.Exit(1)
	}

	// Ctrl-C stops a way after the item in hand (a second one quits at once).
	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-c.Signals
		cancel()
		<-c.Signals
		os.Exit(130)
	}()

	for _, way := range ways {
		dry := ""
		if d.dry {
			dry = " (dry run: nothing is written)"
		}
		c.Linef("\n%s%s", way.Name, dry)
		saver, err := discover.NewFeedSaver(way.Name, d.dry, only)
		if err != nil {
			return err
		}
		run := &discover.Run{
			Dry:   d.dry,
			Only:  only,
			Flag:  func(name string) string { return d.flags[strings.TrimPrefix(name, "--")] },
			Stop:  stop,
			Save:  saver.Save,
			Total: saver.Total,
			Out:   c.Stdout(),
			Err:   os.Stderr,
		}
		// The database work runs on ctx, which a stop doesn't end: the item in hand is still saved.
		if err := way.Run(ctx, run); err != nil {
			return err
		}
		c.Linef("%s, crawl.feeds:\n%s", way.Name, saver.Report())
	}
	return nil
}

// Discoverer runs scheduled company discovery (crawl/discover/scheduler.go)
// until stopped: `discoverer [--once [job…]]`.
type Discoverer struct {
	once bool
}

func (*Discoverer) Name() string { return "discoverer" }
func (*Discoverer) Description() string {
	return "Find companies on a schedule, one job at a time, in quiet hours"
}
func (*Discoverer) LongRunning() bool    { return true }
func (*Discoverer) Signals() []os.Signal { return console.ShutdownSignals() }

func (*Discoverer) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "job", Description: "With --once: the jobs to run (none: all)", Many: true}}
}

func (d *Discoverer) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&d.once, "once", false, "Make the named jobs (or all) due now, run what the gate allows, then exit")
}

func (d *Discoverer) Run(ctx context.Context, c *console.Console) error {
	cfg, err := discover.LoadConfig()
	if err != nil {
		return err
	}
	// A stop (SIGTERM on a deploy) cuts the job in hand short, in-flight
	// requests too, and saves its cursor; a second one quits at once.
	stop, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		sig := <-c.Signals
		discoverLog("stopping", sig)
		cancel(discover.ErrStopped)
		<-c.Signals
		os.Exit(1)
	}()
	return discover.Daemon(ctx, stop, cfg, d.once, c.Args, c.Stdout())
}

func discoverLog(event string, sig os.Signal) {
	name := sig.String()
	switch sig {
	case os.Interrupt:
		name = "SIGINT"
	case syscall.SIGTERM:
		name = "SIGTERM"
	}
	logline.Write(event, map[string]any{"worker": "discover", "signal": name})
}
