package resumes

import (
	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/models"
	"app/resumes"
)

// Preview is the only single-CV route open to agents. Keep the PDF, original
// text, full editor document and private tailoring notes off the allow-list.
func Preview(r *web.Request) *web.Response {
	if agent := agents.From(r); agent != nil && !agent.CanPreviewResume {
		return web.Fail(api.Fail(api.Forbidden, "Reconnect this app and approve reading CV text to use preview_cv"))
	}
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	view, err := resumes.Preview(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	// The dashboard still requires its own session. No bearer token or
	// storage URL crosses into the chat.
	url := config.From(r).App.URL + "/app/cvs"
	if view.Content != nil {
		url += "?preview=" + id.String()
	} else if view.HasFile {
		url += "/" + id.String() + "/file"
	}
	return api.OK(struct {
		resumes.CVPreview
		DashboardURL string `json:"dashboardUrl"`
	}{view, url})
}
