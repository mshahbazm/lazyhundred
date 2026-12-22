package migrations

import (
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/workflow"
)

// All are the application's migrations, which migrate runs in name order.
// Our tables live in the app and crawl schemas; the framework's (sessions,
// cache, jobs, workflow) in public. A new database gets the job, company and
// crawl tables from the baseline (they hold the data and were never remade);
// the account tables are the 2026_12_13 ones.
var All = []db.Migration{
	{Name: "2026_12_12_000000_baseline", Run: baseline},
	{Name: "2026_12_12_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "2026_12_12_000002_create_cache_table", Run: cache.CreateTables},
	{Name: "2026_12_12_000003_create_jobs_table", Run: queue.CreateTables},
	{Name: "2026_12_12_000004_create_workflow_tables", Run: workflow.CreateTables},
	{Name: "2026_12_12_000005_create_api_tokens_table", Run: createBetterAuthAPITokensTable},
	{Name: "2026_12_12_100000_recount_employer_open_jobs", Run: recountEmployerOpenJobs},
	{Name: "2026_12_12_200000_drop_old_api_leftovers", Run: dropOldAPILeftovers},

	// The account side, made again for this app (accounts start empty).
	{Name: "2026_12_13_000000_drop_old_account_tables", Run: dropOldAccountTables},
	{Name: "2026_12_13_000001_create_users_table", Run: createUsersTable},
	{Name: "2026_12_13_000002_create_api_tokens_table", Run: createAPITokensTable},
	{Name: "2026_12_13_000003_create_oauth_clients_table", Run: createOAuthClientsTable},
	{Name: "2026_12_13_000004_create_oauth_consents_table", Run: createOAuthConsentsTable},
	{Name: "2026_12_13_000005_create_oauth_refresh_tokens_table", Run: createOAuthRefreshTokensTable},
	{Name: "2026_12_13_000006_create_oauth_keys_table", Run: createOAuthKeysTable},
	{Name: "2026_12_13_000007_create_profiles_table", Run: createProfilesTable},
	{Name: "2026_12_13_000008_create_profile_pages_table", Run: createProfilePagesTable},
	{Name: "2026_12_13_000009_create_resumes_table", Run: createResumesTable},
	{Name: "2026_12_13_000010_create_answers_table", Run: createAnswersTable},
	{Name: "2026_12_13_000011_create_pending_questions_table", Run: createPendingQuestionsTable},
	{Name: "2026_12_13_000012_create_consents_table", Run: createConsentsTable},
	{Name: "2026_12_13_000013_create_saved_jobs_table", Run: createSavedJobsTable},
	{Name: "2026_12_13_000014_create_applications_table", Run: createApplicationsTable},
	{Name: "2026_12_13_000015_create_application_events_table", Run: createApplicationEventsTable},
	{Name: "2026_12_13_000016_create_prepared_applications_table", Run: createPreparedApplicationsTable},
	{Name: "2026_12_13_000017_create_ai_calls_table", Run: createAICallsTable},
	{Name: "2026_12_13_000018_create_admin_log_entries_table", Run: createAdminLogEntriesTable},
	{Name: "2026_12_13_000019_link_job_reports_to_users", Run: linkJobReportsToUsers},
	{Name: "2026_12_13_000020_index_account_foreign_keys", Run: indexAccountForeignKeys},

	// Searching jobs by meaning (package embedding).
	{Name: "2026_12_14_000000_create_job_vectors", Run: createJobVectors},

	// The spoken languages a job asks for (crawl/rules spoken.go).
	{Name: "2026_12_14_000001_add_job_spoken_languages", Run: addJobSpokenLanguages},
	// Each job's application form, read once for everyone (forms.ForJob).
	{Name: "2026_12_14_100000_create_job_forms_table", Run: createJobFormsTable},
	// "How well does this job fit me?", stored per person and job (package fit).
	{Name: "2026_12_15_200000_create_job_fits_table", Run: createJobFitsTable},
	// A fit is rated on the queue: rating, done or failed (fit.Rating).
	{Name: "2026_12_15_210000_add_job_fit_status", Run: addJobFitStatus},
	// When our AI was asked to answer a prepared application's blanks (prepared.Answering).
	{Name: "2026_12_15_120000_add_prepared_ai_asked_at", Run: addPreparedAIAskedAt},
	// The answer our AI was last asked to polish (answers.Polishing).
	{Name: "2026_12_15_130000_add_answers_polish_asked_for", Run: addAnswersPolishAskedFor},
	// Which provider each model call went to (ai/generate).
	{Name: "2026_12_15_220000_add_ai_calls_provider", Run: addAICallsProvider},
	{Name: "2026_12_15_230000_add_resumes_added", Run: addResumesAdded},
	{Name: "2026_12_15_231500_create_billing_accounts", Run: createBillingAccounts},
	{Name: "2026_12_16_170000_create_search_terms_table", Run: createSearchTermsTable},
	// A CV built from an uploaded one points back to it (resumes.BuildMaster).
	{Name: "2026_12_21_120000_add_resumes_rebuilt_from", Run: addResumesRebuiltFrom},
	// The country index covers every job, so it combines with the others.
	{Name: "2026_12_22_090000_widen_jobs_country_index", Run: widenJobsCountryIndex},
}
