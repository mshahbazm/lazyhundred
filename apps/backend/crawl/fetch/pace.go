package fetch

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"
	"golang.org/x/net/publicsuffix"

	"app/crawl/fail"
)

// Book locally for fairness between checks. Claim the real start in the
// shared cache so separate workers, audits and restarts see the same limits.
type pacer struct {
	mu      sync.Mutex
	freeAt  map[string]time.Time
	maxWait time.Duration
	store   *cache.Cache
}

func newPacer(maxWait time.Duration, store *cache.Cache) *pacer {
	return &pacer{freeAt: make(map[string]time.Time), maxWait: maxWait, store: store}
}

// Long pauses belong on the board's schedule, not in a sleeping worker.
const inlineWait = 2 * time.Minute

func (p *pacer) wait(ctx context.Context, site string, gap time.Duration, endpoint string) error {
	gap = max(gap, time.Second)
	started := time.Now()
	key := "crawl:next:" + site
	// Don't take a slot from the job list for optional details that are
	// already known to be paused.
	if err := p.checkEndpoint(ctx, key, site, endpoint); err != nil {
		return err
	}
	delay, release, err := p.book(site, gap)
	if err != nil {
		return err
	}
	if err := sleep(ctx, delay); err != nil {
		release()
		return err
	}
	// The cache's TTL starts before the database answers. Reserve a small
	// window to start the request, followed by the full gap. If we miss
	// that window, take a fresh turn with room for the measured latency.
	window := 25 * time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		// A 429 may have arrived while this request waited its turn.
		if delay > 0 {
			if err := p.checkEndpoint(ctx, key, site, endpoint); err != nil {
				return err
			}
		}
		before := time.Now()
		claimed, err := p.store.Add(ctx, key, before.Add(gap+window).UTC(), gap+window)
		if err != nil {
			return err
		}
		if claimed {
			elapsed := time.Since(before)
			if elapsed <= window {
				return ctx.Err()
			}
			window = 2 * elapsed
		}
		until, ok, err := p.store.Get[time.Time](ctx, key)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		wait := time.Until(until)
		if wait > inlineWait || (p.maxWait > 0 && until.Sub(started) > p.maxWait) {
			return &fail.HostBusy{Host: site, Until: until}
		}
		delay = max(wait, time.Millisecond)
		if err := sleep(ctx, delay); err != nil {
			return err
		}
	}
}

func (p *pacer) checkEndpoint(ctx context.Context, key, site, endpoint string) error {
	if endpoint == "" {
		return nil
	}
	until, ok, err := p.store.Get[time.Time](ctx, key+":"+endpoint)
	if err != nil {
		return err
	}
	if ok {
		return &fail.HostBusy{Host: site, Until: until}
	}
	return nil
}

// Extend an existing reservation atomically. A later, shorter response
// must never shorten a previous Retry-After, even on a different server.
func (p *pacer) pause(ctx context.Context, site, endpoint string, until time.Time) error {
	key := "crawl:next:" + site
	if endpoint != "" {
		key += ":" + endpoint
	}
	// Record a received response even if the calling check was canceled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for time.Now().Before(until) {
		if err := ctx.Err(); err != nil {
			return err
		}
		prev, ok, err := p.store.Get[time.Time](ctx, key)
		if err != nil || !prev.Before(until) {
			return err
		}
		var old any
		if ok {
			old = prev
		}
		swapped, err := p.store.CompareAndSwap(ctx, key, old, until.UTC(), time.Until(until))
		if err != nil || swapped {
			return err
		}
	}
	return nil
}

// book takes the site's next slot. release hands it back if nobody queued behind it.
func (p *pacer) book(site string, gap time.Duration) (time.Duration, func(), error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	slot := now
	if t := p.freeAt[site]; t.After(slot) {
		slot = t
	}
	if p.maxWait > 0 && slot.Sub(now) > p.maxWait {
		return 0, nil, &fail.HostBusy{Host: site}
	}
	p.freeAt[site] = slot.Add(gap)
	// Forget sites gone quiet, so the maps don't grow with every host ever seen.
	if len(p.freeAt) > 1000 {
		for s, t := range p.freeAt {
			if t.Before(now) {
				delete(p.freeAt, s)
			}
		}
	}
	booked := slot.Add(gap)
	return slot.Sub(now), func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.freeAt[site].Equal(booked) {
			p.freeAt[site] = slot
		}
	}, nil
}

// perDataCentre are backends that put each tenant on one of several data
// centres named in the host, each its own servers: paced per data centre,
// the label before the domain. Workday: nvidia.wd5.myworkdayjobs.com is on
// wd5 (wd1, wd3, wd5 and wd12 answer from different addresses), so its
// tenants share wd5's gap and a 429 from wd5 pauses only wd5.
var perDataCentre = map[string]bool{"myworkdayjobs.com": true}

// PaceKey is the site a host is paced as under PaceByDomain: its registrable
// domain (the Public Suffix List's private part counts: acme.github.io is its
// own site), or for a domain in perDataCentre its data centre. An IP or a
// name off the list: the host itself.
func PaceKey(host string) string {
	name := strings.ToLower(host)
	if i := strings.LastIndexByte(name, ':'); i >= 0 && !strings.Contains(name[i:], "]") {
		name = name[:i]
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(name)
	if err != nil || domain == "" {
		return name
	}
	if perDataCentre[domain] && len(name) > len(domain)+1 {
		labels := strings.Split(name[:len(name)-len(domain)-1], ".")
		if centre := labels[len(labels)-1]; centre != "" {
			return centre + "." + domain
		}
	}
	return domain
}
