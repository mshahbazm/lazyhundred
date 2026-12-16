package resources

import (
	_ "embed"
	"encoding/json"
)

// The board, its browse links and the sitemap all use the same fixed paths.
// Titles in the initial HTML use the site's default language.
type BrowsePage struct {
	Path   string
	Title  string
	Filter string
	Value  string
}

//go:embed js/i18n/locales/browse.en.json
var browseJSON []byte

var BrowsePages []BrowsePage

func init() {
	if err := json.Unmarshal(browseJSON, &BrowsePages); err != nil {
		panic(err)
	}
}
