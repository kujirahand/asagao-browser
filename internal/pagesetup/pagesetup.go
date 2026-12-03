// Package pagesetup resolves the page geometry of a conversion: the page
// size, the margins and the header/footer bands. It holds the pure logic
// behind the matching fields of html2pdf.Options so that it can be tested
// without going through a full conversion.
package pagesetup

import (
	"fmt"
	"math"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// Spec is the page-related subset of html2pdf.Options. The fields have the
// same names and meanings as there; zero values are unspecified.
type Spec struct {
	PageSize              string
	PageWidth, PageHeight float64
	Landscape             bool

	Margin                                           float64
	MarginTop, MarginRight, MarginBottom, MarginLeft float64

	Header, Footer string
	FileName       string
}

// PtFromMM converts millimetres to points (1 mm = 72/25.4 pt), rounded
// to 0.01 pt so the named sizes stay stable.
func PtFromMM(mm float64) float64 {
	return math.Round(mm*72/25.4*100) / 100
}

// pageSizes maps upper-case names to (width, height) in points.
// A and B sizes are ISO A and JIS B. The inch sizes are exact.
var pageSizes = map[string][2]float64{
	"A3":        {PtFromMM(297), PtFromMM(420)},
	"A4":        {PtFromMM(210), PtFromMM(297)},
	"A5":        {PtFromMM(148), PtFromMM(210)},
	"A6":        {PtFromMM(105), PtFromMM(148)},
	"B4":        {PtFromMM(257), PtFromMM(364)},
	"B5":        {PtFromMM(182), PtFromMM(257)},
	"B6":        {PtFromMM(128), PtFromMM(182)},
	"LETTER":    {612, 792},
	"LEGAL":     {612, 1008},
	"TABLOID":   {792, 1224},
	"EXECUTIVE": {522, 756},
}

// ExplicitSizeError reports an unknown named size that was set
// directly. An empty PageSize is unspecified and is not an error.
func ExplicitSizeError(o *Spec) error {
	if o.PageWidth > 0 && o.PageHeight > 0 {
		return nil
	}
	name := strings.TrimSpace(o.PageSize)
	if name == "" {
		return nil
	}
	if _, ok := pageSizes[strings.ToUpper(name)]; !ok {
		return fmt.Errorf("html2pdf: unknown page size %q", o.PageSize)
	}
	return nil
}

// Dimensions resolves the page dimensions. Explicit width and height win,
// then an explicit PageSize, then pg, then A4. Landscape swaps the
// result once; an @page landscape keyword also swaps when PageSize is
// empty and Landscape is false.
func (o *Spec) Dimensions(pg css.Page) (w, h float64, err error) {
	if o.PageWidth > 0 && o.PageHeight > 0 {
		return o.PageWidth, o.PageHeight, nil
	}
	explicitName := strings.TrimSpace(o.PageSize) != ""
	name := strings.ToUpper(strings.TrimSpace(o.PageSize))
	orient := ""
	usePage := false
	if !explicitName && pg.HasSize && pg.SizeW > 0 && pg.SizeH > 0 {
		w, h = pg.SizeW, pg.SizeH
		orient = pg.Orientation
		usePage = true
	} else {
		if !explicitName && pg.HasSize {
			usePage = true
			orient = pg.Orientation
			if pg.Name != "" {
				name = strings.ToUpper(pg.Name)
			}
		}
		if name == "" {
			name = "A4"
		}
		size, ok := pageSizes[name]
		if !ok {
			label := o.PageSize
			if !explicitName {
				label = name
			}
			return 0, 0, fmt.Errorf("html2pdf: unknown page size %q", label)
		}
		w, h = size[0], size[1]
	}
	if o.PageWidth > 0 {
		w = o.PageWidth
	}
	if o.PageHeight > 0 {
		h = o.PageHeight
	}
	if o.Landscape || (usePage && orient == "landscape" && !o.Landscape) {
		w, h = h, w
	}
	return w, h, nil
}

// ResolveMargins combines per-side margins, the common margin, and @page.
// A zero Spec value is unspecified. @page distinguishes 0 from unset
// with MarginSet.
func ResolveMargins(opts *Spec, page css.Page) (m [4]float64) {
	ind := [4]float64{opts.MarginTop, opts.MarginRight, opts.MarginBottom, opts.MarginLeft}
	for i := 0; i < 4; i++ {
		switch {
		case ind[i] != 0:
			m[i] = ind[i]
		case opts.Margin != 0:
			m[i] = opts.Margin
		case page.MarginSet[i]:
			m[i] = page.Margin[i]
		}
	}
	return m
}

// WithMargins copies o with the resolved page margins filled in, so
// header and footer placement uses the same sides as the body.
func (o *Spec) WithMargins(margins [4]float64) *Spec {
	cp := *o
	cp.Margin = 0
	cp.MarginTop = margins[css.Top]
	cp.MarginRight = margins[css.Right]
	cp.MarginBottom = margins[css.Bottom]
	cp.MarginLeft = margins[css.Left]
	return &cp
}
