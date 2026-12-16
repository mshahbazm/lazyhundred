package discover

// Common Crawl's URL index: every board URL it has seen on each ATS host.
// `common_crawl [--snapshots N]` (the newest N monthly snapshots, default 3).
// Safe to rerun. The scheduler instead keeps the ids of the snapshots it has
// read and reads only new ones (about one a month).

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"app/crawl/fetch"
	"app/crawl/shapes"
)

const ccIndex = "https://index.commoncrawl.org"

// The index server throttles hard per IP: one request at a time, slowly.
const ccGap = 2 * time.Second

// Snapshot is one monthly crawl the index serves.
type Snapshot struct {
	ID     string `json:"id"`
	CdxAPI string `json:"cdx-api"`
}

var commonCrawlWay = Way{
	Name:  ViaCommonCrawl,
	About: "board URLs in Common Crawl's URL index [--snapshots N, default 3]",
	Run: func(ctx context.Context, r *Run) error {
		n, err := IntFlag(r, "snapshots", 3)
		if err != nil {
			return err
		}
		client := ccClient()
		all, err := snapshots(r.Stop, client)
		if err != nil {
			return err
		}
		collections := all[:min(n, len(all))]
		ids := make([]string, len(collections))
		for i, c := range collections {
			ids[i] = c.ID
		}
		r.Logf("snapshots: %s", strings.Join(ids, ", "))
		for _, c := range collections {
			if _, err := readSnapshot(ctx, r, client, c, map[string]bool{}, HostProgress{}, nil); err != nil {
				return err
			}
		}
		return nil
	},
}

func ccClient() *fetch.Client {
	return fetch.New(fetch.Config{Gap: ccGap, Timeout: 120 * time.Second, Retries: 5, MaxBytes: 256 << 20})
}

// snapshots is every snapshot the index serves, newest first.
func snapshots(stop context.Context, client *fetch.Client) ([]Snapshot, error) {
	var out []Snapshot
	err := client.JSON(stop, ccIndex+"/collinfo.json", &out)
	return out, err
}

type ccQuery struct {
	shape shapes.Shape
	query string
}

// queries are the queries each ATS host is read with; each is also its name in a snapshot's done list.
func queries(r *Run) []ccQuery {
	var out []ccQuery
	for _, s := range shapes.All {
		if s.MatchOnly || !r.wants(s.Source) {
			continue
		}
		q := "url=" + s.Host + "&matchType=domain"
		if s.Kind == shapes.Path {
			q = "url=" + s.Host + "/*"
		}
		out = append(out, ccQuery{s, q})
	}
	return out
}

// HostProgress is, per host query, where its reading got to: the next page, and pages that failed (asked again first).
type HostProgress map[string]*PageProgress

// PageProgress is one host query's reading.
type PageProgress struct {
	Next   int   `json:"next"`
	Failed []int `json:"failed"`
}

// readSnapshot reads one snapshot's board URLs, host by host, skipping the
// hosts in done and resuming each from progress (both changed in place;
// onProgress hears each page). A host whose every page was read is added to
// done. Stops between pages once the run is stopped. Returns true when every
// host is done.
func readSnapshot(ctx context.Context, r *Run, client *fetch.Client, c Snapshot, done map[string]bool, progress HostProgress, onProgress func() error) (bool, error) {
	progressed := func() error {
		if onProgress == nil {
			return nil
		}
		return onProgress()
	}
	for _, q := range queries(r) {
		if done[q.query] {
			continue
		}
		if r.Stopped() {
			return false, nil
		}
		base := fmt.Sprintf("%s?%s&output=json&fl=url", c.CdxAPI, q.query)
		var count struct {
			Pages int `json:"pages"`
		}
		if err := client.JSON(r.Stop, base+"&showNumPages=true", &count); err != nil {
			r.Warnf("  %s %s: skipped (%v)", q.query, c.ID, err)
			continue
		}
		pages := count.Pages
		p := progress[q.query]
		if p == nil {
			p = &PageProgress{Failed: []int{}}
			progress[q.query] = p
		}
		// Failed pages first, then on from where the last run stopped. A page leaves
		// Failed (or moves Next on) only once it was read and its boards saved,
		// so a crash or stop in between asks it again next run.
		retry := slices.Clone(p.Failed)
		added, read := 0, 0
		for i := 0; !r.Stopped(); i++ {
			retrying := i < len(retry)
			page := p.Next
			if retrying {
				page = retry[i]
			}
			if page >= pages {
				break
			}
			var found []shapes.Found
			ok := false
			// The index can take minutes per page: a stop cuts the request short.
			text, err := client.Text(r.Stop, fmt.Sprintf("%s&page=%d", base, page))
			if err == nil {
				// One JSON object per line: {"url": "https://…"}
				for _, line := range strings.Split(text, "\n") {
					if line == "" {
						continue
					}
					var row struct {
						URL string `json:"url"`
					}
					if json.Unmarshal([]byte(line), &row) != nil || row.URL == "" {
						continue
					}
					if f, ok := shapes.CompanyVia(q.shape, row.URL); ok {
						found = append(found, f)
					}
				}
				ok = true
				read++
			} else {
				if r.Stopped() {
					break // cut short: this page stays where it was
				}
				r.Warnf("  %s %s page %d: failed (%v)", q.query, c.ID, page, err)
			}
			n, err := r.Save(ctx, found)
			if err != nil {
				return false, err
			}
			added += n
			if retrying {
				if ok {
					p.Failed = slices.DeleteFunc(p.Failed, func(f int) bool { return f == page })
				}
			} else {
				if !ok {
					p.Failed = append(p.Failed, page)
				}
				p.Next = page + 1
			}
			if err := progressed(); err != nil {
				return false, err
			}
		}
		retryNote := ""
		if len(p.Failed) > 0 {
			retryNote = fmt.Sprintf(", %d to retry", len(p.Failed))
		}
		r.Logf("  %s %s %s: %d pages read (%d/%d reached), %d new%s", q.shape.Source, q.query, c.ID, read, p.Next, pages, added, retryNote)
		if p.Next >= pages && len(p.Failed) == 0 {
			done[q.query] = true
			delete(progress, q.query)
			if err := progressed(); err != nil {
				return false, err
			}
		}
	}
	for _, q := range queries(r) {
		if !done[q.query] {
			return false, nil
		}
	}
	return true, nil
}
