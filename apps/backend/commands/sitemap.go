package commands

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/directory"
	"app/handlers/jobpages"
)

type BuildSitemap struct{}

func (*BuildSitemap) Name() string        { return "sitemap:build" }
func (*BuildSitemap) Description() string { return "Refresh the public sitemap of recent jobs" }

type sitemapURL struct {
	Location string `xml:"loc"`
	Modified string `xml:"lastmod"`
}

type jobSitemap struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

// The scheduler and web server share storage. Publish by rename so a failed
// refresh leaves the last complete document available to search engines.
func (*BuildSitemap) Run(ctx context.Context, c *console.Console) error {
	app := config.From(ctx).App
	jobs, err := directory.SitemapJobs(ctx, date.Now(ctx))
	if err != nil {
		return err
	}
	var doc jobSitemap
	for _, job := range jobs {
		doc.URLs = append(doc.URLs, sitemapURL{
			Location: app.URL + jobpages.PathOf(job.ID, job.Title, job.Employer),
			Modified: job.Changed.UTC().Format(time.RFC3339),
		})
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(app.BasePath, jobpages.SitemapFile)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(target), "jobs-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append([]byte(jobpages.SitemapHeader), data...))
	if closeErr := file.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(file.Name(), target); err != nil {
		return err
	}
	c.Successf("Published %d public job URLs.", len(jobs))
	return nil
}
