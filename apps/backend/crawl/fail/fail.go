// Package fail holds the ways a board check can fail, so every reader, the
// HTTP client and the crawl loop name them alike, and Kind says which one a
// failed check was (the log, a feed's last_error, crawl:stats).
package fail

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// NotFound is a real sign the board (or job) is gone: a 404 or 410, or a
// site's own "no such page" answer. Only this can move a board.
type NotFound struct{ URL string }

func (e *NotFound) Error() string { return "404 " + e.URL }

// HTTPError is any other refusal or server error.
type HTTPError struct {
	Status int
	URL    string
	// The start of a 4xx answer's body: some APIs say there why they refused (Workday's errorCode).
	Body string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%d %s", e.Status, e.URL) }

// NotHTTPS is a URL (or a redirect's target) that isn't https: never fetched.
// URL says where it pointed (Jobvite sends an unknown site to http://search.jobvite.com/?invalid=1).
type NotHTTPS struct{ URL string }

func (e *NotHTTPS) Error() string { return "refusing non-https URL: " + e.URL }

// HostBusy says a host's next turn is further off than the client's longest queue wait.
type HostBusy struct {
	Host  string
	Until time.Time
}

func (e *HostBusy) Error() string { return "busy: " + e.Host }

// Timeout is a request that took longer than the client allows.
type Timeout struct{ URL string }

func (e *Timeout) Error() string { return "timeout: " + e.URL }

// Shape says the site answered, but not in the shape we read (a changed API,
// an error page where the list should be, a body that isn't the JSON asked
// for). It fails the check: reading it as "no jobs" would count every stored
// job as missing and close them.
type Shape struct{ What string }

func (e *Shape) Error() string { return "unexpected answer: " + e.What }

// Shapef is a Shape error with a formatted description.
func Shapef(format string, args ...any) error { return &Shape{What: fmt.Sprintf(format, args...)} }

// Is404 says err is (or wraps) a NotFound.
func Is404(err error) bool {
	var nf *NotFound
	return errors.As(err, &nf)
}

// Status is the HTTP status of an HTTPError in err (0 when there is none).
func Status(err error) int {
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Status
	}
	return 0
}

// Stopped says the check itself was stopped (shutdown, the caller gone), not
// one request failing: a reader never swallows it.
func Stopped(err error) bool { return errors.Is(err, context.Canceled) }

// ErrorKind names why a check failed.
type ErrorKind string

const (
	KindNotFound ErrorKind = "not_found"
	Kind4xx      ErrorKind = "http_4xx"
	Kind5xx      ErrorKind = "http_5xx"
	KindTimeout  ErrorKind = "timeout"
	KindShape    ErrorKind = "shape"
	KindBusy     ErrorKind = "busy"
	KindOther    ErrorKind = "other"
)

// Kind says why a check failed. shape: the site answered, but not with its list.
func Kind(err error) ErrorKind {
	var (
		nf *NotFound
		he *HTTPError
		hb *HostBusy
		sh *Shape
		to *Timeout
	)
	switch {
	case errors.As(err, &nf):
		return KindNotFound
	case errors.As(err, &he):
		if he.Status >= 500 {
			return Kind5xx
		}
		return Kind4xx
	case errors.As(err, &hb):
		return KindBusy
	case errors.As(err, &sh):
		return KindShape
	case errors.As(err, &to), errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	}
	return KindOther
}
