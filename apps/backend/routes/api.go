package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/api"

	"app/apitokens"
	"app/datakeys"
	"app/handlers/adminboards"
	"app/handlers/answers"
	"app/handlers/answeruses"
	"app/handlers/applicationforms"
	"app/handlers/applications"
	"app/handlers/applyingprofile"
	"app/handlers/applyoutcomes"
	"app/handlers/applyqueue"
	"app/handlers/applystarts"
	"app/handlers/capturedforms"
	"app/handlers/connect"
	"app/handlers/connectedapps"
	"app/handlers/consents"
	"app/handlers/coverletters"
	"app/handlers/datacompanies"
	"app/handlers/datacompanyjobs"
	"app/handlers/datacompanymonths"
	"app/handlers/datajobs"
	"app/handlers/fitevidence"
	"app/handlers/jobfits"
	"app/handlers/jobreports"
	"app/handlers/jobs"
	"app/handlers/mastercvs"
	"app/handlers/me"
	"app/handlers/myplan"
	"app/handlers/newerjobs"
	"app/handlers/pageanswers"
	"app/handlers/pagefits"
	"app/handlers/pages"
	"app/handlers/pendinganswers"
	"app/handlers/pendingquestions"
	"app/handlers/preparedanswers"
	"app/handlers/profile"
	"app/handlers/profilepages"
	"app/handlers/resumefiles"
	"app/handlers/resumes"
	"app/handlers/savedjobs"
	"app/handlers/support"
	"app/handlers/tailoredcvs"
	"app/handlers/tokens"
	"app/limits"
	"app/mcp"
	"app/plans"
	"app/policies"
)

// API is the JSON API under /v1 (api.Prefix): the extension and other
// clients, signed in by a bearer token. Every answer is the api envelope.
func API(route *routing.Router, cfg *config.Config) {
	// The extension sends whole documents (a profile, a captured form, a
	// submission's answers) whose members and array items run to thousands;
	// the default cap (SERVER_MAX_INPUT_VARS, 1000) refused real ones. The
	// body size (2 MiB) still bounds every request.
	route = route.Limits(web.Limits{Fields: api.MaxDocumentFields})

	// The extension signs in through Google or LinkedIn, web routes that end
	// with a bearer token (handlers/providers); signing out is handlers/tokens.

	// AI apps: the OAuth server's endpoints on the API's host (the issuer;
	// the authorize and consent pages are the dashboard's), and the MCP
	// (agents.Scope checks their tokens; see handlers/connect, oauth, mcp).
	route.Get("/oauth/jwks", connect.JWKS)
	route.Post("/oauth/register", connect.Register)
	route.Post("/oauth/token", connect.Token)
	route.Post("/oauth/revoke", connect.Revoke)
	route.Handle("/mcp", mcp.Handler()).Limits(web.Limits{Body: mcp.MaxRequestBytes})
	route.Post("/stripe/webhook", support.Webhook)

	// The job directory is open to guests too: capped like the public board.
	route.Middleware(limits.GuestsOrSignedIn{Signed: auth.Via(apitokens.User), Read: limits.JobSearch}).Get("/jobs", jobs.Index)
	route.Middleware(limits.GuestsOrSignedIn{Signed: auth.Via(apitokens.User), Read: limits.JobView}).Get("/jobs/{id}", jobs.Show)

	route.Middleware(auth.Via(apitokens.User)).Group(func(signed *routing.Router) {
		signed.Middleware(policies.AdminOnly{}).Get("/admin/boards", adminboards.Index)
		signed.Delete("/auth/token", tokens.Destroy)
		signed.Get("/me", me.Show)
		signed.Get("/connected-apps", connectedapps.Index)
		signed.Delete("/connected-apps/{clientId}", connectedapps.Destroy)

		// Applying: the apply queue, the tracker, the plan.
		signed.Get("/me/plan", myplan.Show)
		apply := signed.Prefix("/apply")
		apply.Get("/queue", applyqueue.Index)
		apply.Middleware(limits.Daily{Bucket: "apply.queue", Free: 100, Paid: 100}).Post("/queue", applyqueue.Store)
		apply.Get("/queue/{id}", applyqueue.Show)
		apply.Delete("/queue/{id}", applyqueue.Destroy)
		apply.Post("/queue/{id}/start", applystarts.Store)
		apply.Post("/queue/{id}/captured", capturedforms.Store)
		apply.Post("/queue/{id}/outcome", applyoutcomes.Store)
		apply.Middleware(limits.Daily{Bucket: "apply.form", Free: 150, Paid: 150}).Get("/jobs/{jobId}/form", applicationforms.Show)
		apply.Middleware(limits.Daily{Bucket: "apply.answers", Free: 500, Paid: 500}).Put("/jobs/{jobId}/answers", preparedanswers.Update)

		// Our AI, while applying (package writing): answers for a page's form, and cover letters.
		apply.Middleware(limits.Daily{Bucket: "ai.page_answers", Free: plans.All[plans.Free].DailyPageAnswers, Paid: plans.All[plans.Pro].DailyPageAnswers}).Post("/page-answers", pageanswers.Store)
		signed.Post("/cover-letters", coverletters.Store)

		tracked := signed.Prefix("/applications")
		tracked.Get("", applications.Index)
		tracked.Post("", applications.Store)
		tracked.Get("/{id}", applications.Show)
		tracked.Patch("/{id}", applications.Update)
		tracked.Delete("/{id}", applications.Destroy)

		// The job directory and the person's saved jobs.
		signed.Group(func(jobsAPI *routing.Router) {
			jobsAPI.Get("/jobs/newer", newerjobs.Index)
			jobsAPI.Post("/jobs/{id}/report", jobreports.Store)
			// How well a job fits the person: capped inside (fit.Cap), since
			// only a rating the AI starts counts; a stored one is free. A
			// rating runs on the queue: clients follow it at /fits/{id}.
			jobsAPI.Post("/jobs/{id}/fit", jobfits.Store)
			jobsAPI.Post("/page-fit", pagefits.Store)
			// A gap in a fit filled from the person's own words (Pro): saved on their profile.
			jobsAPI.Post("/fit-evidence", fitevidence.Create)
			jobsAPI.Get("/fits/{id}", jobfits.Show)
			jobsAPI.Get("/saved-jobs", savedjobs.Index)
			jobsAPI.Put("/saved-jobs", savedjobs.Update)
			jobsAPI.Delete("/saved-jobs/job/{id}", savedjobs.DestroyForJob)
			jobsAPI.Delete("/saved-jobs/{id}", savedjobs.Destroy)
		})
	})

	profileRoutes(route)
}

