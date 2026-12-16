package sources

import (
	"fmt"

	"app/crawl/job"
)

// All is every site we read, by id. Each reader's file defines its Source.
var All = map[job.ATS]*Source{}

// register adds a reader; called from each reader file's init.
func register(s *Source) *Source {
	if _, dup := All[s.ID]; dup {
		panic("sources: registered twice: " + string(s.ID))
	}
	All[s.ID] = s
	return s
}

// For is the reader of one site.
func For(id job.ATS) (*Source, error) {
	s, ok := All[id]
	if !ok {
		return nil, fmt.Errorf("unknown ATS: %s", id)
	}
	return s, nil
}

// Missing lists the sites in job.AllATS with no reader registered (the check command refuses to run while any is).
func Missing() []job.ATS {
	var out []job.ATS
	for _, id := range job.AllATS {
		if All[id] == nil {
			out = append(out, id)
		}
	}
	return out
}
