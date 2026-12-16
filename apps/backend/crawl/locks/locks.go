// Package locks holds the crawler's advisory locks, all held to the end of
// their transaction. Two-key form: (kind, hashtext(key)), one kind per thing
// locked, so locks of different kinds can never collide in one 32-bit hash
// space (and none shares the one-key space other code uses). The order they
// are taken in: a website's, a tenant's, the employers' (Employers), then rows.
package locks

import (
	"context"
	"slices"

	"go.laravel.com/db"
)

// Kind is one namespace of locks. Never reuse or renumber one: the TypeScript
// crawler takes the same ones while both run on one database.
type Kind int

const (
	// Employer is shared by a crawler save, exclusive by a merge or a website change.
	Employer Kind = 7301
	// EmployerWebsite (a bare domain) is exclusive by whoever gives it to an employer.
	EmployerWebsite Kind = 7302
	// Tenant is one account on an ATS with several boards ("workday:nvidia"): a crawler save making its employer.
	Tenant Kind = 7303
	// DiscoverClaim is scheduled discovery's claim: one job runs at a time across processes.
	DiscoverClaim Kind = 7304
)

// Mode says whether others may hold the same lock at once.
type Mode bool

const (
	Exclusive Mode = false
	Shared    Mode = true
)

// Take takes one advisory lock until ctx's transaction ends.
func Take(ctx context.Context, kind Kind, key string, mode Mode) error {
	fn := "pg_advisory_xact_lock"
	if mode == Shared {
		fn = "pg_advisory_xact_lock_shared"
	}
	_, err := db.Exec(ctx, "select "+fn+"(?::int, hashtext(?))", int(kind), key)
	return err
}

// Employers locks employers: shared by a crawler save (many at once),
// exclusive by a merge or a website change. Several are taken in id order, so
// two takers can't wait on each other.
func Employers(ctx context.Context, ids []string, mode Mode) error {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	for _, id := range slices.Compact(sorted) {
		if err := Take(ctx, Employer, id, mode); err != nil {
			return err
		}
	}
	return nil
}
