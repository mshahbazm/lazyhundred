// Package audit is the truth audit: each day a random sample of the jobs we
// hold, per ATS, checked against the live source (is it still listed, do its
// links work, do its fields agree with an independent reference). It
// measures the jobs we hold, not how many of the world's jobs we hold.
package audit

import (
	"os"

	"app/crawl/config"
)

// Config is the truth audit's settings, from the environment (restart to change).
//
//	AUDIT_OPEN_PER_ATS     open jobs sampled per ATS each day (default 50)
//	AUDIT_CLOSED_PER_ATS   jobs closed here in the last AUDIT_CLOSED_DAYS sampled per ATS (default 10)
//	AUDIT_CLOSED_DAYS      how recently closed (default 7)
//	AUDIT_MAX_REQUESTS     requests one audit may make, all ATSs together (default 5000; the crawler makes
//	                       well over 100,000 a day; 20 ATSs × 60 jobs need about 2 requests a job, a job
//	                       page and an apply link, plus their list reads), checked per request. Each ATS gets
//	                       at least its even share (what earlier ones leave goes to later ones); an ATS whose
//	                       share runs out stops, and the board it stops in and its boards after aren't counted
//	AUDIT_CONCURRENCY      boards checked at once, one per ATS at a time (default 4)
//	AUDIT_KEEP_DAYS        runs older than this are deleted by the daily run (default 90)
//	AUDIT_ENABLED          0 = the crawler never runs the daily audit (crawl:audit still does)
type Config struct {
	OpenPerATS   int
	ClosedPerATS int
	ClosedDays   int
	KeepDays     int
	MaxRequests  int
	Concurrency  int
	Enabled      bool
}

// LoadConfig reads the AUDIT_* settings; a value that isn't a whole number in range is an error.
func LoadConfig() (Config, error) {
	c := Config{Enabled: os.Getenv("AUDIT_ENABLED") != "0"}
	for _, f := range []struct {
		key           string
		to            *int
		fallback, min int
	}{
		{"AUDIT_OPEN_PER_ATS", &c.OpenPerATS, 50, 1},
		{"AUDIT_CLOSED_PER_ATS", &c.ClosedPerATS, 10, 0},
		{"AUDIT_CLOSED_DAYS", &c.ClosedDays, 7, 1},
		{"AUDIT_KEEP_DAYS", &c.KeepDays, 90, 1},
		{"AUDIT_MAX_REQUESTS", &c.MaxRequests, 5000, 1},
		{"AUDIT_CONCURRENCY", &c.Concurrency, 4, 1},
	} {
		n, err := config.Int(f.key, f.fallback, f.min)
		if err != nil {
			return c, err
		}
		*f.to = n
	}
	return c, nil
}
