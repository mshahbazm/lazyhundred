// Package fetch is the crawler's only way out to the network. Every reader
// goes through it, so politeness (a gap per site, pauses a site asks for),
// timeouts, retries, size limits and the "public https only" guard live in
// one place.
package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/crawl/fail"
)

const (
	// Names us and says where to read about us and how to ask us to stop: a site owner who sees our requests can write to us, not to our host.
	userAgent    = "LazyHundredJobCrawler/0.1 (+https://lazyhundred.com/crawler)"
	maxRedirects = 5
	refusalBytes = 2000
)

// Config sets a client up. Zero fields take the defaults.
type Config struct {
	// Gap is the default minimum time between two requests to one site (1s).
	Gap time.Duration
	// Timeout bounds one request, its body included (60s).
	Timeout time.Duration
	// Retries after a network error, a 429 or a 5xx (3). Negative: none.
	Retries int
	// MaxBytes is the largest body accepted (64 MiB).
	MaxBytes int64
	// MaxQueueWait: a request whose turn is further off fails at once with
	// fail.HostBusy. Zero: wait as long as it takes (the crawler).
	MaxQueueWait time.Duration
	// Transport replaces the guarded default (tests only: it skips the public-address check).
	Transport http.RoundTripper
}

// Client sends requests under our rules. Views made from it (ByDomain,
// Revalidating) share its pacing, so a site never sees more than one request
// per gap from this process.
type Client struct {
	s        *shared
	byDomain bool
	reval    *revalidation
	// take is asked before each request goes out (Counted); an error refuses it.
	take func() error
}

type shared struct {
	cfg  Config
	http *http.Client
	pace *pacer
}

// New makes a client.
func New(cfg Config) *Client {
	if cfg.Gap == 0 {
		cfg.Gap = time.Second
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.Retries == 0 {
		cfg.Retries = 3
	} else if cfg.Retries < 0 {
		cfg.Retries = 0
	}
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = 64 << 20
	}
	tr := cfg.Transport
	if tr == nil {
		tr = guardedTransport()
	}
	hc := &http.Client{
		Transport: tr,
		// Redirects are followed by hand, so every hop meets the same guard as the first URL.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Client{s: &shared{cfg: cfg, http: hc, pace: newPacer(cfg.MaxQueueWait)}}
}

// ByDomain is the same client with every request paced per registrable
// domain (PaceKey), for a site that gives each company a subdomain of one backend.
func (c *Client) ByDomain() *Client {
	v := *c
	v.byDomain = true
	return &v
}

// Counted is the same client with take asked before every request it sends
// (once per request, not per retry): an error from take refuses the request
// with that error. The truth audit holds each ATS to its share of a request
// cap this way, on the crawler's own pacing.
func (c *Client) Counted(take func() error) *Client {
	v := *c
	v.take = take
	return &v
}

// Option changes one request.
type Option func(*request)

type request struct {
	method   string
	header   http.Header
	body     []byte
	gap      time.Duration
	byDomain bool
	retries  int // -1: the client's
}

// Gap sets the minimum time between two requests to this URL's site.
func Gap(d time.Duration) Option { return func(r *request) { r.gap = d } }

// PaceByDomain paces this request per registrable domain instead of per host.
func PaceByDomain() Option { return func(r *request) { r.byDomain = true } }

// Retries sets this request's retries. 0 for an endpoint with its own quota
// apart from its host's (Workable's v2/v3): its 429 is the caller's to
// handle, and never pauses the whole host.
func Retries(n int) Option { return func(r *request) { r.retries = n } }

// Header adds a request header.
func Header(key, value string) Option { return func(r *request) { r.header.Set(key, value) } }

// Post sends body with the given content type.
func Post(contentType string, body []byte) Option {
	return func(r *request) {
		r.method = http.MethodPost
		r.body = body
		r.header.Set("Content-Type", contentType)
	}
}

// PostJSON sends v as a JSON body.
func PostJSON(v any) Option {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // our own request bodies always marshal
	}
	return Post("application/json", b)
}

func (c *Client) build(opts []Option) *request {
	r := &request{method: http.MethodGet, header: http.Header{}, gap: c.s.cfg.Gap, byDomain: c.byDomain, retries: -1}
	r.header.Set("User-Agent", userAgent)
	r.header.Set("Accept", "application/json, */*;q=0.8")
	for _, o := range opts {
		o(r)
	}
	if r.retries < 0 {
		r.retries = c.s.cfg.Retries
	}
	return r
}

// response is an answered request whose body is still to be read.
type response struct {
	*http.Response
	url    string // where it was served from, after redirects
	cancel context.CancelFunc
}

func (r *response) close() {
	r.Body.Close()
	r.cancel()
}

