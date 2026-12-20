package limits

import (
	"net/netip"

	"go.laravel.com/auth"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/models"
)

// How often someone who isn't signed in may open the public pages (the job
// board's list, its next pages, a job, and the dashboard's other places),
// per visitor address, all counted together. One arrival is three or more
// requests (the redirect to its search, the page, the next page), and a
// mobile network puts many people behind one address (CGNAT).
const (
	GuestsPerMinute = 120
	GuestsPerDay    = 1500
)

// Guests caps the routes it guards for people who aren't signed in, by
// their address (the visitor's own, as Caddy forwards it: bootstrap/app.go),
// at GuestsPerMinute and GuestsPerDay; then a 429 page with Retry-After.
// Signed-in people pass: their own caps are limits.Daily on the API.
type Guests struct{}

func (Guests) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return next(r)
	}
	return middleware.ThrottlePerMinute(GuestsPerMinute).
		WithLimits(rate.PerDay(GuestsPerDay)).
		WithBucket("guests.jobs").
		WithKey(visitor(r.IP())).
		Handle(r, next)
}

// visitor is who a guest's requests count against: their IPv4 address, or
// their IPv6 /64 (one home or phone is given a whole /64, so a single
// address there is free to change).
func visitor(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.String()
}

// GuestsOrSignedIn serves a route to guests and to signed-in people on the
// API. No bearer token: the guest cap above. A token: it must sign in
// (Signed, auth.Via), then Read's own budget applies.
type GuestsOrSignedIn struct {
	Signed web.Middleware
	Read   web.Middleware
}

func (g GuestsOrSignedIn) Handle(r *web.Request, next web.Next) *web.Response {
	if r.BearerToken() == "" {
		// Nobody signed in: an anonymous auth context, so models.CurrentUser reads nil
		// (a route behind auth.Via has none to give).
		r = r.WithContext(auth.WithUser[models.User](r.Context(), nil))
		return Guests{}.Handle(r, next)
	}
	return g.Signed.Handle(r, func(r *web.Request) *web.Response { return g.Read.Handle(r, next) })
}
