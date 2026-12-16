package previews

import (
	"cmp"
	"path"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/head"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"app/directory"
	"app/resources"
)

// Only named public designs can be rendered. Neither query strings nor
// account data supply text for social cards, even on signed-in pages.
var cards = map[string]resources.Preview{}
var images = map[string]func() ([]byte, error){}

func init() {
	for key, card := range resources.Previews {
		if key != "browse" && key != "cv" && key != "job" {
			cards[key] = card
		}
	}
	for _, page := range resources.BrowsePages {
		card := resources.Previews["browse"]
		card.Title, card.Heading = page.Title, page.Title
		cards["browse-"+path.Base(page.Path)] = card
	}
	for format, page := range resources.CVPages {
		card := resources.Previews["cv"]
		card.Title, card.Heading, card.Description = page.Title, page.Title, page.Description
		cards["cv-"+format] = card
	}
	// The set is fixed at build time. Encode each design only on its first fetch.
	for key, card := range cards {
		images[key] = sync.OnceValues(func() ([]byte, error) { return render(card, false, "") })
	}
}

func Image(key string) ([]byte, error) {
	if load := images[key]; load != nil {
		return load()
	}
	return nil, nil
}

func imageTags(url, alt string) []head.Image {
	return []head.Image{{URL: url, Alt: alt, Width: width, Height: height}}
}

// Defaults also cover pages without public content.
func Defaults() head.Config {
	h := Page("home", "")
	h.Title = "LazyHundred"
	h.Type = "website"
	h.SiteName = "LazyHundred"
	h.TwitterCard = "summary_large_image"
	h.Meta = map[string]string{"og:image:type": "image/png"}
	return head.Config{Defaults: h}
}

func Page(key, url string) head.Head {
	card := cards[key]
	h := head.Head{
		Title: card.Title, Description: card.Description,
		Images: imageTags("/app/share/"+key+"/card.png", strings.TrimSpace(card.Heading+" "+card.Accent)),
	}
	if strings.Contains(card.Title, "LazyHundred") {
		h.TitleTemplate = "%s"
	}
	if url != "" {
		h.Meta = map[string]string{"og:url": url}
	}
	return h
}

func jobLocation(job directory.Summary) string {
	var parts []string
	if job.WorkplaceType != nil {
		if label := resources.Previews["job"].Workplace[string(*job.WorkplaceType)]; label != "" {
			parts = append(parts, label)
		}
	}
	if len(job.Locations) > 0 {
		loc := job.Locations[0]
		city := strings.TrimSpace(cmp.Or(loc.AddressLocality, loc.AddressRegion))
		country := strings.TrimSpace(loc.AddressCountry)
		if region, err := language.ParseRegion(country); err == nil && region.IsCountry() {
			country = cmp.Or(display.English.Regions().Name(region), country)
		}
		// Remote postings often repeat the country in the locality field.
		if strings.EqualFold(city, country) || strings.EqualFold(city, loc.AddressCountry) {
			city = ""
		}
		where := strings.Trim(strings.Join([]string{city, country}, ", "), ", ")
		if where != "" {
			parts = append(parts, where)
		}
	}
	return strings.Join(parts, " · ")
}

func Job(job directory.Summary, url string) head.Head {
	title := cmp.Or(strings.TrimSpace(job.Title), resources.Previews["job"].Heading)
	if job.Employer.Name != "" {
		title += " – " + job.Employer.Name
	}
	desc := resources.Previews["job"].Description
	alt := title
	if place := jobLocation(job); place != "" {
		desc = place + ". " + desc
		alt += " · " + place
	}
	return head.Head{Title: title, Description: desc, Meta: map[string]string{"og:url": url},
		Images: imageTags("/jobs/"+job.ID.String()+"/card.png?v=2-"+strconv.FormatInt(job.UpdatedAt.Unix(), 10), alt)}
}

func JobImage(job directory.Summary) ([]byte, error) {
	card := resources.Previews["job"]
	card.Heading = cmp.Or(strings.TrimSpace(job.Title), card.Heading)
	card.Accent = job.Employer.Name
	return render(card, true, jobLocation(job))
}