// do sends one request with pacing, pauses and retries, and returns the
// answer (2xx, or 304 for a conditional request) with its body unread.
func (c *Client) do(ctx context.Context, rawURL string, r *request) (*response, error) {
	if c.take != nil {
		if err := c.take(); err != nil {
			return nil, err
		}
	}
	host, err := AssertPublicHTTPS(rawURL)
	if err != nil {
		return nil, err
	}
	site := host
	if r.byDomain {
		site = PaceKey(host)
	}
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := c.s.pace.wait(ctx, site, r.gap); err != nil {
			return nil, err
		}
		rctx, cancel := context.WithTimeout(ctx, c.s.cfg.Timeout)
		res, landed, err := c.follow(rctx, rawURL, r)
		if err != nil {
			cancel()
			if ctx.Err() != nil {
				return nil, ctx.Err() // the caller gave up: no retries
			}
			var nh *fail.NotHTTPS
			if errors.As(err, &nh) || errors.Is(err, errRefused) || errors.Is(err, errTooManyRedirects) {
				return nil, err // retrying won't change it
			}
			if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
				err = &fail.Timeout{URL: rawURL}
			}
			if attempt >= r.retries {
				return nil, err
			}
			if err := sleep(ctx, backoff(attempt)); err != nil {
				return nil, err
			}
			continue
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 || res.StatusCode == http.StatusNotModified {
			return &response{Response: res, url: landed, cancel: cancel}, nil
		}
		status := res.StatusCode
		if status == http.StatusNotFound || status == http.StatusGone {
			res.Body.Close()
			cancel()
			return nil, &fail.NotFound{URL: rawURL}
		}
		retryable := status == http.StatusTooManyRequests || status >= 500
		if !retryable || attempt >= r.retries {
			body := ""
			if !retryable {
				b, _ := io.ReadAll(io.LimitReader(res.Body, refusalBytes))
				body = string(b)
			}
			res.Body.Close()
			cancel()
			return nil, &fail.HTTPError{Status: status, URL: rawURL, Body: body}
		}
		asked := retryAfter(res.Header.Get("Retry-After"))
		res.Body.Close()
		cancel()
		wait := asked
		if wait == 0 {
			wait = backoff(attempt)
		}
		// "Too many requests", or "unavailable, come back in N": the site asks every request to
		// wait, not this one only. Any other 5xx may be one tenant's trouble: only this request backs off.
		if status == http.StatusTooManyRequests || (status == http.StatusServiceUnavailable && asked > 0) {
			c.s.pace.pause(site, wait)
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

var (
	errTooManyRedirects = errors.New("too many redirects")
	errRefused          = errors.New("refused")
)

// follow sends the request and follows redirects by hand: every hop must be public https.
func (c *Client) follow(ctx context.Context, rawURL string, r *request) (*http.Response, string, error) {
	current := rawURL
	method, body := r.method, r.body
	for hop := 0; ; hop++ {
		if _, err := AssertPublicHTTPS(current); err != nil {
			return nil, "", err
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, current, rd)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %v", errRefused, err)
		}
		req.Header = r.header.Clone()
		if body == nil {
			req.Header.Del("Content-Type")
		}
		res, err := c.s.http.Do(req)
		if err != nil {
			return nil, "", err
		}
		loc := res.Header.Get("Location")
		if res.StatusCode < 300 || res.StatusCode >= 400 || loc == "" {
			return res, current, nil
		}
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		if hop >= maxRedirects {
			return nil, "", fmt.Errorf("%w: %s", errTooManyRedirects, rawURL)
		}
		base, _ := url.Parse(current)
		next, err := base.Parse(loc)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad redirect %q", errRefused, loc)
		}
		current = next.String()
		// As browsers do: 307/308 repeat the request; 303, and 301/302 after a POST, become a plain GET.
		if res.StatusCode == http.StatusSeeOther || ((res.StatusCode == 301 || res.StatusCode == 302) && method == http.MethodPost) {
			method, body = http.MethodGet, nil
		}
	}
}

// read reads the whole body, refusing one bigger than MaxBytes (counted while reading: Content-Length is optional and can lie).
func (c *Client) read(res *response) ([]byte, error) {
	defer res.close()
	max := c.s.cfg.MaxBytes
	if res.ContentLength > max {
		return nil, fmt.Errorf("response too large (%d bytes): %s", res.ContentLength, res.url)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, &fail.Timeout{URL: res.url}
		}
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("response too large (>%d bytes): %s", max, res.url)
	}
	return b, nil
}

// Bytes is the raw body (a download such as a zip file).
func (c *Client) Bytes(ctx context.Context, url string, opts ...Option) ([]byte, error) {
	if c.reval != nil {
		if b, ok, err := c.reval.first(ctx, c, url, opts); ok {
			return b, err
		}
	}
	res, err := c.do(ctx, url, c.build(opts))
	if err != nil {
		return nil, err
	}
	return c.read(res)
}

