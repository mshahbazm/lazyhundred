package embedding

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
)

// A search reads the two binary indexes, then each candidate's halfvec and
// its job row: about 9,000 blocks a search. On the main server (4 GB) those
// 2.5 GB are pushed out of memory by everything else, and a search that finds
// them on disk spends over a second reading (measured 2026-12-15: 1.6 s cold
// against a deadline of 2 s). Prewarm reads them into the operating system's
// cache again; it is scheduled (commands/schedule.go) so a restart or a crawl
// burst costs no search the cold read.
var (
	// prewarmedIndexes are the two small binary indexes (630 MB), every search's
	// first read: the hourly schedule keeps only these warm.
	prewarmedIndexes = []string{"app.job_vectors_title_bq_idx", "app.job_vectors_core_bq_idx"}
	// The vectors themselves (about 2 GB) only with everything: after a restart,
	// by hand, since reading them each hour would push the jobs table's own
	// pages out of the cache the crawlers and the job pages need.
	prewarmedAll = append(slices.Clone(prewarmedIndexes), "app.job_vectors")
)

// Prewarm reads the vector indexes and the vectors into the operating
// system's cache (pg_prewarm, mode read, which never fills Postgres's own
// buffers at the cost of the crawler's pages): the indexes, and with everything
// the vectors too. told gets each relation's
// name and the blocks read. It needs the pg_prewarm extension, which a
// superuser creates once; without it the error says so.
func Prewarm(ctx context.Context, everything bool, told func(name string, blocks int64)) error {
	names := prewarmedIndexes
	if everything {
		names = prewarmedAll
	}
	for _, name := range names {
		// to_regclass is null for an index not built yet: nothing to read.
		blocks, err := db.Select[int64](ctx, "select pg_prewarm(to_regclass(?), 'read') where to_regclass(?) is not null", name, name)
		if err != nil {
			if strings.Contains(err.Error(), "pg_prewarm") {
				return fmt.Errorf("embedding: pg_prewarm is missing: as a superuser, `create extension pg_prewarm` in the database (%w)", err)
			}
			return err
		}
		if len(blocks) > 0 {
			told(name, blocks[0])
		}
	}
	return nil
}
