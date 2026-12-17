package jobpages

import (
	"encoding/xml"
	"net/url"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/resources"
)

// Browse opens a fixed directory or an ordinary board search. A landing
// page's choice takes precedence over saved filters and location guesses.
func Browse(page resources.BrowsePage) web.Handler {
	return func(r *web.Request) *web.Response {
		meta := head.Head{Title: page.Title, Canonical: head.CurrentURL()}
		if page.Filter == "" {
			head.Merge(r, meta)
			return inertia.Render("Jobs/Browse", inertia.Props{})
		}

		in := r.URL.Query()
		for key := range in {
			if key != "cursor" && searchKey(key) {
				// A hand-edited search belongs on the regular board.
				if !in.Has(page.Filter) {
					in.Set(page.Filter, page.Value)
				}
				return web.Redirect("/?" + in.Encode())
			}
		}
		filters := url.Values{page.Filter: {page.Value}, "sort": {"newest"}}
		if cursor := in.Get("cursor"); cursor != "" {
			filters.Set("cursor", cursor)
			meta.Canonical, meta.Robots = nil, "noindex"
		}
		head.Merge(r, meta)
		return board(r, readerOf(r), addressQuery(filters, ""))
	}
}

// BrowseSitemap lists only the routes registered at startup. It never
// queries the directory or exposes combinations of filters.
func BrowseSitemap(r *web.Request) *web.Response {
	type entry struct {
		Location string `xml:"loc"`
	}
	var doc struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []entry  `xml:"url"`
	}
	for _, page := range resources.BrowsePages {
		doc.URLs = append(doc.URLs, entry{config.From(r).App.URL + page.Path})
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(SitemapHeader+string(data)+"\n").
		WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("Cache-Control", "public, max-age=600")
}
