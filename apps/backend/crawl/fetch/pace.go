package fetch

import (
	"context"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"app/crawl/fail"
)

// pacer keeps one gap per site (a host, or a registrable domain) and the
// pauses sites ask for. A caller books the next slot, pushing it on by the
// gap, so a site never sees more than one request per gap; each request also
// checks the real time since the last start right before it goes out, and
// waits out a pause that began after it booked.
type pacer struct {
	mu        sync.Mutex
	maxWait   time.Duration
	freeAt    map[string]time.Time // when the site's next request may start
	lastStart map[string]time.Time // when its last request really started
	paused    map[string]time.Time // until when it asked us to stop (a 429, a 503 with Retry-After)
}

func newPacer(maxWait time.Duration) *pacer {
	return &pacer{
		maxWait:   maxWait,
		freeAt:    map[string]time.Time{},
		lastStart: map[string]time.Time{},
		paused:    map[string]time.Time{},
	}
}

// wait blocks until site may get its next request, and records that it started.
func (p *pacer) wait(ctx context.Context, site string, gap time.Duration) error {
	delay, release, err := p.book(site, gap)
	if err != nil {
		return err
	}
	if err := sleep(ctx, delay); err != nil {
		release()
		return err
	}
	for {
		// Never closer than the gap to the last real start, however late the timer fired, nor inside a pause.
		p.mu.Lock()
		now := time.Now()
		next := p.lastStart[site].Add(gap)
		if until := p.paused[site]; until.After(next) {
			next = until
		}
		if !next.After(now) {
			p.lastStart[site] = now
			if free := now.Add(gap); free.After(p.freeAt[site]) {
				p.freeAt[site] = free
			}
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		if err := sleep(ctx, next.Sub(now)); err != nil {
			release()
			return err
		}
	}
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
	if t := p.paused[site]; t.After(slot) {
		slot = t // a paused site's next turn is after its pause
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
				delete(p.lastStart, s)
			}
		}
		for s, t := range p.paused {
			if t.Before(now) {
				delete(p.paused, s)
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

// pause stops every request to site for d, including those that already booked a turn.
func (p *pacer) pause(site string, d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if until := time.Now().Add(d); until.After(p.paused[site]) {
		p.paused[site] = until
	}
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
