package rules

// ── employer kind ───────────────────────────────────────────────────────────

var (
	staffingName = re(`\b(staffing|personnel|personal(dienstleistung|vermittlung)|workforce solutions|temps|interim)\b`, "i")
	campusName   = re(`\bcampus recruiting\b`, "i")
	agencyName   = re(`\b(recruitment|recruiting|recruiters?|search partners|executive search|headhunt\w*|talent solutions|talent partners|placement|personalberatung)\b`, "i")
	// One client, named as such: "on behalf of our clients" (or the sloppy "our
	// client's needs") is how a service company talks about its customers.
	aboutClient = js(`\b(on behalf of (our|a|my) client(?!s)|our client,? (is|a|an|one)\b|my client,? (is|a|an)\b|we are (currently )?(recruiting|hiring|looking) (for|on behalf of) (a|an|our) client(?!s))`, "i")
)

// EmployerKindFrom is what kind of employer, from its name and how its jobs
// read: "agency", "staffing", or "" (only agencies are told; "direct" needs more than words).
func EmployerKindFrom(name string, descriptions []string) string {
	if staffingName.MatchString(name) {
		return "staffing"
	}
	if !campusName.MatchString(name) && agencyName.MatchString(name) {
		return "agency"
	}
	// An agency writes about its client in most of its jobs: "Our client, a fintech…".
	withClient := 0
	for _, d := range descriptions {
		if aboutClient.MatchString(firstUnits(d, 2500)) {
			withClient++
		}
	}
	if withClient >= 2 && float64(withClient) >= float64(len(descriptions))/2 {
		return "agency"
	}
	return ""
}
