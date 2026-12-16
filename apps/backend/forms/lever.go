package forms

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/apply"
	"app/crawl/fetch"
	"app/crawl/text"
)

// Lever: no form API, so we read the public apply page.
//
//	GET https://jobs.lever.co/{slug}/{id}/apply   (jobs.eu.lever.co for "eu:{slug}")
//
// The standard fields (name, email, phone, current company, location, CV,
// links) are plain inputs with fixed names; their label and "required" mark
// sit just before them. Each custom card carries its whole definition as JSON
// in a hidden cards[<id>][baseTemplate] input, and its fields are named
// cards[<id>][field<i>]. EEO selects (eeo[…]) are demographic. The
// location-based surveys (surveysResponses[…]) are optional EEO surveys,
// left to the person on the page.

var leverStandard = []struct {
	name        string
	kind        string
	demographic bool
}{
	{"resume", "file", false},
	{"name", "text", false},
	{"pronouns", "multiselect", true},
	{"email", "email", false},
	{"phone", "phone", false},
	{"location", "location", false},
	{"org", "text", false},
	{"urls[LinkedIn]", "url", false},
	{"urls[Twitter]", "url", false},
	{"urls[GitHub]", "url", false},
	{"urls[Portfolio]", "url", false},
	{"urls[Other]", "url", false},
	{"comments", "textarea", false},
}

var leverCardTypes = map[string]string{
	"multiple-choice": "select", // radio buttons
	"multiple-select": "multiselect",
	"dropdown":        "select",
	"text":            "text",
	"textarea":        "textarea",
	"university":      "text",
	"file-upload":     "file",
	"date":            "date",
}

type leverCardField struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
	Options     []struct {
		Text string `json:"text"`
	} `json:"options"`
}

var (
	leverTag       = regexp.MustCompile(`<[^>]+>`)
	leverMarks     = regexp.MustCompile(`[✱*]`)
	leverSpace     = regexp.MustCompile(`\s+`)
	leverRequired  = regexp.MustCompile(`class="required"`)
	leverEEO       = regexp.MustCompile(`<select[^>]*\sname="(eeo\[[^"\]]+\])"[^>]*>([\s\S]*?)</select>`)
	leverOption    = regexp.MustCompile(`<option[^>]*value="([^"]*)"[^>]*>([\s\S]*?)</option>`)
	leverCard      = regexp.MustCompile(`<input[^>]*name="cards\[([0-9a-f-]+)\]\[baseTemplate\]"[^>]*>`)
	leverCardValue = regexp.MustCompile(`\svalue="([^"]*)"`)
)

// readLever reads the form of a posting; company is the feed slug ("acme",
// or "eu:acme" for Lever's EU region).
func readLever(ctx context.Context, company, posting string) ([]apply.Question, error) {
	slug, eu := strings.CutPrefix(company, "eu:")
	if !text.IsSlug(slug) || !postingID.MatchString(posting) {
		return nil, nil // not a form we can find: unsupported, not worth retrying
	}
	host := "https://jobs.lever.co/"
	if eu {
		host = "https://jobs.eu.lever.co/"
	}
	html, err := client.Text(ctx, host+url.PathEscape(slug)+"/"+posting+"/apply",
		fetch.Gap(time.Second), fetch.Header("Accept", "text/html"))
	if err != nil {
		return nil, err
	}
	// No application form on the page (closed, or a page we don't know): the extension reads it.
	if !strings.Contains(html, `name="email"`) {
		return nil, nil
	}
	out := []apply.Question{}
	for _, s := range leverStandard {
		label, required, ok := leverStandardField(html, s.name)
		if !ok {
			continue
		}
		if label == "" {
			label = s.name
		}
		var options []apply.Option
		if s.kind == "multiselect" {
			options = leverCheckboxes(html, s.name)
		}
		out = append(out, apply.NewQuestion(apply.QuestionInput{
			ID: s.name, Label: label, Type: s.kind, Required: required, Options: options, Demographic: s.demographic,
		}))
	}
	out = append(out, leverCards(html)...)
	return append(out, leverEEOSelects(html)...), nil
}

func tagText(html string) string {
	s := text.DecodeEntities(leverTag.ReplaceAllString(html, " "))
	return strings.TrimSpace(leverSpace.ReplaceAllString(leverMarks.ReplaceAllString(s, " "), " "))
}

// leverStandardField is the label just before the input named name, and
// whether it is marked required.
func leverStandardField(html, name string) (label string, required, ok bool) {
	input := regexp.MustCompile(`<(input|textarea|select)[^>]*\sname="` + regexp.QuoteMeta(name) + `"`)
	loc := input.FindStringIndex(html)
	if loc == nil {
		return "", false, false
	}
	at := loc[0]
	labelAt := strings.LastIndex(html[:at], `class="application-label`)
	if labelAt < 0 || at-labelAt > 4000 {
		return "", false, false
	}
	open := strings.Index(html[labelAt:], ">")
	if open < 0 {
		return "", false, false
	}
	open += labelAt + 1
	end := strings.Index(html[open:], "</div>")
	if end < 0 || open+end > at {
		return "", false, false
	}
	inner := html[open : open+end]
	return tagText(inner), leverRequired.MatchString(inner), true
}

// leverCheckboxes are the choices of a standard multi-choice field (pronouns).
func leverCheckboxes(html, name string) []apply.Option {
	box := regexp.MustCompile(`<input[^>]*type="checkbox"[^>]*name="` + regexp.QuoteMeta(name) + `"[^>]*value="([^"]*)"`)
	var out []apply.Option
	for _, m := range box.FindAllStringSubmatch(html, -1) {
		v := text.DecodeEntities(m[1])
		out = append(out, apply.Option{Label: v, Value: v})
	}
	return out
}

func leverEEOSelects(html string) []apply.Question {
	var out []apply.Question
	for _, m := range leverEEO.FindAllStringSubmatch(html, -1) {
		name := m[1]
		label, _, _ := leverStandardField(html, name)
		if label == "" {
			label = name
		}
		var options []apply.Option
		for _, o := range leverOption.FindAllStringSubmatch(m[2], -1) {
			if o[1] == "" {
				continue
			}
			options = append(options, apply.Option{Label: tagText(o[2]), Value: text.DecodeEntities(o[1])})
		}
		out = append(out, apply.NewQuestion(apply.QuestionInput{
			ID: name, Label: label, Type: "select", Options: options, Demographic: true,
		}))
	}
	return out
}

func leverCards(html string) []apply.Question {
	var out []apply.Question
	for _, m := range leverCard.FindAllStringSubmatch(html, -1) {
		value := leverCardValue.FindStringSubmatch(m[0])
		if value == nil || value[1] == "" {
			continue
		}
		var card struct {
			Fields []leverCardField `json:"fields"`
		}
		if json.Unmarshal([]byte(text.DecodeEntities(value[1])), &card) != nil {
			continue
		}
		for i, f := range card.Fields {
			if f.Text == "" {
				continue
			}
			kind, ok := leverCardTypes[f.Type]
			if !ok {
				kind = "text"
			}
			var options []apply.Option
			for _, o := range f.Options {
				if o.Text != "" {
					options = append(options, apply.Option{Label: o.Text, Value: o.Text})
				}
			}
			out = append(out, apply.NewQuestion(apply.QuestionInput{
				ID:          "cards[" + m[1] + "][field" + strconv.Itoa(i) + "]",
				Label:       f.Text,
				Description: f.Description,
				Type:        kind,
				Required:    f.Required,
				Options:     options,
			}))
		}
	}
	return out
}
