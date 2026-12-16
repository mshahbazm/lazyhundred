package enrich

// The site's icon as a logo of last resort (logo_source 'favicon'), for a
// company whose ATS and homepage gave none. The homepage lists its icons
// (HomepageFacts.Icons, best first, /favicon.ico last); one is fetched,
// through the enricher's client (paced per host) and only where robots.txt
// allows, to make sure it is a real image worth showing: it answers 2xx and
// its bytes are a PNG, ICO, GIF, JPEG, WebP or SVG, and an icon whose size
// can be read cheaply (PNG, GIF, ICO headers) is at least minIconPx wide.
// Its URL is stored, like every logo; no copy is kept.

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/url"
	"regexp"

	"app/crawl/careers"
	"app/crawl/fetch"
)

const (
	// minIconPx: narrower is a 16×16 tab icon, blurry at the size we show logos.
	minIconPx = 32
	// maxIconTries: the best icon listed, then the next (usually /favicon.ico).
	maxIconTries = 2
)

// confirmIcon is the first of icons that is a real image worth showing, or
// "". homeOrigin's robots.txt is homeRobots; an icon on another host has its
// own read first.
func confirmIcon(ctx context.Context, http *fetch.Client, icons []string, homeOrigin string, homeRobots fetch.Robots) string {
	for _, raw := range icons[:min(len(icons), maxIconTries)] {
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		robots := homeRobots
		if origin := u.Scheme + "://" + u.Host; origin != homeOrigin {
			if robots, err = http.FetchRobots(ctx, origin); err != nil {
				continue // unreadable: try the next
			}
		}
		if !robots(careers.PathAndQuery(u)) {
			continue
		}
		b, err := http.Bytes(ctx, raw, fetch.Header("Accept", "image/*"), fetch.Retries(0))
		if err != nil {
			continue // gone, refused or unreachable: try the next
		}
		if worthShowing(b) {
			return raw
		}
	}
	return ""
}

// worthShowing says whether the bytes are an image we can show, and not a
// tiny one when its size is in the header.
func worthShowing(b []byte) bool {
	width, image := imageWidth(b)
	return image && (width < 0 || width >= minIconPx)
}

var svgStart = regexp.MustCompile(`(?i)^\s*(<\?xml[^>]*>\s*)?(<!--[\s\S]*?-->\s*|<!DOCTYPE[^>]*>\s*)*<svg[\s>]`)

// imageWidth is the image's width in pixels (an ICO: its largest), -1 for an
// image whose size we don't read (JPEG, WebP, SVG); image is false when the
// bytes aren't an image.
func imageWidth(b []byte) (width int, image bool) {
	at := func(i int, sig ...byte) bool { return len(b) >= i+len(sig) && bytes.Equal(b[i:i+len(sig)], sig) }
	switch {
	case at(0, 0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a):
		if len(b) < 24 {
			return 0, false
		}
		return int(binary.BigEndian.Uint32(b[16:20])), true
	case at(0, 0x47, 0x49, 0x46, 0x38):
		if len(b) < 10 {
			return 0, false
		}
		return int(binary.LittleEndian.Uint16(b[6:8])), true
	case at(0, 0x00, 0x00, 0x01, 0x00):
		// ICONDIR: a count, then 16-byte entries whose first byte is the width (0 = 256).
		count := 0
		if len(b) >= 6 {
			count = int(binary.LittleEndian.Uint16(b[4:6]))
		}
		if count == 0 || len(b) < 6+16*count {
			return 0, false
		}
		widest := 0
		for i := range count {
			w := int(b[6+16*i])
			if w == 0 {
				w = 256
			}
			widest = max(widest, w)
		}
		return widest, true
	case at(0, 0xff, 0xd8, 0xff), at(0, 0x52, 0x49, 0x46, 0x46) && at(8, 0x57, 0x45, 0x42, 0x50):
		return -1, true
	}
	// SVG: text whose first element (after an XML declaration, comments, a doctype) is <svg.
	head := bytes.TrimPrefix(b[:min(len(b), 2048)], []byte{0xEF, 0xBB, 0xBF})
	if svgStart.Match(head) {
		return -1, true
	}
	return 0, false
}
