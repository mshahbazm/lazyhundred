// Package applyingprofile serves the application-safe profile at
// /v1/profile/applying. The full profile stays off the agent allow-list.
package applyingprofile

import (
	"encoding/json"

	"go.laravel.com/web"

	"app/agents"
	"app/ai"
	"app/api"
	"app/directory"
	"app/mcp"
	"app/models"
	"app/profile"
)

func Show(r *web.Request) *web.Response {
	saved, err := profile.Find(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return view(r, saved)
}

var updateSchema = mcp.InputSchema("update_profile")

func Update(r *web.Request) *web.Response {
	if agent := agents.From(r); agent != nil && !agent.CanUpdateProfile {
		return web.Fail(api.Fail(api.Forbidden, "Reconnect this app and approve profile editing to use update_profile"))
	}
	changes, err := r.JSON[map[string]any]()
	if err != nil {
		return web.Fail(err)
	}
	if err := updateSchema.Validate(changes); err != nil {
		return web.Fail(api.Invalid("profile", err.Error()))
	}
	saved, err := profile.SaveApplying(r, models.CurrentUser(r).ID, changes)
	if err != nil {
		return web.Fail(err)
	}
	return view(r, &saved)
}

// Keep the original get_profile fields at the top level. A saved document
// can be empty or hold only search preferences, so readiness is separate.
type result struct {
	ai.ApplyingProfile
	JobSearch        *profile.JobSearch `json:"jobSearch,omitempty"`
	ProfileExists    bool               `json:"profileExists"`
	Version          int                `json:"version"`
	CanUpdate        bool               `json:"canUpdate"`
	CanUploadResume  bool               `json:"canUploadResume"`
	ReadyForMatching bool               `json:"readyForMatching"`
	NeedsOneOf       []string           `json:"needsOneOf"`
}

func view(r *web.Request, saved *profile.Saved) *web.Response {
	agent := agents.From(r)
	out := result{
		ProfileExists: saved != nil, NeedsOneOf: []string{},
		CanUpdate:       agent == nil || agent.CanUpdateProfile,
		CanUploadResume: agent == nil || agent.CanUploadResume,
	}
	data := json.RawMessage("{}")
	if saved != nil {
		data, out.Version = saved.Data, saved.Version
	}
	p, err := ai.DecodeProfile(data)
	if err != nil {
		return web.Fail(err)
	}
	out.ApplyingProfile = ai.ForApplying(p)
	var prefs struct {
		JobSearch *profile.JobSearch `json:"jobSearch"`
	}
	if err := json.Unmarshal(data, &prefs); err != nil {
		return web.Fail(err)
	}
	out.JobSearch = prefs.JobSearch
	out.ReadyForMatching = directory.ReadyForMatching(data)
	if !out.ReadyForMatching {
		out.NeedsOneOf = []string{"headline", "summary", "skills", "work"}
	}
	return api.OK(out)
}
