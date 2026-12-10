package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRoute(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "page.txt") // exists, no document extension
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		act  action
		rest []string
	}{
		{[]string{"help"}, actHelp, nil},
		{[]string{"-h"}, actHelp, nil},
		{[]string{"--help"}, actHelp, nil},
		{[]string{"version"}, actVersion, nil},
		{[]string{"-version"}, actVersion, nil},
		{[]string{"--version"}, actVersion, nil},
		{[]string{"lint", "-strict", "a.html"}, actLint, []string{"-strict", "a.html"}},
		{[]string{"query", "#id", "-i", "a.html"}, actQuery, []string{"#id", "-i", "a.html"}},
		{[]string{"render", "-o", "x.png", "a.html"}, actRender, []string{"-o", "x.png", "a.html"}},
		{[]string{"cdp", "-port", "9333"}, actCDP, []string{"-port", "9333"}},
		{[]string{"mcp", "-allow-file"}, actMCP, []string{"-allow-file"}},
		{[]string{"browser-kiosk"}, actBrowserKiosk, []string{}},
		{[]string{"browser-kiosk", "a.html"}, actBrowserKiosk, []string{"a.html"}},
		{[]string{"browser"}, actBrowser, []string{}},
		{[]string{"browser", "a.html"}, actBrowser, []string{"a.html"}},
		// Shortcuts: the whole command line goes to the browser.
		{[]string{"https://example.com/"}, actBrowser, []string{"https://example.com/"}},
		{[]string{"HTTP://example.com/"}, actBrowser, []string{"HTTP://example.com/"}},
		{[]string{"missing.html"}, actBrowser, []string{"missing.html"}},
		{[]string{"missing.htm"}, actBrowser, []string{"missing.htm"}},
		{[]string{"missing.md"}, actBrowser, []string{"missing.md"}},
		{[]string{existing}, actBrowser, []string{existing}},
		// Unknown.
		{[]string{"bogus"}, actUnknown, []string{"bogus"}},
		{[]string{"missing.txt"}, actUnknown, []string{"missing.txt"}},
		{[]string{dir}, actUnknown, []string{dir}}, // a directory is not a page
	} {
		got := route(tc.args)
		if got.act != tc.act {
			t.Errorf("route(%q).act = %v, want %v", tc.args, got.act, tc.act)
			continue
		}
		if tc.rest != nil && !reflect.DeepEqual(got.args, tc.rest) {
			t.Errorf("route(%q).args = %q, want %q", tc.args, got.args, tc.rest)
		}
	}
}

func TestRouteNoArgs(t *testing.T) {
	old := prog
	defer func() { prog = old }()

	// The browser command opens the window on the start page.
	prog = "asagao"
	got := route(nil)
	if got.act != actBrowser {
		t.Fatalf("asagao route(nil).act = %v, want %v", got.act, actBrowser)
	}
	if got.args == nil || len(got.args) != 0 {
		t.Fatalf("asagao route(nil).args = %q, want an empty slice", got.args)
	}

	// The command-line-only gao build keeps the usage message.
	prog = "gao"
	got = route(nil)
	if got.act != actNoArgs {
		t.Fatalf("gao route(nil).act = %v, want %v", got.act, actNoArgs)
	}
}

func TestUsageTextNoArgsLine(t *testing.T) {
	old := prog
	defer func() { prog = old }()

	prog = "asagao"
	if text := usageText(); !strings.Contains(text, "asagao (no arguments)") {
		t.Errorf("asagao usage lacks the no-arguments line:\n%s", text)
	}
	prog = "gao"
	text := usageText()
	if strings.Contains(text, "(no arguments)") {
		t.Errorf("gao usage must not promise a window:\n%s", text)
	}
	if !strings.Contains(text, "usage: gao") {
		t.Errorf("gao usage lacks its own name:\n%s", text)
	}
}

