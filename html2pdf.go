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
	"runtime"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/pagesetup"
	"github.com/kujirahand/asagao-browser/internal/raster"
	"github.com/kujirahand/asagao-browser/internal/render"
	"github.com/kujirahand/asagao-browser/internal/svgout"
	"github.com/kujirahand/asagao-browser/internal/text"
	"github.com/kujirahand/asagao-browser/internal/warn"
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
	// stylesheets, frame documents and font sources can only be read from inside BaseDir.
	// Only enable it for documents you trust.
	AllowExternalFiles bool
	// FontDirs lists the directories to search for installed fonts. If empty,
	// the operating system's standard font directories are used. Document
	// @font-face sources are instead resolved against their stylesheet.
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

// pageSetup returns the page-related subset of o.
func (o *Options) pageSetup() *pagesetup.Spec {
	return &pagesetup.Spec{
		PageSize:     o.PageSize,
		PageWidth:    o.PageWidth,
		PageHeight:   o.PageHeight,
		Landscape:    o.Landscape,
		Margin:       o.Margin,
		MarginTop:    o.MarginTop,
		MarginRight:  o.MarginRight,
		MarginBottom: o.MarginBottom,
		MarginLeft:   o.MarginLeft,
		Header:       o.Header,
		Footer:       o.Footer,
		FileName:     o.FileName,
	}
}

// preparedLayout builds the layout options for one conversion.
// The returned margins are the resolved page margins before a header
// or footer widens the top or bottom band.
func preparedLayout(opts *Options, page css.Page, wc *warn.Collector) (layout.Options, [4]float64, error) {
	spec := opts.pageSetup()
	pageW, pageH, err := spec.Dimensions(page)
	if err != nil {
		return layout.Options{}, [4]float64{}, err
	}
	m := pagesetup.ResolveMargins(spec, page)
	return layout.Options{
		Warn:       wc,
		PageWidth:  pageW,
		PageHeight: pageH,
		BaseDir:    opts.BaseDir,
		RootDir:    opts.BaseDir,
		Scale:      opts.Scale,

		AllowExternalFiles: opts.AllowExternalFiles,
		NoRepeatThead:      opts.NoRepeatThead,

		MarginTop:    pagesetup.BandMargin(m[css.Top], opts.Header),
		MarginRight:  m[css.Right],
		MarginBottom: pagesetup.BandMargin(m[css.Bottom], opts.Footer),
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
	if err := pagesetup.ExplicitSizeError(opts.pageSetup()); err != nil {
		return err
	}
	fonts, err := loadFontSetCached(opts)
	if err != nil {
		return err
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
	styles, lay, margins, err := computePrintStyles(doc, sheets, opts, wc)
	if err != nil {
		return err
	}
	pages, err := layout.Layout(doc, styles, fonts, lay)
	if err != nil {
		return err
	}
	if err := pagesetup.AddPrintBands(pages, fonts, opts.pageSetup(), margins, styles, doc.Title); err != nil {
		return err
	}
	layout.WarnMissingGlyphs(pages, fonts, wc)
	return render.RenderDocument(pages, fonts, opts.BaseDir, opts.AllowExternalFiles, w, render.Options{Title: firstNonempty(opts.Title, doc.Title), Author: firstNonempty(opts.Author, doc.Author), Subject: firstNonempty(opts.Subject, doc.Subject), Keywords: doc.Keywords, NoBookmarks: opts.NoBookmarks})
}

// computePrintStyles resolves the page setup first (from the top-level
// @page rules) so the media environment used for @media blocks and media
// attributes can be the page's content-box size in CSS pixels, and then
// computes the document styles against that environment.
func computePrintStyles(doc *dom.Document, sheets []css.Sheet, opts *Options, wc *warn.Collector) (*css.Computed, layout.Options, [4]float64, error) {
	scale := opts.Scale
	if scale <= 0 {
		scale = 1
	}
	// The @page rules come only from sheets whose media attribute
	// matches print; a screen-only sheet must not change the printed
	// page size or margins. The attribute is tested against a
	// provisional print environment (the default page setup), since
	// the real one depends on the @page rules themselves.
	provLay, provMargins, err := preparedLayout(opts, css.Page{}, wc)
	if err != nil {
		return nil, layout.Options{}, provMargins, err
	}
	prov := css.Media{
		Type:   "print",
		Width:  (provLay.PageWidth - provMargins[css.Left] - provMargins[css.Right]) / 0.75 / scale,
		Height: (provLay.PageHeight - provMargins[css.Top] - provMargins[css.Bottom]) / 0.75 / scale,
	}
	var texts []string
	for _, sh := range sheets {
		if sh.MatchesMedia(prov) {
			texts = append(texts, sh.Text)
		}
	}
	page, namedPages := css.ParsePages(texts)
	lay, margins, err := preparedLayout(opts, page, wc)
	if err != nil {
		return nil, layout.Options{}, margins, err
	}
	media := css.Media{
		Type:   "print",
		Width:  (lay.PageWidth - margins[css.Left] - margins[css.Right]) / 0.75 / scale,
		Height: (lay.PageHeight - margins[css.Top] - margins[css.Bottom]) / 0.75 / scale,
	}
	styles := css.ComputeStylesOpts(doc, sheets, wc, css.ComputeOptions{Media: media})
	// Page rule sheet media tests use the provisional print viewport,
	// even though normal stylesheet rules use the resolved unnamed page.
	styles.Page, styles.NamedPages = page, namedPages
	lay.NamedPage = func(name string) (layout.PageGeometry, error) {
		resolved := lay
		if _, ok := namedPages[name]; ok {
			var err error
			resolved, _, err = preparedLayout(opts, styles.PageRule(name), wc)
			if err != nil {
				return layout.PageGeometry{}, err
			}
		}
		return layout.PageGeometry{
			Width: resolved.PageWidth, Height: resolved.PageHeight,
			Margins: [4]float64{resolved.MarginTop, resolved.MarginRight, resolved.MarginBottom, resolved.MarginLeft},
		}, nil
	}

	return styles, lay, margins, nil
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
	pages, fonts, err := layoutPages(src, opts, wc)
	if err != nil {
		return nil, err
	}
	// Pages arrive in order but are encoded concurrently; the encoded
	// bytes are stored by page index and the first encode error in page
	// order is returned. Encoding settings are unchanged (png.Encode).
	out := make([][]byte, len(pages))
	encErrs := make([]error, len(pages))
	sem := make(chan struct{}, max(1, runtime.GOMAXPROCS(0)))
	var wg sync.WaitGroup
	next := 0
	err = raster.RenderEach(pages, fonts, opts.BaseDir, opts.AllowExternalFiles, scale, func(img *image.NRGBA) error {
		i := next
		next++
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				encErrs[i] = err
				return
			}
			out[i] = buf.Bytes()
		}()
		return nil
	})
	wg.Wait()
	// A render error concerns the first page that was not delivered
	// (index next); an encode error on any delivered page precedes it
	// in page order and wins, matching the sequential version.
	for i := 0; i < next && i < len(encErrs); i++ {
		if encErrs[i] != nil {
			return nil, encErrs[i]
		}
	}
	if err != nil {
		return nil, err
	}
	for _, e := range encErrs {
		if e != nil {
			return nil, e
		}
	}
	return out, nil
}