// Text is the body as text.
func (c *Client) Text(ctx context.Context, url string, opts ...Option) (string, error) {
	b, err := c.Bytes(ctx, url, opts...)
	return string(b), err
}

// JSON decodes the body into v. A body that isn't JSON of that shape is a fail.Shape.
func (c *Client) JSON(ctx context.Context, url string, v any, opts ...Option) error {
	b, err := c.Bytes(ctx, url, opts...)
	if err != nil {
		return err
	}
	return Decode(b, v, url)
}

// Decode reads JSON into v; a body that isn't JSON of that shape is a fail.Shape naming `what`.
func Decode(b []byte, v any, what string) error {
	if err := json.Unmarshal(b, v); err != nil {
		return fail.Shapef("%s: %v", what, err)
	}
	return nil
}

// WithStatus is the body with its status (206 = the server honoured a Range header).
func (c *Client) WithStatus(ctx context.Context, url string, opts ...Option) (int, []byte, error) {
	res, err := c.do(ctx, url, c.build(opts))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.read(res)
	return res.StatusCode, b, err
}

// Changed is an answer to a conditional request that wasn't 304.
type Changed struct {
	Text string
	ETag string
}

// TextIfChanged asks with etag as If-None-Match: ok is false when the server
// answers 304 (unchanged since the answer that carried it).
func (c *Client) TextIfChanged(ctx context.Context, url, etag string, opts ...Option) (Changed, bool, error) {
	if etag != "" {
		opts = append(opts, Header("If-None-Match", etag))
	}
	res, err := c.do(ctx, url, c.build(opts))
	if err != nil {
		return Changed{}, false, err
	}
	if res.StatusCode == http.StatusNotModified {
		res.close()
		return Changed{}, false, nil
	}
	tag := res.Header.Get("ETag")
	b, err := c.read(res)
	if err != nil {
		return Changed{}, false, err
	}
	return Changed{Text: string(b), ETag: tag}, true, nil
}

// Page is the start of a page and where it was served from.
type Page struct {
	Text string
	// URL after redirects (did a job page land somewhere else?).
	URL string
	// Cut says there was more than was read.
	Cut bool
}

// Page reads at most headBytes of a page, the rest left unread, so a giant page is still an answer.
func (c *Client) Page(ctx context.Context, url string, headBytes int, opts ...Option) (Page, error) {
	res, err := c.do(ctx, url, c.build(opts))
	if err != nil {
		return Page{}, err
	}
	defer res.close()
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(headBytes)+1))
	if err != nil {
		return Page{}, err
	}
	cut := len(b) > headBytes
	if cut {
		b = b[:headBytes]
	}
	return Page{Text: string(b), URL: res.url, Cut: cut}, nil
}

// ErrNotModified: the list is as it was when it gave the ETag sent (Revalidating).
var ErrNotModified = errors.New("list not modified")

// Answer holds the ETag of a revalidated list read in full.
type Answer struct{ ETag string }

type revalidation struct {
	mu     sync.Mutex
	etag   string
	asked  bool
	answer *Answer
}

// Revalidating is a view for a reader whose list is one request: its first
// request goes out with etag as If-None-Match; a 304 fails it with
// ErrNotModified, and a full answer's ETag lands in the returned Answer.
func (c *Client) Revalidating(etag string) (*Client, *Answer) {
	a := &Answer{}
	v := *c
	v.reval = &revalidation{etag: etag, answer: a}
	return &v, a
}

// first answers the view's first request conditionally; ok is false for every later one.
func (rv *revalidation) first(ctx context.Context, c *Client, url string, opts []Option) ([]byte, bool, error) {
	rv.mu.Lock()
	if rv.asked {
		rv.mu.Unlock()
		return nil, false, nil
	}
	rv.asked = true
	rv.mu.Unlock()
	plain := *c
	plain.reval = nil
	got, changed, err := plain.TextIfChanged(ctx, url, rv.etag, opts...)
	if err != nil {
		return nil, true, err
	}
	if !changed {
		return nil, true, ErrNotModified
	}
	rv.answer.ETag = got.ETag
	return []byte(got.Text), true, nil
}

func backoff(attempt int) time.Duration { return 2 * time.Second << attempt }

// retryAfter reads Retry-After in seconds, capped at 2 minutes. "Retry-After: 0"
// (Workable's 429s) asks for no wait at all: no hint, so our own back-off applies.
func retryAfter(h string) time.Duration {
	s, err := strconv.ParseFloat(strings.TrimSpace(h), 64)
	if err != nil || s <= 0 {
		return 0
	}
	return time.Duration(min(s, 120) * float64(time.Second))
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
