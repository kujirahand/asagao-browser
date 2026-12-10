//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/lint"
)

func TestFormatFinding(t *testing.T) {
	tests := []struct {
		f    lint.Finding
		want string
	}{
		{lint.Finding{File: "a.html", Severity: "warning", Code: "css-property", Message: "x", Count: 1}, "a.html: warning css-property x"},
		{lint.Finding{File: "a.html", Line: 7, Severity: "error", Code: "layout", Message: "bad"}, "a.html:7: error layout bad"},
		{lint.Finding{File: "a.css", Line: 2, Severity: "warning", Code: "c", Message: "m", Count: 3}, "a.css:2: warning c m (x3)"},
	}
	for _, tt := range tests {
		if got := formatFinding(tt.f); got != tt.want {
			t.Errorf("formatFinding = %q, want %q", got, tt.want)
		}
	}
}

func writeLintPage(t *testing.T, body string) loadedPage {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadedPage{loc: path, localPath: path, fileDir: dir}
}

func TestLintHTMLLines(t *testing.T) {
	page := writeLintPage(t, `<!doctype html><title>t</title><style>p { asagao-no-such-prop: 1; }</style><p>hi</p>`)
	got := strings.Join(lintHTMLLines(page), "\n")
	if !strings.Contains(got, "asagao-no-such-prop") {
		t.Errorf("no finding for the unsupported property:\n%s", got)
	}
	if !strings.Contains(got, "HTML lint — "+page.loc) || !strings.Contains(got, "HTML lint: 0 errors, 1 warnings") || strings.Contains(got, "no problems found") {
		t.Errorf("unexpected report:\n%s", got)
	}

	clean := writeLintPage(t, `<!doctype html><title>t</title><p>hi</p>`)
	got = strings.Join(lintHTMLLines(clean), "\n")
	if !strings.Contains(got, "HTML lint: no problems found") {
		t.Errorf("clean page not reported clean:\n%s", got)
	}
}

func TestLintHTMLLinesUnlintable(t *testing.T) {
	for _, page := range []loadedPage{{loc: "asagao:start"}, {loc: "x", localPath: "/x"}} {
		lines := lintHTMLLines(page)
		if len(lines) != 1 || !strings.Contains(lines[0], "cannot be linted") {
			t.Errorf("lines = %q", lines)
		}
	}
	lines := lintHTMLLines(loadedPage{loc: "x", localPath: filepath.Join(t.TempDir(), "missing.html"), fileDir: "."})
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "HTML lint: ") {
		t.Errorf("lines = %q", lines)
	}
}

func TestLintCSSLines(t *testing.T) {
	page := loadedPage{loc: "page", parsed: &giobackend.Parsed{Doc: &dom.Document{
		StylesheetText: []string{"p { color: red; }", "p { asagao-no-such-prop: 1; }"},
	}}}
	got := strings.Join(lintCSSLines(page), "\n")
	if !strings.Contains(got, "asagao-no-such-prop") || !strings.Contains(got, "page <style 2>") {
		t.Errorf("missing finding:\n%s", got)
	}
	if !strings.Contains(got, "CSS lint: 0 errors, 1 warnings") {
		t.Errorf("missing summary:\n%s", got)
	}

	none := lintCSSLines(loadedPage{loc: "page"})
	if len(none) != 1 || !strings.Contains(none[0], "no <style> elements") {
		t.Errorf("lines = %q", none)
	}
}

func TestPageInfoLines(t *testing.T) {
	got := strings.Join(pageInfoLines(loadedPage{loc: "file:///a", hasSource: true, jsEnabled: true}), "\n")
	for _, want := range []string{"URL: file:///a", "Title: file:///a", "Pages: 0", "Source: available", "JavaScript: enabled"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	got = strings.Join(pageInfoLines(loadedPage{loc: "asagao:start"}), "\n")
	for _, want := range []string{"Source: unavailable", "JavaScript: disabled"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestConsoleLogClear(t *testing.T) {
	var l consoleLog
	l.add("[info]", "hello")
	_, rev, _ := l.snapshot(0)
	l.clear()
	text, _, changed := l.snapshot(rev)
	if !changed || text != "" {
		t.Errorf("snapshot after clear = %q, %v", text, changed)
	}
}
