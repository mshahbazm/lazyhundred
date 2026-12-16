// Package savedjobpages is the dashboard's Saved list (/jobs/saved): the
// jobs the person saved here or in the extension, newest first.
package savedjobpages

import (
	"context"
	"uuid"

	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/handlers/jobpages"
	"app/models"
	"app/savedjobs"
)

// Index lists the saved jobs, a page at a time as the person scrolls.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	cursor := r.URL.Query().Get("cursor")
	return inertia.Render("Jobs/Saved", inertia.Props{
		"saved": inertia.Scroll(func(ctx context.Context) (any, error) {
			items, next, err := savedjobs.List(ctx, user.ID, savedjobs.Saved, cursor, 25)
			if err != nil {
				// A cursor that doesn't read: the first page.
				items, next, err = savedjobs.List(ctx, user.ID, savedjobs.Saved, "", 25)
				cursor = ""
			}
			if err != nil {
				return nil, err
			}
			return savedPage{Data: withPaths(items), NextCursor: next, cursor: cursor}, nil
		}),
	})
}

// Destroy removes a saved job from the list.
func Destroy(r *web.Request) *web.Response {
	id, err := uuid.Parse(r.PathValue("saved"))
	if err != nil {
		return web.Abort(404)
	}
	if err := savedjobs.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// savedItem is a saved job with its page's address, when the job is in the
// directory.
type savedItem struct {
	savedjobs.SavedJob
	Path string `json:"path,omitzero"`
}

func withPaths(items []savedjobs.SavedJob) []savedItem {
	out := make([]savedItem, len(items))
	for i, s := range items {
		out[i] = savedItem{SavedJob: s}
		if s.JobID != nil {
			out[i].Path = jobpages.PathOf(*s.JobID, deref(s.Title), deref(s.Company))
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type savedPage struct {
	Data       []savedItem `json:"data"`
	NextCursor *string     `json:"nextCursor"`
	cursor     string
}

func (p savedPage) ScrollMetadata() pagination.ScrollMetadata {
	m := pagination.ScrollMetadata{PageName: "cursor", CurrentPage: 1}
	if p.cursor != "" {
		m.CurrentPage = p.cursor
	}
	if p.NextCursor != nil {
		m.NextPage = *p.NextCursor
	}
	return m
}
