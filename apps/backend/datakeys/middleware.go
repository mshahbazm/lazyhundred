package datakeys

import (
	"context"
	"log/slog"
	"strings"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/api"
	"app/services"
)

// Required lets in only a live buyer key, `Authorization: Bearer lh_…`
// (no session, extension or MCP token opens the data API), caps each key at
// DATA_RATE_PER_MINUTE requests a clock minute (services.DataPerMinute), and counts each request it let through with the rows it
// returned (handlers call Returned). Counting happens after the answer is
// made and never fails it; requests the cap refused never get this far.
type Required struct{}

type callerKey struct{}

type use struct {
	caller Caller
	rows   int
}

func (m Required) Handle(r *web.Request, next web.Next) *web.Response {
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	caller, err := CallerFor(r, strings.TrimSpace(key))
	if err != nil {
		return web.Fail(err)
	}
	if caller == nil {
		return web.Fail(api.Fail(api.Unauthenticated, "Send a live data API key: Authorization: Bearer lh_…"))
	}
	if _, err := rate.Attempt(r, "data-key:"+caller.ID.String(), rate.PerMinute(services.From(r).DataPerMinute)); err != nil {
		return web.Fail(err)
	}

	u := &use{caller: *caller}
	res := next(r.WithContext(context.WithValue(r.Context(), callerKey{}, u)))

	if err := RecordUse(context.WithoutCancel(r), caller.ID, u.rows); err != nil {
		slog.ErrorContext(r, "data key usage not recorded", "key", caller.ID, "error", err)
	}
	return res
}

// Returned notes how many rows the request returned, for the key's usage.
func Returned(ctx context.Context, rows int) {
	if u, ok := ctx.Value(callerKey{}).(*use); ok {
		u.rows = rows
	}
}
