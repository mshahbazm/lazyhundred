package commands

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/schedule"

	"app/apitokens"
	"app/directory"
	"app/embedding"
	"app/oauth"
	"app/resumes"
)

// Schedule lists what `./app schedule:work` runs, and when.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	// Refresh away from the top-of-hour maintenance jobs.
	s.Command("sitemap:build").HourlyAt(17).WithoutOverlapping()

	s.Call("directory:expire-search-terms", directory.ExpireSearchTerms).EveryTenMinutes()

	// AI apps register themselves before anyone allows them: one nobody
	// allowed within a month is deleted.
	s.Call("oauth:sweep-unused-apps", func(ctx context.Context) error {
		removed, err := oauth.SweepUnusedClients(ctx, time.Now())
		if removed > 0 {
			slog.InfoContext(ctx, "unused AI apps removed", "count", removed)
		}
		return err
	}).Hourly()

	// Every refresh leaves a spent token behind: drop the expired ones.
	s.Call("oauth:delete-expired-refresh-tokens", func(ctx context.Context) error {
		removed, err := oauth.DeleteExpiredRefreshTokens(ctx, time.Now())
		if removed > 0 {
			slog.InfoContext(ctx, "expired refresh tokens removed", "count", removed)
		}
		return err
	}).Hourly()

	// Extension tokens past their expiry sign no one in: drop them.
	s.Call("apitokens:delete-expired", func(ctx context.Context) error {
		removed, err := apitokens.DeleteExpired(ctx)
		if removed > 0 {
			slog.InfoContext(ctx, "expired extension tokens removed", "count", removed)
		}
		return err
	}).Hourly()

	// Searching by meaning starts in two indexes (630 MB) that the main server's
	// memory keeps losing to everything else: read them in again so a search
	// doesn't find them on disk (`embed:prewarm` by hand reads the vectors too). Quiet when pg_prewarm is missing
	// (a dev machine, or before it is created): the error is logged.
	s.Call("embed:prewarm", func(ctx context.Context) error {
		return embedding.Prewarm(ctx, false, func(string, int64) {})
	}).Hourly()

	// CVs uploaded while we had no AI (or whose reading was lost) are read
	// once we have it; a tailored CV whose writing was lost is marked failed.
	s.Call("resumes:read-waiting", func(ctx context.Context) error {
		queued, err := resumes.ReadWaiting(ctx)
		if queued > 0 {
			slog.InfoContext(ctx, "waiting CVs queued for reading", "count", queued)
		}
		if err != nil {
			return err
		}
		lost, err := resumes.FailLostWritings(ctx)
		if lost > 0 {
			slog.InfoContext(ctx, "lost CV writings marked failed", "count", lost)
		}
		return err
	}).EveryMinute()
}
