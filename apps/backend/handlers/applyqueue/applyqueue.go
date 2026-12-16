// Package applyqueue is the apply queue over /v1/apply/queue: the person's
// AI (through the MCP) queues jobs; the extension lists and reads them.
package applyqueue

import (
	"slices"
	"strings"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/apply"
	"app/models"
	"app/plans"
	"app/prepared"
)

// Index lists the queue; ?status=ready,needs_you keeps those states only.
func Index(r *web.Request) *web.Response {
	statuses, err := StatusFilter(r.URL.Query()["status"])
	if err != nil {
		return web.Fail(err)
	}
	items, err := prepared.List(r, models.CurrentUser(r).ID, statuses)
	if err != nil {
		return web.Fail(err)
	}
	if agents.Is(r) && r.URL.Query().Get("needsAnswers") == "true" {
		items = slices.DeleteFunc(items, func(item prepared.Summary) bool {
			return item.Gaps == 0 && (item.Reason == nil || *item.Reason != "form_changed")
		})
	}
	return agents.List(r, items, func(item prepared.Summary) uuid.UUID { return item.ID })
}

// StatusFilter reads states given repeated (?status=a&status=b) or comma-separated (?status=a,b).
func StatusFilter(values []string) ([]apply.Status, error) {
	var out []apply.Status
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			s := apply.Status(strings.TrimSpace(part))
			if !slices.Contains(prepared.Statuses, s) {
				return nil, &web.InputError{Fields: validation.Errors{{Field: "status", Messages: []string{"Unknown status " + string(s)}}}}
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// QueueJobs is up to 25 jobs to queue.
type QueueJobs struct {
	JobIDs []uuid.UUID `json:"jobIds"`
}

func (f *QueueJobs) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.JobIDs, rule.Required, rule.Min(1), rule.Max(25)))
}

// Store queues jobs: each one is queued, or refused with why.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[QueueJobs]()
	if err != nil {
		return web.Fail(err)
	}
	if agents.Is(r) && len(form.JobIDs) > plans.MCPPageSize {
		return web.Fail(api.Invalid("jobIds", "At most 20 jobs per MCP call"))
	}
	results, err := prepared.Queue(r, models.CurrentUser(r).ID, form.JobIDs)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(results)
}

// Show is everything the extension needs to fill one application.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	plan, err := prepared.GetPlan(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(plan)
}

// Destroy takes an application out of the queue.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := prepared.Remove(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
