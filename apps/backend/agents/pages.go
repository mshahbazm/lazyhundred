package agents

import (
	"net/url"
	"slices"
	"strconv"
	"uuid"

	"go.laravel.com/web"

	"app/api"
	"app/cursor"
	"app/plans"
)

// PageQuery sets the page size before the directory or saved list makes
// its next cursor. This also covers an OAuth token used directly on /v1.
func PageQuery(r *web.Request) url.Values {
	q := r.URL.Query()
	if Is(r) {
		q.Set("limit", strconv.Itoa(plans.MCPPageSize))
	}
	return q
}

// List pages account collections that the extension reads in full. Each
// list is already scoped and filtered. Continue after the last visible ID.
func List[T any](r *web.Request, items []T, id func(T) uuid.UUID) *web.Response {
	if !Is(r) {
		return api.OK(items)
	}
	if after := r.URL.Query().Get("cursor"); after != "" {
		i := slices.IndexFunc(items, func(item T) bool { return id(item).String() == after })
		if i < 0 {
			return web.Fail(cursor.Invalid())
		}
		items = items[i+1:]
	}
	if len(items) <= plans.MCPPageSize {
		return api.Page(items, nil)
	}
	items = items[:plans.MCPPageSize]
	next := id(items[len(items)-1]).String()
	return api.Page(items, &next)
}
