package commands

import (
	"slices"

	laravel "go.laravel.com"
)

// All lists the app's console commands (./app <name>).
var All = slices.Concat([]laravel.Command{
	&AdminGrant{},
	&AdminRevoke{},
	&AICompare{},
	&DataKey{},
	&Embedder{},
	&EmbedBackfill{},
	&EmbedIndex{},
	&EmbedPrewarm{},
	&SearchEval{},
	&MatchEval{},
	&BuildSitemap{},
	&MigrateCVs{},
	&Enricher{},
	&EnrichBackfill{},
	&PlanSet{},
}, crawlCommands, auditCommands, statsCommands, repairCommands, discoverCommands)
