package careers

import (
	"context"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"app/crawl/fetch"
)

const (
	// maxSitemapFiles: the sitemap files read for one site (an index and what it points to count each).
	maxSitemapFiles = 3
	// maxSitemapLinks: the careers-looking pages one sitemap read hands on.
	maxSitemapLinks = 3
	// maxSitemapDepth: a careers page is near the top of a site; /blog/… and /news/… posts about jobs are not.
	maxSitemapDepth = 3
)

var (
	sitemapLoc = regexp.MustCompile(`(?is)<loc>\s*(?:<!\[CDATA\[)?\s*([^<\]\s]+)\s*(?:\]\]>)?\s*</loc>`)
	// In a sitemap index, the files that list a site's own pages (not its posts, products or images).
	sitemapPages = regexp.MustCompile(`(?i)page|general|main`)
	// maxSitemapEntries: the addresses read from one file (a sitemap may list hundreds of thousands).
	maxSitemapEntries = 50_000
	notCareers        = regexp.MustCompile(`(?i)/(blog|news|press|article|articles|post|posts|story|stories|insights|resources|events?)/`)
)

// sitemapLinks is the careers-looking pages listed in the sitemaps a site's
// robots.txt names, best (shortest) first. Only files the site itself offered
// are read: nothing is guessed. Files on another host, and .gz files, are skipped.
func sitemapLinks(ctx context.Context, http *fetch.Client, sitemaps []string, domain string, pages *int) []string {
	var found []string
	for read := 0; len(sitemaps) > 0 && read < maxSitemapFiles && ctx.Err() == nil; {
		file := sitemaps[0]
		sitemaps = sitemaps[1:]
		if u, err := url.Parse(file); err != nil || !onSite(u.Hostname(), domain) || strings.HasSuffix(strings.ToLower(u.Path), ".gz") {
			continue
		}
		read++
		*pages++
		xml, err := http.Text(ctx, file, fetch.Header("Accept", "application/xml,text/xml,*/*;q=0.5"))
		if err != nil {
			continue
		}
		index := strings.Contains(xml, "<sitemapindex")
		for _, m := range sitemapLoc.FindAllStringSubmatch(xml, maxSitemapEntries) {
			loc := strings.ReplaceAll(m[1], "&amp;", "&")
			if index {
				// Only files that list the site's own pages, by the file's name (not its host).
				if u, err := url.Parse(loc); err == nil && sitemapPages.MatchString(u.Path) {
					sitemaps = append(sitemaps, loc)
				}
				continue
			}
			if u, err := url.Parse(loc); err == nil && careersPage(u, domain) {
				u.Scheme, u.Host, u.Fragment = "https", strings.ToLower(u.Host), ""
				found = append(found, u.String())
			}
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return len(found[i]) < len(found[j]) })
	var out []string
	seen := map[string]bool{}
	for _, f := range found {
		if key := strings.TrimSuffix(f, "/"); !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	return out[:min(len(out), maxSitemapLinks)]
}

// careersPage says whether a sitemap address looks like the careers page, not a post about jobs.
func careersPage(u *url.URL, domain string) bool {
	if u.Scheme != "https" && u.Scheme != "http" || !onSite(u.Hostname(), domain) {
		return false
	}
	return len(strings.Split(strings.Trim(u.Path, "/"), "/")) <= maxSitemapDepth &&
		careersWords.MatchString(u.Path) && !notCareers.MatchString(u.Path+"/")
}

func onSite(host, domain string) bool {
	host = strings.ToLower(host)
	return host == domain || strings.HasSuffix(host, "."+domain)
}
