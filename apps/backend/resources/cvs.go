package resources

import (
	_ "embed"
	"encoding/json"
)

// The public CV pages use the dashboard's English copy in the initial HTML.
type CVPage struct {
	Title       string
	Description string
}

//go:embed js/i18n/locales/cv-pages.en.json
var cvJSON []byte

var CVPages map[string]CVPage

func init() {
	if err := json.Unmarshal(cvJSON, &CVPages); err != nil {
		panic(err)
	}
}
