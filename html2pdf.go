// Package html2pdf converts HTML+CSS documents into PDF files. It is a pure-Go HTML-to-PDF rendering engine under development.
package html2pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/css"
	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/layout"
	"github.com/kujirahand/html2pdf-go/internal/raster"
	"github.com/kujirahand/html2pdf-go/internal/render"
	"github.com/kujirahand/html2pdf-go/internal/text"
	"github.com/kujirahand/html2pdf-go/internal/warn"
)

// FontUse describes a font face resolved during conversion.
type FontUse struct {
	// Family is the font-family name that matched, normalized for matching
	// (lower-cased), or "" for the default face used when no listed family
	// was found.
	Family string
	// Bold reports whether bold was requested. If there is no bold face,
	// Path is the regular file and Bold is still true.
	Bold bool
	// Italic reports whether italic or oblique was requested, including fallback.
	Italic bool
	// Path is the font file the face was loaded from.
	Path string
}

// Options configures a conversion.
type Options struct {
	// NoRepeatThead disables repeating thead on continuation pages; the zero value repeats it.
	NoRepeatThead bool
	// OnWarning receives aggregated warnings after conversion, including on errors.
	OnWarning func(Warning)
	// Title, Author and Subject override corresponding HTML metadata when nonempty.
	Title, Author, Subject string
	// NoBookmarks disables heading bookmarks.
	NoBookmarks bool
	// PageSize is a named page size such as "A4", "A5", "A3", "B5",
	// "Letter", "Legal", "Tabloid", or "Executive". Empty means
	// unspecified: an @page size is used when the document has one,
	// otherwise A4. A non-empty value overrides @page.
	PageSize string
	// PageWidth and PageHeight are in points; 0 means derive from PageSize.
	PageWidth  float64
	PageHeight float64
	// Landscape swaps the page width and height.
	Landscape bool
	// BaseDir is used to resolve relative paths such as images, and
	// confines the files a document can read to that directory's tree.
	// If it is empty, Convert lets documents read no local files at all;
	// ConvertFile and ConvertMarkdownFile default it to the converted
	// file's directory.
	BaseDir string
	// AllowExternalFiles permits documents to reference files outside
	// BaseDir, by absolute path or with "..". By default (false), images,
	// stylesheets and frame documents can only be read from inside BaseDir.
	// Only enable it for documents you trust.
	AllowExternalFiles bool
	// FontDirs lists the directories to search for fonts. Only these are
	// searched; if empty, the operating system's standard font directories
	// are used.
	FontDirs []string
	// OnFontUse, if non-nil, is called once for each distinct font face
	// that is resolved during conversion.
	OnFontUse func(FontUse)
	// FontFile is the path of a font file used as the regular face instead
	// of the automatically selected one. Convert fails if it cannot be read.
	FontFile string
	// FontFileBold is the path of the bold face. If FontFile is set without
	// FontFileBold, bold text uses the regular face.
	FontFileBold string
	// FontFileItalic and FontFileBoldItalic select italic faces. When omitted,
	// matching faces are auto-detected unless FontFile is specified; missing faces use upright fonts.
	FontFileItalic     string
	FontFileBoldItalic string
	// Scale shrinks (<1) or enlarges (>1) the content, like wkhtmltopdf's
	// zoom or Chrome's printToPDF scale. 0 or less means 1.0.
	Scale float64
	// Margin is the page margin in points on every side that has no
	// individual margin. 0 means unspecified: an @page margin is used
	// when the document sets one, otherwise there is no page margin.
	Margin float64
	// MarginTop, MarginRight, MarginBottom and MarginLeft override
	// Margin, and @page, on that side. 0 means unspecified.
	MarginTop, MarginRight, MarginBottom, MarginLeft float64
	// Header and Footer are single-line templates drawn in the page margins.
	Header, Footer string
	// FileName supplies the {file} placeholder for in-memory conversions.
	FileName string
	// MarkdownCSS is extra CSS appended after DefaultMarkdownCSS. It is used
	// only by ConvertMarkdown and ConvertMarkdownFile; Convert ignores it.
	MarkdownCSS string
}

