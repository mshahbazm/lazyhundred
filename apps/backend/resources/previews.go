package resources

import (
	_ "embed"
	"encoding/json"
)

// Like the initial HTML, social cards use the public English copy.
type Preview struct {
	Title, Description   string
	Art, Heading, Accent string
	Workplace            map[string]string
}

//go:embed js/i18n/locales/previews.en.json
var previewJSON []byte

var Previews map[string]Preview

func init() {
	if err := json.Unmarshal(previewJSON, &Previews); err != nil {
		panic(err)
	}
}
