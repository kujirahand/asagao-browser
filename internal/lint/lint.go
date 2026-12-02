// Package lint checks whether a page, stylesheet or SVG image can be shown
// correctly by this engine. It reuses the engine's own warning collection:
// every warning the CSS cascade and the layout raise becomes a Finding. The
// checks are static (no JavaScript runs) and carry no source positions yet.
package lint

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/html2pdf-go/internal/css"
	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/fontcfg"
	"github.com/kujirahand/html2pdf-go/internal/layout"
	"github.com/kujirahand/html2pdf-go/internal/svgimg"
	"github.com/kujirahand/html2pdf-go/internal/text"
	"github.com/kujirahand/html2pdf-go/internal/warn"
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

// Finding is one problem found in an input. Line and Col are 0 (unknown) in
// the MVP. Count is how many times the problem occurred.
type Finding struct {
	File     string `json:"file"`
	Line     int    `json:"line"` // 0 = unknown in the MVP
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
func fromWarnings(file string, wc *warn.Collector) []Finding {
	var out []Finding
	for _, w := range wc.Sorted() {
		out = append(out, Finding{
			File: file, Severity: SeverityWarning,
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
	out := fromWarnings(name, wc)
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
	return fromWarnings(name, wc)
}

// CheckSVG checks that data is a well-formed SVG the engine can size and
// rasterize, and notes features its rasterizer does not draw.
func CheckSVG(name string, data []byte) []Finding {
	if !svgimg.IsSVG(data) {
		return []Finding{newFinding(name, SeverityError, "svg-parse", "not an SVG document (no <svg> root element)")}
	}
	var out []Finding
	add := func(sev, code, msg string) { out = append(out, newFinding(name, sev, code, msg)) }

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var hasScript, hasText, seenRoot bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return append(out, newFinding(name, SeverityError, "svg-parse", "malformed XML: "+err.Error()))
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "script":
			hasScript = true
		case "text":
			hasText = true
		}
		if seenRoot {
			continue
		}
		seenRoot = true
		for _, a := range se.Attr {
			if a.Name.Local == "viewBox" {
				if _, _, ok := svgimg.ParseViewBox(a.Value); !ok {
					add(SeverityWarning, "svg-viewbox", "the viewBox "+strconv.Quote(a.Value)+" is not four numbers with a positive width and height; it is ignored")
				}
			}
		}
	}
	if hasScript {
		add(SeverityWarning, "svg-script", "<script> elements are not executed")
	}
	if hasText {
		add(SeverityWarning, "svg-text", "<text> is not drawn: this engine's SVG rasterizer does not render text")
	}
	if !svgimg.HasExplicitSize(data) {
		add(SeverityWarning, "svg-size", "the SVG has no width, height or valid viewBox, so its size is not determined (the default 300x150 is used)")
	}
	if _, err := svgimg.Decode(data); err != nil {
		add(SeverityError, "svg-render", err.Error())
	}
	return out
}
