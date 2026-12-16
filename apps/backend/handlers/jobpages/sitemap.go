package jobpages

import (
	"encoding/xml"

	"go.laravel.com/web"
)

const SitemapFile = "storage/app/public/sitemap-jobs.xml"

// The static index and pages in apps/web/public use the same stylesheet.
const SitemapHeader = xml.Header + `<?xml-stylesheet type="text/css" href="/sitemap.css"?>` + "\n"

// Sitemap serves the hourly snapshot without running a query per visitor.
func Sitemap(*web.Request) *web.Response {
	return web.File(SitemapFile).
		WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("Cache-Control", "public, max-age=600")
}
