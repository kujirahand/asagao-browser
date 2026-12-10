//go:build browser

package viewer

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kujirahand/asagao-browser/internal/lint"
)

// formatFinding renders one finding like `asagao lint` does:
// "file[:line]: severity code message", plus " (xN)" for repeats.
func formatFinding(f lint.Finding) string {
	loc := f.File
	if f.Line > 0 {
		loc = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	s := fmt.Sprintf("%s: %s %s %s", loc, f.Severity, f.Code, f.Message)
	if f.Count >= 2 {
		s += fmt.Sprintf(" (x%d)", f.Count)
	}
	return s
}

// lintReport builds the console lines for one lint run: a header, one line
// per finding, and a summary.
func lintReport(kind, loc string, findings []lint.Finding) []string {
	lines := []string{fmt.Sprintf("%s lint — %s", kind, loc)}
	errs, warns := 0, 0
	for _, f := range findings {
		lines = append(lines, formatFinding(f))
		if f.Severity == lint.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	if len(findings) == 0 {
		return append(lines, kind+" lint: no problems found")
	}
	return append(lines, fmt.Sprintf("%s lint: %d errors, %d warnings", kind, errs, warns))
}

// lintHTMLLines lints the file the engine parsed for page: for a web page
// that is netload's localized copy (the same file `asagao lint <URL>`
// checks), so line numbers refer to that copy, not the remote original.
// The base directory is the one the viewer itself resolved subresources
// against (parsed.BaseDir, which honors <base href>).
func lintHTMLLines(page loadedPage) []string {
	if page.localPath == "" || (page.base == nil && page.fileDir == "") {
		return []string{"HTML lint: this page cannot be linted (not a web or local page)"}
	}
	data, err := os.ReadFile(page.localPath)
	if err != nil {
		return []string{"HTML lint: " + err.Error()}
	}
	baseDir := filepath.Dir(page.localPath)
	if page.parsed != nil {
		baseDir = page.parsed.BaseDir
	}
	return lintReport("HTML", page.loc, lint.CheckHTML(page.loc, data, baseDir))
}

// lintCSSLines lints the page's <style> elements.
func lintCSSLines(page loadedPage) []string {
	if page.parsed == nil || page.parsed.Doc == nil || len(page.parsed.Doc.StylesheetText) == 0 {
		return []string{"CSS lint: no <style> elements on this page (linked stylesheets are covered by HTML lint)"}
	}
	var findings []lint.Finding
	for i, text := range page.parsed.Doc.StylesheetText {
		findings = append(findings, lint.CheckCSS(fmt.Sprintf("%s <style %d>", page.loc, i+1), text)...)
	}
	return lintReport("CSS", page.loc, findings)
}

func pageInfoLines(page loadedPage) []string {
	pages := 0
	if page.doc != nil {
		pages = len(page.doc.Pages)
	}
	source, js := "unavailable", "disabled"
	if page.hasSource {
		source = "available"
	}
	if page.jsEnabled {
		js = "enabled"
	}
	return []string{
		"URL: " + page.loc,
		"Title: " + pageTitle(page),
		fmt.Sprintf("Pages: %d", pages),
		"Source: " + source,
		"JavaScript: " + js,
	}
}
