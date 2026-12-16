// Package sources holds one reader per job site (ATS), each mapping the site's
// public feed onto job.Posting. Adding one: write <ats>.go, add its id to
// job.AllATS, register it in registry.go.
//
// A reader maps fields and nothing more: pay and places are put in one form
// by normalize, text rules run later (rules.Enrich), and a list it can't read
// fails the check (fail.Shape), never reads as "no jobs".
package sources

import (
	"context"
	"math/rand/v2"
	"time"

	"app/crawl/fetch"
	"app/crawl/job"
)

// Source is one job site.
type Source struct {
	ID job.ATS
	// Gap is the minimum time between two requests to this site's hosts.
	Gap time.Duration
	// MaxInFlight is the most companies of this site checked at once (0: no
	// limit). Set it when every company shares one host: past a few, more only
	// queue on that host's gap and hold crawl slots every other site could use.
	// Counted per crawler process.
	MaxInFlight int
	// PaceByDomain: every company is a subdomain of one backend
	// (acme.bamboohr.com), so requests are paced per registrable domain
	// (fetch.PaceKey; Workday per data centre). Pair it with a small MaxInFlight.
	PaceByDomain bool
	// OneRequest: FetchJobs reads the whole list in exactly one request, to a
	// server that answers If-None-Match, so a 304 means the list is as it was
	// (the crawler hands it a fetch.Client.Revalidating view).
	OneRequest bool
	// GlobalJobIDs: its job ids are unique across the whole site (UUIDs, one
	// platform-wide sequence), so two boards listing the same ids list the
	// same jobs. Not where ids restart per company or are a job's path.
	GlobalJobIDs bool

	// Validate refuses a company id that can't be valid here (keeps junk out of URLs).
	Validate func(company string) error
	// FetchJobs fetches every open job of one company.
	FetchJobs func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error)
	// FetchNew (optional), for a site that needs one request per job for its
	// text: fetch only the jobs not in known, and name the known ones still
	// listed. Also the way a source says its list was read only in part.
	// maxDetails > 0: read at most this many new jobs' text this time, when
	// below the source's own budget (a board's first check).
	FetchNew func(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error)
	// SettlePlaces (optional), for a site that names places only by label
	// (Personio's offices): fill the countries of places the rules can't
	// settle, after the crawler put back the ones stated before. Its jobs mark
	// such places Unread KeepLocation.
	SettlePlaces func(ctx context.Context, h *fetch.Client, company string, jobs []job.Posting) ([]job.Posting, error)
	// ListIDs (optional): the list's job ids alone, for a source whose
	// FetchJobs asks more than the list (the truth audit's open-or-gone
	// read). It may stop once every id in wanted was seen (then partial).
	ListIDs func(ctx context.Context, h *fetch.Client, company string, wanted Known) (ids []string, partial bool, err error)
	// NameOf (optional): a readable name from the company id, for a site whose
	// jobs don't name the employer and whose id isn't a name ("nvidia/wd5/…" → "Nvidia").
	NameOf func(company string) string
	// Profile (optional): what this site shows about the company itself, one request.
	Profile *Profile
	// TenantOf (optional), where one employer's account runs several boards
	// (Workday sites, Oracle career sites): the account's part of the id,
	// everything before a "/" ("nvidia/wd5/External" → "nvidia").
	TenantOf func(company string) string
}

// Known is a set of job ids the crawler already holds.
type Known interface {
	Has(id string) bool
	// Len is how many ids are held (0: the crawler holds no job of this board).
	Len() int
}

// IDs is a plain Known.
type IDs map[string]bool

func (s IDs) Has(id string) bool { return s[id] }

func (s IDs) Len() int { return len(s) }

// ProfileField is a field of the company a site can show.
type ProfileField string

const (
	GivesWebsite ProfileField = "website"
	GivesLogo    ProfileField = "logo"
	GivesName    ProfileField = "name"
)

// Profile is how a site shows the company: Gives says which fields it can
// ever have, so nobody asks for what it never shows.
type Profile struct {
	Gives []ProfileField
	Read  func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error)
}

// AtsProfile is the company as its site shows it; a field it doesn't show is "".
type AtsProfile struct {
	// The company's own website (any URL on it), for when its jobs carry none.
	Website string
	// Its logo, as the site shows it (an https image URL).
	Logo string
	// Its name, only from a site whose jobs don't name the employer.
	Name string
}

// NewJobs is what FetchNew found: new jobs in full, known ones still listed by id.
type NewJobs struct {
	Jobs      []job.Posting
	Unchanged []string
	// Partial: the list wasn't read whole, so a stored job missing from it may still be open.
	Partial bool
	// More: new jobs were left unread (over this check's detail budget); the
	// crawler checks the board again soon.
	More bool
}

// DetailTurn picks the new jobs one check reads in full (one request each):
// all of them, or budget of them from a random point in the list (wrapping
// round) when there are more (the smaller of budget and maxDetails when that
// is set). A posting whose page never gives a job stays new, so a fixed start
// would put it at the head of every turn; a moving start lets the rest
// through. more: some were left for a later turn.
func DetailTurn[T any](fresh []T, budget, maxDetails int) (take []T, more bool) {
	if maxDetails > 0 && maxDetails < budget {
		budget = maxDetails
	}
	if len(fresh) <= budget {
		return append([]T(nil), fresh...), false
	}
	start := rand.IntN(len(fresh))
	take = append(append([]T(nil), fresh[start:]...), fresh[:start]...)
	return take[:budget], true
}

// KnownExcept is the known set for callers that want something other than the
// crawler's "fetch every job we don't hold" (the truth audit: only the list's
// ids; crawl:refetch: only the jobs named): every id counts as known (listed
// in Unchanged, never fetched in full) except those in fetch. Len stays the
// number held, so a source's own checks against it still work.
func KnownExcept(held []string, fetch map[string]bool) Known {
	return knownExcept{held: len(held), fetch: fetch}
}

type knownExcept struct {
	held  int
	fetch map[string]bool
}

func (k knownExcept) Has(id string) bool { return !k.fetch[id] }
func (k knownExcept) Len() int           { return k.held }
