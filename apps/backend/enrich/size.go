package enrich

// Headcount bands (company.Sizes): from a stated headcount, or estimated from
// how many jobs a company has open. The estimate is rough on purpose and
// always stored as 'estimated': companies hire for very roughly 2–5% of their
// headcount at any one time, so we take ~20 people per open job.

import (
	"fmt"
	"strings"

	"app/company"
)

// bandFloor is the smallest headcount in each band, in company.Sizes order.
var bandFloor = []int{1, 11, 51, 201, 501, 1001, 5001, 10001}

// peoplePerOpenJob is the estimate's ratio.
const peoplePerOpenJob = 20

// sizeBand is the band a headcount falls in.
func sizeBand(headcount int) company.Size {
	band := company.Sizes[0]
	for i, b := range company.Sizes {
		if headcount >= bandFloor[i] {
			band = b
		}
	}
	return band
}

// estimatedBandSQL is sizeBand(openJobs × peoplePerOpenJob) as SQL over an
// expression of open-job counts; null for none. Built from our constants only.
func estimatedBandSQL(openJobs string) string {
	var whens []string
	for i := len(company.Sizes) - 1; i >= 0; i-- {
		whens = append(whens, fmt.Sprintf("when %s * %d >= %d then '%s'", openJobs, peoplePerOpenJob, bandFloor[i], company.Sizes[i]))
	}
	return fmt.Sprintf("(case when %s = 0 then null %s end)", openJobs, strings.Join(whens, " "))
}