// ptFromMM converts millimetres to points (1 mm = 72/25.4 pt), rounded
// to 0.01 pt so the named sizes stay stable.
func ptFromMM(mm float64) float64 {
	return math.Round(mm*72/25.4*100) / 100
}

// pageSizes maps upper-case names to (width, height) in points.
// A and B sizes are ISO A and JIS B. The inch sizes are exact.
var pageSizes = map[string][2]float64{
	"A3":        {ptFromMM(297), ptFromMM(420)},
	"A4":        {ptFromMM(210), ptFromMM(297)},
	"A5":        {ptFromMM(148), ptFromMM(210)},
	"A6":        {ptFromMM(105), ptFromMM(148)},
	"B4":        {ptFromMM(257), ptFromMM(364)},
	"B5":        {ptFromMM(182), ptFromMM(257)},
	"B6":        {ptFromMM(128), ptFromMM(182)},
	"LETTER":    {612, 792},
	"LEGAL":     {612, 1008},
	"TABLOID":   {792, 1224},
	"EXECUTIVE": {522, 756},
}

// explicitPageSizeError reports an unknown named size that was set
// directly. An empty PageSize is unspecified and is not an error.
func explicitPageSizeError(o *Options) error {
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

// pageSize resolves the page dimensions. Explicit width and height win,
// then an explicit PageSize, then pg, then A4. Landscape swaps the
// result once; an @page landscape keyword also swaps when PageSize is
// empty and Options.Landscape is false.
func (o *Options) pageSize(pg css.Page) (w, h float64, err error) {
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

// resolveMargins combines per-side margins, the common margin, and @page.
// A zero Options value is unspecified. @page distinguishes 0 from unset
// with MarginSet.
func resolveMargins(opts *Options, page css.Page) (m [4]float64) {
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

// preparedLayout builds the layout options for one conversion.
// The returned margins are the resolved page margins before a header
// or footer widens the top or bottom band.
func preparedLayout(opts *Options, page css.Page, wc *warn.Collector) (layout.Options, [4]float64, error) {
	pageW, pageH, err := opts.pageSize(page)
	if err != nil {
		return layout.Options{}, [4]float64{}, err
	}
	m := resolveMargins(opts, page)
	return layout.Options{
		Warn:       wc,
		PageWidth:  pageW,
		PageHeight: pageH,
		BaseDir:    opts.BaseDir,
		RootDir:    opts.BaseDir,
		Scale:      opts.Scale,

		AllowExternalFiles: opts.AllowExternalFiles,
		NoRepeatThead:      opts.NoRepeatThead,

		MarginTop:    bandMargin(m[css.Top], opts.Header),
		MarginRight:  m[css.Right],
		MarginBottom: bandMargin(m[css.Bottom], opts.Footer),
		MarginLeft:   m[css.Left],
	}, m, nil
}

// Convert renders the HTML document src as a PDF and writes it to w.
func Convert(src []byte, w io.Writer, opts *Options) error {
	if opts == nil {
		opts = &Options{}
	}
	wc, flushWarnings := warningCollector(opts)
	defer flushWarnings()
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return fmt.Errorf("html2pdf: invalid scale %v", opts.Scale)
	}
	if err := explicitPageSizeError(opts); err != nil {
		return err
	}
	fonts, err := text.LoadFontSet(opts.FontDirs, opts.FontFile, opts.FontFileBold, opts.FontFileItalic, opts.FontFileBoldItalic)
	if err != nil {
		return err
	}
	if opts.OnFontUse != nil {
		fonts.OnUse = func(family string, bold, italic bool, path string) {
			opts.OnFontUse(FontUse{Family: family, Bold: bold, Italic: italic, Path: path})
		}
	}
	doc, err := dom.Parse(bytes.NewReader(src))
	if err != nil {
		return err
	}
	css.WarnRemoteSheets(doc, wc)
	sheets, err := css.ResolveSheets(doc, opts.BaseDir, opts.BaseDir, opts.AllowExternalFiles)
	if err != nil {
		return err
	}
	styles := css.ComputeStylesW(doc, sheets, wc)
	lay, margins, err := preparedLayout(opts, styles.Page, wc)
	if err != nil {
		return err
	}
	pages, err := layout.Layout(doc, styles, fonts, lay)
	if err != nil {
		return err
	}
	layout.WarnMissingGlyphs(pages, fonts, wc)
	addPageBands(pages, fonts, bandOptions(opts, margins), doc.Title)
	return render.RenderDocument(pages, fonts, opts.BaseDir, opts.AllowExternalFiles, w, render.Options{Title: firstNonempty(opts.Title, doc.Title), Author: firstNonempty(opts.Author, doc.Author), Subject: firstNonempty(opts.Subject, doc.Subject), Keywords: doc.Keywords, NoBookmarks: opts.NoBookmarks})
}

// ConvertFile reads the HTML file at htmlPath and writes the PDF to pdfPath.
func ConvertFile(htmlPath, pdfPath string, opts *Options) error {
	src, err := os.ReadFile(htmlPath)
	if err != nil {
		return err
	}
	// Work on a copy so the caller's Options is never modified.
	var o Options
	if opts != nil {
		o = *opts
	}
	if o.BaseDir == "" {
		o.BaseDir = filepath.Dir(htmlPath)
	}
	if o.FileName == "" {
		o.FileName = filepath.Base(htmlPath)
	}
	// Render into memory first so a failed conversion leaves no partial file.
	var buf bytes.Buffer
	if err := Convert(src, &buf, &o); err != nil {
		return err
	}
	return os.WriteFile(pdfPath, buf.Bytes(), 0o644)
}

// ConvertPNG converts the HTML document src into one PNG image per page,
// each returned as PNG-encoded bytes. scale is the rasterization scale
// relative to 72-dpi points (2 = 144 dpi); a value <= 0 means 2. File
// access follows the same rules as Convert (see Options.BaseDir and
// Options.AllowExternalFiles).
func ConvertPNG(src []byte, opts *Options, scale float64) ([][]byte, error) {
	if opts == nil {
		opts = &Options{}
	}
	wc, flushWarnings := warningCollector(opts)
	defer flushWarnings()
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, fmt.Errorf("html2pdf: invalid scale %v", opts.Scale)
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("html2pdf: invalid PNG scale %v", scale)
	}
	if err := explicitPageSizeError(opts); err != nil {
		return nil, err
	}
	fonts, err := text.LoadFontSet(opts.FontDirs, opts.FontFile, opts.FontFileBold, opts.FontFileItalic, opts.FontFileBoldItalic)
	if err != nil {
		return nil, err
	}
	if opts.OnFontUse != nil {
		fonts.OnUse = func(family string, bold, italic bool, path string) {
			opts.OnFontUse(FontUse{Family: family, Bold: bold, Italic: italic, Path: path})
		}
	}
	doc, err := dom.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	css.WarnRemoteSheets(doc, wc)
	sheets, err := css.ResolveSheets(doc, opts.BaseDir, opts.BaseDir, opts.AllowExternalFiles)
	if err != nil {
		return nil, err
	}
	styles := css.ComputeStylesW(doc, sheets, wc)
	lay, margins, err := preparedLayout(opts, styles.Page, wc)
	if err != nil {
		return nil, err
	}
	pages, err := layout.Layout(doc, styles, fonts, lay)
	if err != nil {
		return nil, err
	}
	layout.WarnMissingGlyphs(pages, fonts, wc)
	addPageBands(pages, fonts, bandOptions(opts, margins), doc.Title)
	var out [][]byte
	err = raster.RenderEach(pages, fonts, opts.BaseDir, opts.AllowExternalFiles, scale, func(img *image.NRGBA) error {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		out = append(out, buf.Bytes())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// bandOptions copies opts with the resolved page margins filled in, so
// header and footer placement uses the same sides as the body.
func bandOptions(opts *Options, margins [4]float64) *Options {
	cp := *opts
	cp.Margin = 0
	cp.MarginTop = margins[css.Top]
	cp.MarginRight = margins[css.Right]
	cp.MarginBottom = margins[css.Bottom]
	cp.MarginLeft = margins[css.Left]
	return &cp
}

func firstNonempty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