func TestRunUsageAndVersion(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"help"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "usage: asagao") || errb.Len() != 0 {
		t.Errorf("help: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	// No arguments print the usage only for the gao build; the asagao
	// build opens the browser window instead (see TestRouteNoArgs),
	// which run() cannot do in a test.
	func() {
		old := prog
		defer func() { prog = old }()
		prog = "gao"
		if code := run(nil, &out, &errb); code != 2 || !strings.Contains(errb.String(), "usage: gao") || out.Len() != 0 {
			t.Errorf("gao no args: code=%d out=%q err=%q", code, out.String(), errb.String())
		}
	}()
	out.Reset()
	errb.Reset()
	if code := run([]string{"bogus"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "unknown command") {
		t.Errorf("unknown: code=%d err=%q", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"version"}, &out, &errb); code != 0 || out.String() != "asagao "+version+"\n" {
		t.Errorf("version: code=%d out=%q", code, out.String())
	}
	// lint with no input is a usage error from lintcmd.
	out.Reset()
	errb.Reset()
	if code := run([]string{"lint"}, &out, &errb); code != 2 {
		t.Errorf("lint without input: code=%d err=%q", code, errb.String())
	}
}

func TestProgNameForGao(t *testing.T) {
	old := prog
	defer func() { prog = old }()
	setProg("/usr/local/bin/gao")
	if prog != "gao" {
		t.Fatalf("setProg(gao) = %q", prog)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"version"}, &out, &errb); code != 0 || out.String() != "gao "+version+"\n" {
		t.Errorf("gao version: code=%d out=%q", code, out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"help"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "usage: gao") {
		t.Errorf("gao help: code=%d out=%q", code, out.String())
	}
	setProg("C:\\tools\\gao.exe")
	if prog != "gao" {
		t.Errorf("setProg(gao.exe) = %q", prog)
	}
	setProg("/usr/bin/something-else")
	if prog != "gao" {
		t.Errorf("setProg(unknown) must keep the previous name, got %q", prog)
	}
}

func TestRenderPipeline(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		pipe pipeline
		want []string // nil: not checked
	}{
		{"text", []string{"-format", "text", "a.html"}, pipeHeadless, []string{"-format", "text", "a.html"}},
		{"dom", []string{"-format=dom", "a.html"}, pipeHeadless, nil},
		{"json", []string{"a.html", "-format", "json"}, pipeHeadless, nil},
		{"structured", []string{"-format", "structured", "a.html"}, pipeHeadless, []string{"-format", "structured", "a.html"}},
		{"markdown", []string{"-format", "markdown", "a.html"}, pipeHeadless, []string{"-format", "markdown", "a.html"}},
		{"markdown of md input stays headless", []string{"-format", "markdown", "a.md"}, pipeHeadless, nil},
		{"png default", []string{"a.html"}, pipeHeadless, []string{"a.html"}},
		{"png by -o", []string{"-o", "x.png", "a.html"}, pipeHeadless, nil},
		{"svg", []string{"-format", "svg", "a.html"}, pipeHeadless, nil},
		{"unknown -o", []string{"-o", "x.bin", "a.html"}, pipeHeadless, nil},
		{"unknown format goes to rendercmd", []string{"-format", "gif", "a.html"}, pipeHeadless, nil},
		{"-i headless keeps flags", []string{"-i", "a.html", "-nojs"}, pipeHeadless, []string{"-i", "a.html", "-nojs"}},
		{"wait flags stay headless", []string{"-wait-selector", ".ready", "-wait-ms", "100", "-wait-script", "true", "-wait-timeout", "3s", "a.html"}, pipeHeadless, []string{"-wait-selector", ".ready", "-wait-ms", "100", "-wait-script", "true", "-wait-timeout", "3s", "a.html"}},
		{"png paged", []string{"-format", "png", "-paged", "a.html"}, pipeHTML, []string{"-format", "png", "a.html"}},
		{"svg paged by -o", []string{"-paged", "-o", "x.svg", "a.html"}, pipeHTML, []string{"-o", "x.svg", "a.html"}},
		{"paged=false stays headless", []string{"-paged=false", "-format", "png", "a.html"}, pipeHeadless, nil},
		{"pdf format html", []string{"-format", "pdf", "a.html"}, pipeHTML, []string{"-format", "pdf", "a.html"}},
		{"pdf by -o", []string{"-o", "x.pdf", "a.html"}, pipeHTML, []string{"-o", "x.pdf", "a.html"}},
		{"pdf by -o upper case", []string{"-o", "X.PDF", "a.html"}, pipeHTML, nil},
		{"pdf md", []string{"-o", "x.pdf", "a.md"}, pipeMarkdown, []string{"-o", "x.pdf", "a.md"}},
		{"pdf markdown ext", []string{"-format", "pdf", "a.markdown"}, pipeMarkdown, nil},
		{"pdf -i becomes positional", []string{"-i", "a.md", "-o", "x.pdf"}, pipeMarkdown, []string{"-o", "x.pdf", "a.md"}},
		{"pdf -i html", []string{"-i", "a.html", "-format", "pdf"}, pipeHTML, []string{"-format", "pdf", "a.html"}},
		{"pdf drops js flags", []string{"-js", "-nojs", "--js=false", "-o", "x.pdf", "a.html"}, pipeHTML, []string{"-o", "x.pdf", "a.html"}},
		{"pdf keeps value flags", []string{"-page-size", "A5", "-o", "x.pdf", "a.html"}, pipeHTML, []string{"-page-size", "A5", "-o", "x.pdf", "a.html"}},
		{"pdf value flag is not the input", []string{"-header", "a.md", "-o", "x.pdf", "b.html"}, pipeHTML, nil},
		{"pdf stdin", []string{"-o", "x.pdf", "-"}, pipeHTML, []string{"-o", "x.pdf", "-"}},
		{"pdf inline", []string{"-o", "x.pdf", "-e", "<p>x</p>"}, pipeHTML, nil},
		{"pdf several md", []string{"-o", "out", "-format", "pdf", "a.md", "b.md"}, pipeMarkdown, nil},
		{"pdf of URL", []string{"-format", "pdf", "https://example.com/"}, pipeHTML, []string{"-format", "pdf", "https://example.com/"}},
		{"pdf of URL by -o", []string{"-o", "x.pdf", "https://example.com/page.html"}, pipeHTML, nil},
		{"pdf of URL via -i", []string{"-i", "https://example.com/page.html", "-format", "pdf"}, pipeHTML, []string{"-format", "pdf", "https://example.com/page.html"}},
		{"paged png of URL", []string{"-format", "png", "-paged", "https://example.com/page.html"}, pipeHTML, nil},
		{"paged svg of URL", []string{"-format", "svg", "-paged", "https://example.com/page.html"}, pipeHTML, nil},
		{"pdf of Markdown URL is HTML", []string{"-format", "pdf", "https://example.com/notes.md"}, pipeHTML, nil},
		{"pdf of two URLs", []string{"-format", "pdf", "https://example.com/a.html", "https://example.com/b.html"}, pipeHTML, nil},
	} {
		got, err := renderPipeline(tc.args)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.pipe != tc.pipe {
			t.Errorf("%s: pipeline = %v, want %v", tc.name, got.pipe, tc.pipe)
		}
		if tc.want != nil && !reflect.DeepEqual(got.args, tc.want) {
			t.Errorf("%s: args = %q, want %q", tc.name, got.args, tc.want)
		}
	}
}

func TestRenderPipelineErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"format html", []string{"-format", "html", "a.html"}},
		{"format HTML", []string{"-format=HTML", "a.html"}},
		{"-i and positional (pdf)", []string{"-i", "a.html", "-format", "pdf", "b.html"}},
		{"mixed inputs", []string{"-format", "pdf", "a.md", "b.html"}},
		{"mixed local Markdown and URL", []string{"-format", "pdf", "a.md", "https://example.com/"}},
		{"bad -paged", []string{"-paged=maybe", "a.html"}},
	} {
		if got, err := renderPipeline(tc.args); err == nil {
			t.Errorf("%s: no error, got %+v", tc.name, got)
		}
	}
}
