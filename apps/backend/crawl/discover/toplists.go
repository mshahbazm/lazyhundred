package discover

// Public top-sites lists: careers_page `--top N [--list name]` reads the first
// N domains of one as websites to check, to find companies we don't know yet.
// The data is resold later (the company/job data), so the default list must be
// one whose licence allows commercial use. Each loader names its licence.
//
//   majestic       (default) The Majestic Million: the million domains with the
//                  most referring subnets, rebuilt daily. Licence: Creative
//                  Commons Attribution 3.0 Unported (CC BY 3.0), per
//                  majestic.com/reports/majestic-million: commercial use is
//                  fine with attribution ("Majestic Million, majestic.com").
//                  One CSV (~80 MB) at downloads.majestic.com; it serves byte
//                  ranges, so only the first N lines' worth is fetched.
//                  majestic.com's robots.txt doesn't cover the download host.
//   tranco         The Tranco daily list (tranco-list.eu). Free, cite the
//                  list, but it combines five providers' rankings under their
//                  own licences, one of which (Cloudflare Radar) is CC BY-NC 4.0:
//                  non-commercial. Not the default for that reason. The zip
//                  the site links is used (its /api is disallowed in robots.txt).
//   tranco:<id>    A Tranco list someone configured (tranco-list.eu/configure,
//                  needs an account), e.g. without Cloudflare Radar; anyone can
//                  then download it by id. Its licence is that of the providers
//                  chosen for it (Majestic CC BY 3.0, CrUX CC BY-SA 4.0, Cisco
//                  Umbrella free of charge, Farsight: check).

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fetch"
)

// TopLists are the --list names.
var TopLists = []string{"majestic", "tranco", "tranco:<id>"}

func topListClient() *fetch.Client {
	return fetch.New(fetch.Config{Timeout: 300 * time.Second, Retries: 2, MaxBytes: 256 << 20})
}

var trancoID = regexp.MustCompile(`(?i)^tranco:([A-Z0-9]{3,10})$`)

// TopDomains is the top n domains of a list (see above), best first.
func TopDomains(stop context.Context, list string, n int) ([]string, error) {
	client := topListClient()
	switch list {
	case "majestic":
		return majestic(stop, client, n)
	case "tranco":
		return tranco(stop, client, n)
	}
	if m := trancoID.FindStringSubmatch(list); m != nil {
		return trancoList(stop, client, m[1], n)
	}
	return nil, fmt.Errorf("unknown --list %q: one of %s", list, strings.Join(TopLists, ", "))
}

// Licence: CC BY 3.0 (commercial use allowed, with attribution).
const majesticURL = "https://downloads.majestic.com/majestic_million.csv"

// Lines run ~70 bytes; this leaves room, and a short read is simply cut at the last whole line.
const majesticBytesPerLine = 160

// majestic reads "GlobalRank,TldRank,Domain,…" lines; the domain is the third column.
func majestic(stop context.Context, client *fetch.Client, n int) ([]string, error) {
	rng := fmt.Sprintf("bytes=0-%d", 4096+n*majesticBytesPerLine)
	b, err := client.Bytes(stop, majesticURL, fetch.Header("Accept", "text/csv"), fetch.Header("Range", rng))
	if err != nil {
		return nil, err
	}
	csv := string(b)
	lines := strings.Split(csv, "\n")
	if !strings.HasPrefix(lines[0], "GlobalRank,") {
		return nil, errors.New("Majestic Million: unexpected header")
	}
	// A ranged read ends mid-line: drop the last, possibly partial, one (unless the file ended).
	whole := lines
	if !strings.HasSuffix(csv, "\n") {
		whole = lines[:len(lines)-1]
	}
	return firstColumn(whole[1:], 2, n), nil
}

// Licence: mixed; includes Cloudflare Radar, CC BY-NC 4.0 (non-commercial).
const trancoDailyURL = "https://tranco-list.eu/top-1m.csv.zip"

func tranco(stop context.Context, client *fetch.Client, n int) ([]string, error) {
	b, err := client.Bytes(stop, trancoDailyURL, fetch.Header("Accept", "application/zip"))
	if err != nil {
		return nil, err
	}
	csv, err := firstZipEntry(b)
	if err != nil {
		return nil, err
	}
	return firstColumn(strings.Split(string(csv), "\n"), 1, n), nil
}

// trancoList is a configured Tranco list by id, cut to its top n by the server. Licence: that of the providers chosen for it.
func trancoList(stop context.Context, client *fetch.Client, id string, n int) ([]string, error) {
	csv, err := client.Text(stop, fmt.Sprintf("https://tranco-list.eu/download/%s/%d", url.PathEscape(id), min(n, 1_000_000)), fetch.Header("Accept", "text/csv"))
	if err != nil {
		return nil, err
	}
	return firstColumn(strings.Split(csv, "\n"), 1, n), nil
}

// firstColumn is column col of the first n CSV lines that have one.
func firstColumn(lines []string, col, n int) []string {
	var out []string
	for _, line := range lines {
		if len(out) >= n {
			break
		}
		cols := strings.Split(line, ",")
		if col < len(cols) {
			if v := strings.TrimSpace(cols[col]); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// firstZipEntry is the first file in a zip archive, unpacked.
func firstZipEntry(b []byte) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("zip: %w", err)
	}
	if len(z.File) == 0 {
		return nil, errors.New("zip: no files")
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, fmt.Errorf("zip: %w", err)
	}
	defer f.Close()
	return io.ReadAll(f)
}