// profileRoutes are the person's profile and what hangs off it: CVs,
// answers, waiting questions, opt-ins, the public page.
func profileRoutes(route *routing.Router) {
	route.Get("/pages/{handle}", pages.Show)

	route.Middleware(auth.Via(apitokens.User)).Group(func(signed *routing.Router) {
		signed.Patch("/me", me.Update)
		signed.Delete("/me", me.Destroy)

		signed.Get("/profile", profile.Show)
		signed.Put("/profile", profile.Update)
		signed.Get("/profile/applying", applyingprofile.Show)
		signed.Patch("/profile/applying", applyingprofile.Update)
		signed.Get("/profile/page", profilepages.Show)
		signed.Put("/profile/page", profilepages.Update)

		signed.Get("/resumes", resumes.Index)
		signed.Post("/resumes", resumes.Store)
		signed.Post("/resumes/upload", resumes.UploadPDF).Limits(web.Limits{Body: mcp.MaxRequestBytes})
		signed.Post("/resumes/master", mastercvs.Store)
		signed.Post("/resumes/tailored", tailoredcvs.Store) // capped inside: resumes.TailoringCap
		signed.Get("/resumes/{id}", resumes.Show)
		signed.Get("/resumes/{id}/preview", resumes.Preview)
		signed.Put("/resumes/{id}", resumefiles.Update)
		signed.Patch("/resumes/{id}", resumes.Update)
		signed.Delete("/resumes/{id}", resumes.Destroy)
		signed.Get("/resumes/{id}/file", resumefiles.Show)

		signed.Get("/answers", answers.Index)
		signed.Put("/answers", answers.Store)
		signed.Patch("/answers/{id}", answers.Update)
		signed.Delete("/answers/{id}", answers.Destroy)
		signed.Post("/answers/{id}/used", answeruses.Store)

		signed.Get("/pending-questions", pendingquestions.Index)
		signed.Post("/pending-questions", pendingquestions.Store)
		signed.Post("/pending-questions/{id}/answer", pendinganswers.Store)
		signed.Delete("/pending-questions/{id}", pendingquestions.Destroy)

		signed.Get("/consents", consents.Index)
		signed.Post("/consents", consents.Store)
		signed.Delete("/consents/{scope}", consents.Destroy)
	})

	// The data API for buyers (docs/data-api.md): a buyer key only, never a
	// person's token; capped per key per minute (DATA_RATE_PER_MINUTE), each
	// request counted.
	data := route.Prefix("/data")
	data.Middleware(datakeys.Required{}).Group(func(data *routing.Router) {
		data.Get("/jobs", datajobs.Index)
		data.Get("/jobs/{id}", datajobs.Show)
		data.Get("/companies", datacompanies.Index)
		data.Get("/companies/{id}", datacompanies.Show)
		data.Get("/companies/{id}/jobs", datacompanyjobs.Index)
		data.Get("/companies/{id}/months", datacompanymonths.Index)
	})
}
