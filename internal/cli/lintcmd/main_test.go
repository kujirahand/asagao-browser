package lintcmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/lint"
)

func TestParseArgs(t *testing.T) {
	var buf bytes.Buffer
	c, err := parseArgs([]string{"a.css", "-format", "json", "-strict", "b.svg"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if c.format != "json" || !c.strict || len(c.inputs) != 2 || c.inputs[0] != "a.css" || c.inputs[1] != "b.svg" {
		t.Fatalf("config = %+v", c)
	}
	c, err = parseArgs([]string{"a.css"}, &buf)
	if err != nil || c.format != "text" || c.strict {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	for _, bad := range [][]string{{}, {"-format", "xml", "a.css"}, {"-nope", "a.css"}} {
		if _, err := parseArgs(bad, &buf); err == nil {
			t.Errorf("parseArgs(%v) should fail", bad)
		}
	}
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		input, data, want string
	}{
		{"a.HTML", "", kindHTML},
		{"a.htm", "", kindHTML},
		{"a.css", "<html>", kindCSS},
		{"a.svg", "", kindSVG},
		{"https://example.com/x/a.css?v=1", "", kindCSS},
		{"noext", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, kindSVG},
		{"noext", "<!DOCTYPE html><p>x", kindHTML},
		{"noext", "p { color: red }", kindCSS},
	}
	for _, tt := range tests {
		if got := kindOf(tt.input, []byte(tt.data)); got != tt.want {
			t.Errorf("kindOf(%q, %q) = %s, want %s", tt.input, tt.data, got, tt.want)
		}
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		errs, warns int
		strict      bool
		want        int
	}{
		{0, 0, false, 0}, {1, 0, false, 1}, {0, 2, false, 0}, {0, 2, true, 1}, {0, 0, true, 0}, {1, 1, true, 1},
	}
	for _, tt := range tests {
		if got := exitCode(tt.errs, tt.warns, tt.strict); got != tt.want {
			t.Errorf("exitCode(%d, %d, %v) = %d, want %d", tt.errs, tt.warns, tt.strict, got, tt.want)
		}
	}
}

func TestWriteText(t *testing.T) {
	var buf bytes.Buffer
	writeText(&buf, []lint.Finding{
		{File: "a.css", Severity: "warning", Code: "css-property", Message: "unsupported CSS property: x", Count: 3},
		{File: "b.svg", Severity: "error", Code: "svg-parse", Message: "bad", Count: 1},
	})
	want := "a.css: warning css-property unsupported CSS property: x (x3)\nb.svg: error svg-parse bad\n"
	if buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
}

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	okCSS := write(t, dir, "ok.css", "p { color: red }")
	warnCSS := write(t, dir, "warn.css", "p { letter-spacing: 2px }")
	badSVG := write(t, dir, "bad.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><rect></svg>`)
	missing := filepath.Join(dir, "missing.css")

	run1 := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}

	if code, out, errs := run1(okCSS); code != 0 || out != "" || !strings.Contains(errs, "0 errors, 0 warnings") {
		t.Fatalf("clean: %d %q %q", code, out, errs)
	}
	code, out, errs := run1(warnCSS)
	if code != 0 || !strings.Contains(out, warnCSS+":1: warning css-property ") || !strings.Contains(errs, "0 errors, 1 warnings") {
		t.Fatalf("warning: %d %q %q", code, out, errs)
	}
	if code, _, _ := run1("-strict", warnCSS); code != 1 {
		t.Fatalf("strict warning: %d", code)
	}
	if code, _, _ := run1(badSVG); code != 1 {
		t.Fatalf("svg error: %d", code)
	}
	if code, _, _ := run1(); code != 2 {
		t.Fatalf("no input: %d", code)
	}
	if code, _, _ := run1("-format", "yaml", okCSS); code != 2 {
		t.Fatalf("bad format: %d", code)
	}

	// A missing input is reported and the rest still run.
	code, out, _ = run1("-format", "json", missing, warnCSS)
	if code != 1 {
		t.Fatalf("missing: %d", code)
	}
	var got struct {
		Findings []lint.Finding `json:"findings"`
		Errors   int            `json:"errors"`
		Warnings int            `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if got.Errors != 1 || got.Warnings != 1 || len(got.Findings) != 2 || got.Findings[0].Code != "load" {
		t.Fatalf("json result: %+v", got)
	}

	// Empty result is [] and not null.
	_, out, _ = run1("-format", "json", okCSS)
	if !strings.Contains(out, `"findings":[]`) {
		t.Fatalf("empty json: %s", out)
	}
}

func TestRunConfig(t *testing.T) {
	dir := t.TempDir()
	warnCSS := write(t, dir, "warn.css", "p { letter-spacing: 2px }")
	writeCfg := func(text string) string {
		p := filepath.Join(dir, "cfg.json")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run1 := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	// A rule upgraded to error fails the run without -strict.
	if code, out, _ := run1("-config", writeCfg(`{"rules": {"css-property": "error"}}`), warnCSS); code != 1 || !strings.Contains(out, ": error css-property ") {
		t.Fatalf("upgrade: %d %q", code, out)
	}
	// A rule turned off leaves no findings.
	if code, out, errs := run1("-config", writeCfg(`{"rules": {"css-property": "off"}}`), warnCSS); code != 0 || out != "" || !strings.Contains(errs, "0 errors, 0 warnings") {
		t.Fatalf("off: %d %q %q", code, out, errs)
	}
	// strict in the config fails on warnings.
	if code, _, _ := run1("-config", writeCfg(`{"strict": true}`), warnCSS); code != 1 {
		t.Fatalf("config strict: %d", code)
	}
	// A named config that cannot be read is a usage error.
	if code, _, _ := run1("-config", filepath.Join(dir, "missing.json"), warnCSS); code != 2 {
		t.Fatalf("missing config: %d", code)
	}
	// Discovery: .asagaolint.json in the working directory applies.
	write(t, dir, ".asagaolint.json", `{"rules": {"css-property": "off"}}`)
	t.Chdir(dir)
	if code, out, _ := run1(warnCSS); code != 0 || out != "" {
		t.Fatalf("discovery: %d %q", code, out)
	}
}
