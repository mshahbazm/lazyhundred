package directory

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/crypt"

	"app/pg"
	"app/posting"
)

// SearchPage keeps usable jobs separate for API clients. The board and
// extensions place each preview at its position in the combined page.
type SearchPage struct {
	Page[Summary]
	EarlyAccess *EarlyAccess
}

type EarlyCount struct {
	Count int  `json:"count"`
	More  bool `json:"more"`
	Days  int  `json:"days"`
}

type EarlyAccess struct {
	EarlyCount
	Previews []LockedJob `json:"previews"`
	// ProURL is where a click on a locked job goes (the Pro page), set by the
	// route; clients that know it already ignore it.
	ProURL string `json:"proUrl,omitzero"`
}

// LockedJob is an allowlist. Never embed Summary or a raw posting here.
// Even titles and location text can contain an employer, URL or requisition ID.
// A locked job is a real job shown with few details: a role, where, and how
// new. Salary and Skills stay in the shape for clients already installed,
// always empty.
type LockedJob struct {
	Position           int                    `json:"position"`
	Title              string                 `json:"title"`
	Category           *posting.Category      `json:"category"`
	Seniority          *posting.Seniority     `json:"seniority"`
	WorkplaceType      *posting.WorkplaceType `json:"workplaceType"`
	Country            string                 `json:"country"`
	ApplicantLocations []string               `json:"applicantLocations"`
	Salary             *Salary                `json:"salary"`
	Skills             []string               `json:"skills"`
	AgeHours           int                    `json:"ageHours"`
}

// Only return recognized role phrases. Other languages and uncommon titles
// fall back to the localized category and level in the client.
var rolePhrase = regexp.MustCompile(`(?i)\b(?:(?:` +
	`senior|junior|staff|principal|lead|associate|assistant|regional|business|technical|digital|product|customer|client|` +
	`account|sales|marketing|operations|support|success|service|development|project|program|data|machine learning|platform|` +
	`systems|cloud|security|network|software|web|mobile|front[ -]?end|back[ -]?end|full[ -]?stack|devops|site reliability|` +
	`quality assurance|qa|ux|ui|graphic|content|social media|financial|human resources|administrative|executive|registered|` +
	`virtual|retail|store|supply chain|warehouse|field|mechanical|electrical|civil|design|research|clinical|transport|steel|` +
	`growth|construction|investment|fund|payroll|insurance|logistics|healthcare|medical|legal|revenue|performance|e-commerce` +
	`) ){0,4}(?:engineer|developer|manager|designer|scientist|analyst|specialist|representative|associate|coordinator|` +
	`consultant|architect|director|technician|administrator|assistant|accountant|bookkeeper|recruiter|writer|nurse|driver|` +
	`operator|teacher|intern|supervisor|executive|advisor|cashier|pharmacist|therapist|physician|agent|clerk|strategist|` +
	`trainer|lead|estimator|draftsperson|qualifier|support|officer|controller|partner|auditor|editor|technologist)\b`)

type previewRow struct{ summaryRow }

func (row previewRow) locked(now time.Time) LockedJob {
	stamp := row.postedAt()
	job := LockedJob{
		Title: rolePhrase.FindString(row.Title), Category: row.Category, Seniority: row.Seniority,
		WorkplaceType: row.WorkplaceType, AgeHours: max(0, int(now.Sub(stamp).Hours())),
		ApplicantLocations: []string{}, Skills: []string{},
	}
	for _, p := range row.Locations.V {
		if isCountry(p.AddressCountry) {
			job.Country = p.AddressCountry
			break
		}
	}
	for _, code := range row.ApplicantLocations {
		if isCountry(code) || code == "WORLDWIDE" || slices.Contains(regionNames, code) {
			job.ApplicantLocations = append(job.ApplicantLocations, code)
		}
	}
	return job
}

const (
	previewTimeout = 1200 * time.Millisecond
	countLimit     = 50
	openPerPreview = 3
	mixedPrefix    = "ea."
)

// A locked key includes a posting ID. Encrypt the whole continuation so
// readers cannot recover it. The cursor never decides entitlement.
type searchCursor struct {
	Sort         Sort
	Open         string
	OpenDone     bool
	SincePreview int
	LastTime     time.Time
	LastID       uuid.UUID
	LockedDone   bool
	// MoreMatches: a list of matches only reached the end of what the plan
	// shows ranked; every later page (previews only) says so too.
	MoreMatches bool
	EarlyCount
}