// ConvertSVG converts the HTML document src into one SVG document per page,
// each returned as UTF-8 bytes. Pages are laid out like ConvertPNG's, and
// text is written as <text> elements. File access follows the same rules as
// Convert (see Options.BaseDir and Options.AllowExternalFiles).
func ConvertSVG(src []byte, opts *Options) ([][]byte, error) {
	if opts == nil {
		opts = &Options{}
	}
	wc, flushWarnings := warningCollector(opts)
	defer flushWarnings()
	pages, fonts, err := layoutPages(src, opts, wc)
	if err != nil {
		return nil, err
	}
	return svgout.Render(pages, fonts, opts.BaseDir, opts.AllowExternalFiles, svgout.Options{})
}

// layoutPages is the preparation shared by the bitmap-like outputs (PNG, SVG):
// it validates opts, loads fonts, parses src and lays it out into pages with
// the page bands added.
func layoutPages(src []byte, opts *Options, wc *warn.Collector) ([]*layout.Page, *text.FontSet, error) {
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, nil, fmt.Errorf("html2pdf: invalid scale %v", opts.Scale)
	}
	if err := pagesetup.ExplicitSizeError(opts.pageSetup()); err != nil {
		return nil, nil, err
	}
	fonts, err := loadFontSetCached(opts)
	if err != nil {
		return nil, nil, err
	}
	doc, err := dom.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, nil, err
	}
	css.WarnRemoteSheets(doc, wc)
	sheets, err := css.ResolveSheets(doc, opts.BaseDir, opts.BaseDir, opts.AllowExternalFiles)
	if err != nil {
		return nil, nil, err
	}
	styles, lay, margins, err := computePrintStyles(doc, sheets, opts, wc)
	if err != nil {
		return nil, nil, err
	}
	pages, err := layout.Layout(doc, styles, fonts, lay)
	if err != nil {
		return nil, nil, err
	}
	if err := pagesetup.AddPrintBands(pages, fonts, opts.pageSetup(), margins, styles, doc.Title); err != nil {
		return nil, nil, err
	}
	layout.WarnMissingGlyphs(pages, fonts, wc)
	return pages, fonts, nil
}

func firstNonempty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
