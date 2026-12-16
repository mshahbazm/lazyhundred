package directory

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// sharedCache keeps answers in this process for ttl, at most max of them (the oldest goes
// first). A personal key must include the reader. Readers of the same key share one
// computation; a failure isn't kept.
//
// The computation runs on its own, apart from every reader's request
// (context.WithoutCancel), within limit: others wait on the same answer, so
// one reader leaving or running out of time mustn't fail them all. Each
// reader stops waiting at its own deadline; the computation runs on to its
// limit, holding its connection until Postgres has finished.
type sharedCache[T any] struct {
	ttl   time.Duration
	limit time.Duration
	max   int
	// keep, when set, says whether a computed value may stay in the cache for
	// ttl; one it refuses is given to those waiting for it and then dropped.
	keep    func(T) bool
	mu      sync.Mutex
	entries map[string]*sharedEntry[T]
}

type sharedEntry[T any] struct {
	at    time.Time
	done  chan struct{}
	value T
	err   error
}

// keeping sets which values stay cached.
func (c *sharedCache[T]) keeping(keep func(T) bool) *sharedCache[T] {
	c.keep = keep
	return c
}

func newSharedCache[T any](ttl, limit time.Duration, max int) *sharedCache[T] {
	return &sharedCache[T]{ttl: ttl, limit: limit, max: max, entries: map[string]*sharedEntry[T]{}}
}

// get is key's answer, computed if nobody is computing it.
func (c *sharedCache[T]) get(ctx context.Context, key string, compute func(context.Context) (T, error)) (T, error) {
	c.mu.Lock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) >= c.ttl {
		e = &sharedEntry[T]{at: time.Now(), done: make(chan struct{})}
		c.entries[key] = e
		if len(c.entries) > c.max {
			c.dropOldest()
		}
		go c.compute(context.WithoutCancel(ctx), key, e, compute)
	}
	c.mu.Unlock()

	select {
	case <-e.done:
		return e.value, e.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (c *sharedCache[T]) compute(ctx context.Context, key string, e *sharedEntry[T], compute func(context.Context) (T, error)) {
	ctx, cancel := context.WithTimeout(ctx, c.limit)
	defer func() {
		// Off any request, a panic here would end the server: it fails this answer instead.
		if p := recover(); p != nil {
			e.err = fmt.Errorf("directory: shared computation panicked: %v", p)
		}
		cancel()
		// A failure (or a value the cache won't keep) is dropped before anyone is
		// told, so no reader arriving after it can find it.
		if e.err != nil || (c.keep != nil && !c.keep(e.value)) {
			c.mu.Lock()
			if c.entries[key] == e {
				delete(c.entries, key)
			}
			c.mu.Unlock()
		}
		close(e.done)
	}()
	e.value, e.err = compute(ctx)
}

func (c *sharedCache[T]) dropOldest() {
	var oldest string
	var at time.Time
	for k, e := range c.entries {
		if oldest == "" || e.at.Before(at) {
			oldest, at = k, e.at
		}
	}
	delete(c.entries, oldest)
}