// List interleaves Early Access previews with the reader’s open results.
func List(ctx context.Context, r Reader, q Query) (SearchPage, error) {
	state := searchCursor{Sort: q.Sort}
	if token, mixed := strings.CutPrefix(q.Cursor, mixedPrefix); mixed {
		var err error
		state, err = crypt.Decrypt[searchCursor](ctx, token)
		if err != nil || state.Sort == "" {
			return SearchPage{}, invalidCursor()
		}
		if state.Sort != q.Sort || r.Fresh {
			return SearchPage{}, otherSort()
		}
	} else if r.Fresh || q.Cursor != "" {
		// Existing clients can finish a search started with an open-only cursor.
		page, err := listOpen(ctx, r, q)
		return SearchPage{Page: page}, err
	}

	// With "for you" showing only matches, the previews are matches too.
	var only []uuid.UUID
	if q.Sort == ForYou && q.MatchesOnly && r.somebody() {
		if ids, ok := lockedMatches(ctx, r, q); ok {
			only = ids
			if only == nil {
				only = []uuid.UUID{}
			}
		}
	}
	var rows []previewRow
	if !state.LockedDone && (only == nil || len(only) > 0) {
		read := q.Limit + 1
		if q.Cursor == "" {
			read = max(read, countLimit+1)
		}
		var err error
		rows, err = readLocked(ctx, r, q.Filters, state, read, only)
		if err != nil {
			if ctx.Err() != nil || state.OpenDone || (q.PostedDays > 0 && time.Duration(q.PostedDays)*day <= r.Delay()) {
				if tookTooLong(err) {
					return SearchPage{}, ErrTooSlow
				}
				return SearchPage{}, err
			}
			// A slow preview query must not make open listings unavailable.
			slog.WarnContext(ctx, "early access unavailable", "error", err)
			q.Cursor = state.Open
			page, err := listOpen(ctx, r, q)
			return SearchPage{Page: page}, err
		}
		if q.Cursor == "" {
			state.EarlyCount = EarlyCount{Count: min(len(rows), countLimit), More: len(rows) > countLimit, Days: int(r.Delay() / day)}
		}
	}

	// Reserve one slot after every three open jobs, carrying partial groups
	// across pages. If either side runs out, the other fills the page.
	slots := min(len(rows), (q.Limit+state.SincePreview)/(openPerPreview+1))
	page := SearchPage{Page: Page[Summary]{Items: []Summary{}}}
	if !state.OpenDone && slots < q.Limit {
		open := q
		open.Cursor = state.Open
		open.Limit -= slots
		var err error
		page.Page, err = listOpen(ctx, r, open)
		if err != nil {
			return SearchPage{}, err
		}
		state.OpenDone = page.Next == nil
		if !state.OpenDone {
			state.Open = *page.Next
		}
		state.MoreMatches = state.MoreMatches || (q.MatchesOnly && page.MoreMatches)
	}
	page.MoreMatches = page.MoreMatches || state.MoreMatches
	if state.Count == 0 {
		return page, nil
	}
	access := &EarlyAccess{EarlyCount: state.EarlyCount, Previews: []LockedJob{}}
	page.EarlyAccess = access
	n := min(len(rows), q.Limit-len(page.Items))
	for i, row := range rows[:n] {
		job := row.locked(r.Now)
		job.Position = min(len(page.Items), (i+1)*openPerPreview-state.SincePreview) + i
		access.Previews = append(access.Previews, job)
	}
	state.SincePreview = min(openPerPreview, max(0, state.SincePreview+len(page.Items)-openPerPreview*n))
	state.LockedDone = n == len(rows)
	if n > 0 {
		state.LastID = rows[n-1].ID
		state.LastTime = rows[n-1].postedAt()
	}
	page.Next = nil
	if !state.OpenDone || !state.LockedDone {
		token, err := crypt.Encrypt(ctx, state)
		if err != nil {
			return SearchPage{}, err
		}
		next := mixedPrefix + token
		page.Next = &next
	}
	return page, nil
}

// readLocked reads the previews, newest first; only, when not nil, is the
// jobs they may be.
func readLocked(ctx context.Context, r Reader, f Filters, state searchCursor, limit int, only []uuid.UUID) ([]previewRow, error) {
	ctx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	f, err := currentEmployers(ctx, f)
	if err != nil {
		return nil, err
	}
	query := where(mainT.from(), newerConditions(r, f)).
		SelectRaw(`j.id, j.title, j.category, j.seniority, j.workplace_type, j.locations, j.applicant_locations,
			j.date_posted, j.first_seen_at`)
	if state.LastID != uuid.Nil() {
		query = query.WhereRaw("("+mainT.postedAt()+", j.id) < (?::timestamptz, ?::uuid)", state.LastTime, state.LastID)
	}
	if only != nil {
		query = query.WhereRaw("j.id = any(?::uuid[])", pg.UUIDs(only))
	}
	return limited(ctx, query.OrderByRaw(mainT.postedAt() + " desc, j.id desc").Limit(limit).Get[previewRow])
}

func newerConditions(r Reader, f Filters) []clause {
	return append(matching(r, f, false),
		cond(mainT.postedAt()+" > ? and "+mainT.postedAt()+" <= ?", r.cutoff(), r.Now),
		cond("(j.valid_through is null or j.valid_through > ?)", r.Now))
}
