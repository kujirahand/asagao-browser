// Package lint checks whether a page, stylesheet or SVG image can be shown
// correctly by this engine. It reuses the engine's own warning collection:
// every warning the CSS cascade and the layout raise becomes a Finding. The
// checks are static (no JavaScript runs). Findings carry the source line
// of the first occurrence when it can be recovered (see resolver); the
// column is not available.
package lint

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// Severities of a Finding.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// A4 in points, the page size the viewer lays out with.
const (
	a4Width  = 595.28
	a4Height = 841.89
)

// Finding is one problem found in an input. Line is the source line of
// the first occurrence, or 0 when it cannot be determined; Col is always
// 0 (unknown). Count is how many times the problem occurred.
type Finding struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Severity string `json:"severity"` // "error" or "warning"
	Code     string `json:"code"`
	Message  string `json:"message"`
	Count    int    `json:"count"`
}

var (
	fontsOnce sync.Once
	fontSet   *text.FontSet
	fontsErr  error
)

// loadFonts loads the font set once, the way the viewer does.
func loadFonts() (*text.FontSet, error) {
	fontsOnce.Do(func() {
		dirs := fontcfg.Gather("")
		fontSet, fontsErr = text.LoadFontSet(fontcfg.Paths(dirs), "", "", "", "")
	})
	return fontSet, fontsErr
}

func newFinding(file, severity, code, message string) Finding {
	return Finding{File: file, Severity: severity, Code: code, Message: message, Count: 1}
}

// fromWarnings converts the collector's warnings, keeping their order.
// The resolver supplies the source line of each warning's first
// occurrence where it can.
func fromWarnings(file string, wc *warn.Collector, r *resolver) []Finding {
	var out []Finding
	for _, w := range wc.Sorted() {
		out = append(out, Finding{
			File: file, Line: r.lineFor(w), Severity: SeverityWarning,
			Code: w.Kind, Message: w.Message, Count: w.Count,
		})
	}
	return out
}

func screenOptions() css.ComputeOptions {
	return css.ComputeOptions{Media: css.Media{
		Type: "screen", Width: a4Width / 0.75, Height: a4Height / 0.75,
	}}
}

// CheckHTML lays out an HTML document the way the viewer does and reports
// every warning. baseDir resolves relative stylesheets and images.
func CheckHTML(name string, data []byte, baseDir string) []Finding {
	doc, err := dom.Parse(bytes.NewReader(data))
	if err != nil {
		return []Finding{newFinding(name, SeverityError, "html-parse", err.Error())}
	}
	wc := &warn.Collector{}
	sheets, err := css.ResolveSheets(doc, baseDir, baseDir, false)
	if err == nil {
		styles := css.ComputeStylesOpts(doc, sheets, wc, screenOptions())
		var fonts *text.FontSet
		if fonts, err = loadFonts(); err == nil {
			_, err = layout.Layout(doc, styles, fonts, layout.Options{
				Warn:       wc,
				PageWidth:  a4Width,
				PageHeight: a4Height,
				Continuous: true,
				ColorEmoji: true,
				BaseDir:    baseDir,
				RootDir:    baseDir,
			})
		}
	}
	out := fromWarnings(name, wc, docResolver(doc, data))
	out = append(out, checkStructure(name, data)...)
	if err != nil {
		out = append(out, newFinding(name, SeverityError, "layout", err.Error()))
	}
	return out
}

// CheckCSS reports the unsupported properties, values and at-rules of a
// stylesheet by computing it against a minimal document.
func CheckCSS(name, text string) []Finding {
	doc, err := dom.Parse(strings.NewReader("<p>x</p>"))
	if err != nil {
		return []Finding{newFinding(name, SeverityError, "html-parse", err.Error())}
	}
	wc := &warn.Collector{}
	css.ComputeStylesOpts(doc, css.SheetsOf([]string{text}), wc, screenOptions())
	return fromWarnings(name, wc, &resolver{sheet: blankCSS(text)})
}

// CheckSVG checks that data is a well-formed SVG the engine can size and
// rasterize, and notes features its rasterizer does not draw.
func CheckSVG(name string, data []byte) []Finding {
	if !svgimg.IsSVG(data) {
		return []Finding{newFinding(name, SeverityError, "svg-parse", "not an SVG document (no <svg> root element)")}
	}
	var out []Finding

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var rootLine, scriptLine, textLine int
	for {
		off := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			f := newFinding(name, SeverityError, "svg-parse", "malformed XML: "+err.Error())
			f.Line = lineAt(data, off)
			return append(out, f)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		line := lineAt(data, off)
		switch se.Name.Local {
		case "script":
			if scriptLine == 0 {
				scriptLine = line
			}
		case "text":
			if textLine == 0 {
				textLine = line
			}
		}
		if rootLine != 0 {
			continue
		}
		rootLine = line
		for _, a := range se.Attr {
			if a.Name.Local == "viewBox" {
				if _, _, ok := svgimg.ParseViewBox(a.Value); !ok {
					f := newFinding(name, SeverityWarning, "svg-viewbox", "the viewBox "+strconv.Quote(a.Value)+" is not four numbers with a positive width and height; it is ignored")
					f.Line = rootLine
					out = append(out, f)
				}
			}
		}
	}
	addAt := func(line int, sev, code, msg string) {
		f := newFinding(name, sev, code, msg)
		f.Line = line
		out = append(out, f)
	}
	if scriptLine != 0 {
		addAt(scriptLine, SeverityWarning, "svg-script", "<script> elements are not executed")
	}
	if textLine != 0 {
		addAt(textLine, SeverityWarning, "svg-text", "<text> is not drawn: this engine's SVG rasterizer does not render text")
	}
	if !svgimg.HasExplicitSize(data) {
		addAt(rootLine, SeverityWarning, "svg-size", "the SVG has no width, height or valid viewBox, so its size is not determined (the default 300x150 is used)")
	}
	if _, err := svgimg.Decode(data); err != nil {
		addAt(rootLine, SeverityError, "svg-render", err.Error())
	}
	return out
}

// lineAt returns the 1-based line of byte offset off in data.
func lineAt(data []byte, off int64) int {
	if off < 0 {
		off = 0
	}
	if off > int64(len(data)) {
		off = int64(len(data))
	}
	return 1 + bytes.Count(data[:off], []byte("\n"))
}
