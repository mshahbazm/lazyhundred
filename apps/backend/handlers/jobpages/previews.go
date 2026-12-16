package jobpages

import (
	"net/http"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/previews"
)

func Card(r *web.Request) *web.Response {
	data, err := previews.Image(r.PathValue("key"))
	return pngResponse(data, err)
}

// Always read as a guest, including when the person copying the link
// has early access. Never render the viewer's fit or profile.
func JobCard(r *web.Request) *web.Response {
	id, err := uuid.Parse(r.PathValue("job"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	job, err := directory.Find(r, directory.GuestReader(date.Now(r)), id)
	if isCode(err, api.NotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	data, err := previews.JobImage(job.Summary)
	return pngResponse(data, err)
}

func pngResponse(data []byte, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	if data == nil {
		return web.Abort(http.StatusNotFound)
	}
	return &web.Response{Status: http.StatusOK, Body: data, Header: http.Header{
		"Content-Type":  {"image/png"},
		"Cache-Control": {"public, max-age=3600, stale-while-revalidate=86400"},
	}}
}
