package discover

// Stapply's public list of company boards: one CSV naming every board they
// read, across all their ATSs. `stapply [--only ats,…]`
//
// Licence: CC0 1.0 (data.stapply.ai), so commercial use is fine. Only the
// board addresses are read, never their jobs: the crawler reads each board
// itself, and its first check is the proof the board exists.
//
// Not found here: a board on the company's own host (careers.acme.com on
// Teamtailor), which may be one we already watch under its ATS address.

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"app/crawl/fetch"
	"app/crawl/shapes"
)

const (
	stapplyOrigin    = "https://storage.stapply.ai"
	stapplyCompanies = "/jobs/v1/companies.csv"
)

var stapplyWay = Way{
	Name:  ViaStapply,
	About: "Stapply's public list of company boards (CC0), one file",
	Run:   stapply,
}

func stapply(ctx context.Context, r *Run) error {
	// ~20 MB for ~200,000 boards (2026-12).
	client := fetch.New(fetch.Config{Gap: time.Second, Timeout: 120 * time.Second, Retries: 3})
	robots, err := client.FetchRobots(r.Stop, stapplyOrigin)
	if err != nil {
		return err
	}
	if !robots(stapplyCompanies) {
		r.Logf("  stapply: robots.txt disallows the list, skipped")
		return nil
	}
	text, err := client.Text(r.Stop, stapplyOrigin+stapplyCompanies, fetch.Header("Accept", "text/csv"))
	if err != nil {
		return err
	}
	rows, found, err := stapplyBoards(text)
	if err != nil {
		return err
	}
	if _, err := r.Save(ctx, found); err != nil {
		return err
	}
	r.Logf("  stapply: %d boards listed, %d on sites we know", rows, len(found))
	return nil
}

// stapplyBoards is how many boards the CSV lists, and those on sites we know, by their address.
func stapplyBoards(text string) (rows int, found []shapes.Found, err error) {
	in := csv.NewReader(strings.NewReader(text))
	head, err := in.Read()
	if err != nil {
		return 0, nil, fmt.Errorf("stapply list: %w", err)
	}
	address := slices.Index(head, "url")
	if address < 0 {
		return 0, nil, errors.New("stapply list: no url column")
	}
	for {
		row, err := in.Read()
		if errors.Is(err, io.EOF) {
			return rows, found, nil
		}
		if err != nil {
			return rows, nil, fmt.Errorf("stapply list: %w", err)
		}
		rows++
		if f, ok := shapes.CompanyFromURL(row[address]); ok {
			found = append(found, f)
		}
	}
}
