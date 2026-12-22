package directory

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.laravel.com/db"
)

// A read with a deadline (a guest's, a shared computation's) must stop in
// Postgres too, not only in Go: on a context that ends, pgx drops the
// connection and sends no cancel, so the statement would run on, holding a
// backend and its memory. So such a read's statements run in a transaction
// whose statement_timeout is what is left of the deadline, stopEarly less:
// Postgres ends the statement first, the transaction rolls back, and the
// connection goes back to the pool whole.
const stopEarly = 250 * time.Millisecond

// limitStatements sets statement_timeout for the rest of the transaction ctx
// is in to what is left of ctx's deadline, less stopEarly; nothing without a
// deadline.
func limitStatements(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return nil
	}
	left := time.Until(deadline) - stopEarly
	if left < time.Millisecond {
		return context.DeadlineExceeded
	}
	_, err := db.Exec(ctx, "select set_config('statement_timeout', ?, true)", strconv.FormatInt(left.Milliseconds(), 10))
	return err
}

// limited runs one statement, fn, in a transaction limited by what is left
// of ctx's deadline (limitStatements), or as it is without one. One
// statement per call: statement_timeout is per statement, so a read of
// several (for you's parts) wraps each, and each gets only the time left.
func limited[T any](ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	if _, ok := ctx.Deadline(); !ok {
		return fn(ctx)
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (T, error) {
		if err := limitStatements(ctx); err != nil {
			var zero T
			return zero, err
		}
		return fn(ctx)
	})
}

// jobVisitCost is what a text search is told each job it opens costs, in
// Postgres's units (a page read is 1). A job's search vector is stored out of
// line, so checking the words on the job itself reads several pages from disk,
// which Postgres's own estimate leaves out: for a word many jobs hold
// ("support" is in half of them) it skipped the word index and opened every
// job of the day (over 15 s cold on the main server). Measured there
// (2026-12-22): about 1.4 ms a job, some 25 units; reads take 0.5 to 1.2 s.
const jobVisitCost = "25"

// limitedWords is limited for a statement that filters jobs by their words:
// it makes Postgres use the word index (jobVisitCost).
func limitedWords[T any](ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (T, error) {
		var zero T
		if err := limitStatements(ctx); err != nil {
			return zero, err
		}
		if _, err := db.Exec(ctx, "set local cpu_tuple_cost = "+jobVisitCost); err != nil {
			return zero, err
		}
		return fn(ctx)
	})
}

// queryCanceled is Postgres's code for a statement stopped by
// statement_timeout (or a cancel request).
const queryCanceled = "57014"

// tookTooLong says err is a read stopped by its time limit.
func tookTooLong(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	failed, ok := errors.AsType[*db.QueryError](err)
	return ok && failed.Code == queryCanceled
}
