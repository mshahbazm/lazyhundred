package commands

import (
	"context"
	"errors"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/crawl/rules"
)

// CrawlPlaces rebuilds crawl/rules/data/places.json from GeoNames
// (`crawl:places <dir>`). Rerun only to refresh the town list:
//
//	curl -LO https://download.geonames.org/export/dump/cities1000.zip && unzip cities1000.zip
//	curl -LO https://download.geonames.org/export/dump/admin1CodesASCII.txt
//	go run . crawl:places <dir with those two files>
//
// The list is embedded in the binary, so rebuild and bump normalize.RulesVersion after.
type CrawlPlaces struct{}

func (*CrawlPlaces) Name() string { return "crawl:places" }
func (*CrawlPlaces) Description() string {
	return "Rebuild the town list (crawl/rules/data/places.json) from GeoNames files"
}
func (*CrawlPlaces) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "DIR", Description: "Folder with cities1000.txt and admin1CodesASCII.txt"}}
}

func (*CrawlPlaces) Run(_ context.Context, c *console.Console) error {
	if len(c.Args) == 0 {
		return errors.New("usage: crawl:places <dir with cities1000.txt and admin1CodesASCII.txt>")
	}
	out, cities, regions, err := rules.BuildPlaces(c.Args[0])
	if err != nil {
		return err
	}
	const file = "crawl/rules/data/places.json"
	if err := os.WriteFile(file, out, 0o644); err != nil {
		return err
	}
	c.Linef("%d city names, %d regions → %s", cities, regions, file)
	return nil
}
