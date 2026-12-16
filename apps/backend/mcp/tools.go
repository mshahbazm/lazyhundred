package mcp

import "net/url"

// requests says which route each tool calls (tools.json describes them).
// Every route here is on agents' allow-list.
var requests = map[string]func(args map[string]any) request{
	// The overview needs only matching readiness. Opening it never runs a
	// search, loads a CV, or sends profile details to the client.
	"show_overview": func(map[string]any) request {
		return request{method: "GET", path: "/v1/profile/applying", present: func(data any) any {
			profile, _ := data.(map[string]any)
			ready, _ := profile["readyForMatching"].(bool)
			return map[string]any{
				"readyForMatching": ready,
				"sections":         []string{"search_jobs", "list_saved_jobs", "list_resumes", "list_queue", "list_pending_questions"},
			}
		}}
	},
	// Jobs
	"search_jobs": func(a map[string]any) request { return get("/v1/jobs", a) },
	"get_job": func(a map[string]any) request {
		return request{method: "GET", path: "/v1/jobs/" + id(a, "jobId"), present: clipDescription}
	},
	"rate_job_fit": func(a map[string]any) request {
		job := take(a, "jobId")
		return request{method: "POST", path: "/v1/jobs/" + job + "/fit", body: a}
	},
	"get_job_fit": func(a map[string]any) request {
		return request{method: "GET", path: "/v1/fits/" + id(a, "fitId")}
	},
	"list_saved_jobs": func(a map[string]any) request { return get("/v1/saved-jobs", a) },

	// The person
	"get_profile": func(map[string]any) request { return get("/v1/profile/applying", nil) },
	"update_profile": func(a map[string]any) request {
		return request{method: "PATCH", path: "/v1/profile/applying", body: a}
	},
	"upload_resume": func(a map[string]any) request {
		return request{method: "POST", path: "/v1/resumes/upload", body: a}
	},
	"list_resumes": func(a map[string]any) request {
		a["unfinished"] = true
		return get("/v1/resumes", a)
	},
	"preview_cv": func(a map[string]any) request {
		return get("/v1/resumes/"+id(a, "resumeId")+"/preview", nil)
	},
	"tailor_cv": func(a map[string]any) request {
		return request{method: "POST", path: "/v1/resumes/tailored", body: a}
	},
	"list_answer_bank": func(a map[string]any) request { return get("/v1/answers", a) },
	"save_to_answer_bank": func(a map[string]any) request {
		return request{method: "PUT", path: "/v1/answers", body: a}
	},

	// Questions met while filling
	"list_pending_questions": func(a map[string]any) request { return get("/v1/pending-questions", a) },
	"answer_pending_question": func(a map[string]any) request {
		qid := take(a, "id")
		return request{method: "POST", path: "/v1/pending-questions/" + qid + "/answer", body: a}
	},
	"dismiss_pending_question": func(a map[string]any) request {
		return request{method: "DELETE", path: "/v1/pending-questions/" + id(a, "id")}
	},

	// Applications
	"get_application_form": func(a map[string]any) request {
		return get("/v1/apply/jobs/"+id(a, "jobId")+"/form", nil)
	},
	"save_answers": func(a map[string]any) request {
		job := take(a, "jobId")
		return request{method: "PUT", path: "/v1/apply/jobs/" + job + "/answers", body: a}
	},
	"queue_applications": func(a map[string]any) request {
		return request{method: "POST", path: "/v1/apply/queue", body: a}
	},
	"list_queue": func(a map[string]any) request { return get("/v1/apply/queue", a) },
	"list_applications_needing_answers": func(a map[string]any) request {
		a["status"] = editable
		a["needsAnswers"] = true
		return get("/v1/apply/queue", a)
	},
	"remove_from_queue": func(a map[string]any) request {
		return request{method: "DELETE", path: "/v1/apply/queue/" + id(a, "id")}
	},
}

func get(path string, query map[string]any) request {
	return request{method: "GET", path: path, query: query}
}

// id is a path id from the arguments, made safe for a path segment (the
// route checks it is a UUID).
func id(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return url.PathEscape(s)
}

// take is id, removing the key from the arguments (the rest is the body).
func take(args map[string]any, key string) string {
	s := id(args, key)
	delete(args, key)
	return s
}

// descriptionMax is where get_job cuts a description: past it, a description
// costs the AI tokens and rarely tells it anything.
const descriptionMax = 16_000

func clipDescription(data any) any {
	job, ok := data.(map[string]any)
	if !ok {
		return data
	}
	if d, ok := job["description"].(string); ok {
		if r := []rune(d); len(r) > descriptionMax {
			job["description"] = string(r[:descriptionMax]) + "…"
		}
	}
	return job
}

// editable are the queue states whose answers can still change.
var editable = []string{"preparing", "ready", "needs_you"}
