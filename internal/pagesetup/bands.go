package pagesetup

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Now returns the current time for the {date} placeholder. Tests replace it.
var Now = time.Now

// chosenMargin returns the per-side margin when it is set, otherwise
// the common margin. Zero means unspecified.
func chosenMargin(individual, common float64) float64 {
	if individual != 0 {
		return individual
	}
	return common
}

// BandMargin widens a margin to 24pt when a header or footer value is set.
func BandMargin(m float64, value string) float64 {
	if value != "" && m < 24 {
		return 24
	}
	return m
}

// AddBands draws the header and footer on every page and clips the body
// to the area between them. It does nothing when both are empty.
func AddBands(pages []*layout.Page, fonts *text.FontSet, opts *Spec, title string) {
	addBands(pages, fonts, opts, title, func(*layout.Page) *Spec { return opts })
}

func addBands(pages []*layout.Page, fonts *text.FontSet, opts *Spec, title string, pageSpec func(*layout.Page) *Spec) {
	if opts.Header == "" && opts.Footer == "" {
		return
	}
	date := Now().Local().Format("2006-01-02")
	face := fonts.FaceFor(nil, false, false)
	for i, page := range pages {
		opts := pageSpec(page)
		scale := page.Scale
		if scale <= 0 {
			scale = 1
		}
		// Clip body ink to the reserved bands, including glyphs that extend
		// beyond their line boxes and oversized content.
		topM := chosenMargin(opts.MarginTop, opts.Margin)
		rightM := chosenMargin(opts.MarginRight, opts.Margin)
		bottomM := chosenMargin(opts.MarginBottom, opts.Margin)
		leftM := chosenMargin(opts.MarginLeft, opts.Margin)
		top, bottom := 0.0, 0.0
		if opts.Header != "" {
			top = BandMargin(topM, opts.Header)
		}
		if opts.Footer != "" {
			bottom = BandMargin(bottomM, opts.Footer)
		}
		height := math.Max(0, page.Height-top-bottom)
		page.Items = append([]layout.Item{layout.ClipItem{X: 0, Y: top / scale, W: page.Width / scale, H: height / scale}}, page.Items...)
		page.Items = append(page.Items, layout.ClipItem{End: true})
		for _, b := range []struct {
			value string
			top   bool
		}{{opts.Header, true}, {opts.Footer, false}} {
			if b.value == "" {
				continue
			}
			value := strings.NewReplacer("{page}", fmt.Sprint(i+1), "{pages}", fmt.Sprint(len(pages)), "{title}", title, "{date}", date, "{file}", opts.FileName).Replace(b.value)
			value = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(value)
			width := page.Width - leftM - rightM
			if width < 0 {
				width = 0
			}
			if face.Measure(value, 9) > width {
				runes := []rune(value)
				if face.Measure("…", 9) > width {
					value = ""
				} else {
					remaining := width - face.Measure("…", 9)
					used, end := 0.0, 0
					for end < len(runes) {
						advance := face.Advance(runes[end], 9)
						if used+advance > remaining {
							break
						}
						used += advance
						end++
					}
					runes = runes[:end]
					value = string(runes) + "…"
				}
			}
			side := topM
			if !b.top {
				side = bottomM
			}
			band := BandMargin(side, b.value)
			center := band / 2
			if !b.top {
				center = page.Height - band/2
			}
			baseline := center + (face.Ascent(9)-face.Descent(9))/2
			x := leftM + (width-face.Measure(value, 9))/2
			page.Items = append(page.Items, layout.TextItem{Text: value, X: x / scale, Y: baseline / scale, Size: 9 / scale, Face: face, Color: css.Color{R: 0x44 / 255.0, G: 0x44 / 255.0, B: 0x44 / 255.0}})
		}
	}
}
