// Package previews renders social cards from the same public data as the page.
// Artwork and the Latin and Latin Extended cuts of Schibsted Grotesk (OFL)
// are embedded so the server never needs a browser, system fonts or a logo fetch.
package previews

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font/sfnt"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"app/resources"
)

const (
	width     = 1200
	height    = 630
	textWidth = 675
)

//go:embed art/*.png art/Schibsted.ttf
var art embed.FS

var typeface = sync.OnceValues(func() (*opentype.Font, error) {
	data, err := art.ReadFile("art/Schibsted.ttf")
	if err != nil {
		return nil, err
	}
	return opentype.Parse(data)
})

var (
	navy  = image.NewUniform(color.RGBA{10, 24, 56, 255})
	blue  = image.NewUniform(color.RGBA{10, 96, 230, 255})
	slate = image.NewUniform(color.RGBA{69, 91, 129, 255})
)

// Leave the full title in the HTML and image alt text for scripts the
// embedded font cannot draw. Never show a row of missing-glyph boxes.
func supported(f *opentype.Font, s, fallback string) string {
	var b sfnt.Buffer
	var out strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			out.WriteByte(' ')
		} else if id, err := f.GlyphIndex(&b, r); err == nil && id != 0 {
			out.WriteRune(r)
		} else if unicode.IsLetter(r) {
			return fallback
		}
	}
	if strings.TrimSpace(out.String()) == "" {
		return fallback
	}
	return out.String()
}

func render(card resources.Preview, job bool, detail string) ([]byte, error) {
	f, err := typeface()
	if err != nil {
		return nil, err
	}
	data, err := art.ReadFile("art/" + card.Art + ".png")
	if err != nil {
		return nil, err
	}
	background, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), background, image.Point{}, draw.Src)
	// Center short headlines. A long job title has three lines, plus
	// a separate line each for the employer and the workplace.
	accentSize := 83
	if job {
		accentSize = 52
		card.Heading = supported(f, card.Heading, resources.Previews["job"].Heading)
		card.Accent = supported(f, card.Accent, "")
		detail = supported(f, detail, "")
	}
	title := fit(f, card.Heading, 83, 3)
	accent := fit(f, card.Accent, accentSize, 1)
	info := fit(f, detail, 32, 1)
	y := 362 - (title.height()+accent.height()+info.height())/2
	y = title.paint(dst, navy, y)
	y = accent.paint(dst, blue, y+9)
	info.paint(dst, slate, y+19)

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type block struct {
	face  font.Face
	size  int
	lines []string
}

func (b block) height() int { return len(b.lines) * b.size * 11 / 10 }

func (b block) paint(dst draw.Image, ink image.Image, top int) int {
	if b.face == nil {
		return top
	}
	defer b.face.Close()
	d := font.Drawer{Dst: dst, Src: ink, Face: b.face}
	for i, line := range b.lines {
		d.Dot = fixed.P(68, top+b.size*85/100+i*b.size*11/10)
		d.DrawString(line)
	}
	return top + b.height()
}

// Shrink to fit before truncating. Also bound the work on a long,
// unbroken title from a job feed.
func fit(f *opentype.Font, text string, size, limit int) block {
	runes := []rune(text)
	if len(runes) > 200 {
		text = string(runes[:200]) + "…"
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return block{}
	}
	minSize := min(42, size)
	for ; ; size = max(minSize, size-4) {
		// Prefer a slightly smaller headline over an orphan on a new line.
		linesAllowed := limit
		if limit > 1 && size > 71 {
			linesAllowed = 1
		} else if limit > 2 && size > 63 {
			linesAllowed = 2
		}
		face, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72})
		fits := func(s string) bool { return font.MeasureString(face, s) <= fixed.I(textWidth) }
		lines := []string{""}
		complete := true
		for _, word := range words {
			i := len(lines) - 1
			line := strings.TrimSpace(lines[i] + " " + word)
			if fits(line) {
				lines[i] = line
			} else if i+1 < linesAllowed && fits(word) {
				lines = append(lines, word)
			} else {
				complete = false
				if size == minSize {
					runes := []rune(line)
					runes = runes[:min(len(runes), 100)]
					for !fits(string(runes) + "…") {
						runes = runes[:len(runes)-1]
					}
					lines[i] = strings.TrimSpace(string(runes)) + "…"
				}
				break
			}
		}
		if complete || size == minSize {
			return block{face: face, size: size, lines: lines}
		}
		face.Close()
	}
}
