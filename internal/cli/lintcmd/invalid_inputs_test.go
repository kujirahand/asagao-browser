package lintcmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunMissingStylesheetReturnsError(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "broken.html", `<html><head><link rel="stylesheet" href="missing.css"></head><body><p>text</p></body></html>`)

	var stdout, stderr bytes.Buffer
	code := run([]string{path}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "error") {
		t.Errorf("output %q does not contain %q", stdout.String(), "error")
	}
	if !strings.Contains(stdout.String(), "layout") {
		t.Errorf("output %q does not contain %q", stdout.String(), "layout")
	}
}

func TestRunStrictTreatsWarningsAsErrors(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "warning.html", `<html><head><style>p { nosuchprop: 1px }</style></head><body><p>text</p></body></html>`)

	var stdout, stderr bytes.Buffer
	if code := run([]string{path}, &stdout, &stderr); code != 0 {
		t.Fatalf("non-strict exit code = %d, want 0; stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), path) {
		t.Errorf("output %q does not name %q", stdout.String(), path)
	}
	if !strings.Contains(stdout.String(), "css-property") {
		t.Errorf("output %q does not contain %q", stdout.String(), "css-property")
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-strict", path}, &stdout, &stderr); code != 1 {
		t.Fatalf("strict exit code = %d, want 1; stderr=%q", code, stderr.String())
	}
}

func TestRunJSONReportsErrors(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "broken.html", `<html><head><link rel="stylesheet" href="missing.css"></head><body><p>text</p></body></html>`)

	var stdout, stderr bytes.Buffer
	code := run([]string{"-format", "json", path}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%q", code, stderr.String())
	}

	var result struct {
		Findings []json.RawMessage `json:"findings"`
		Errors   int               `json:"errors"`
		Warnings int               `json:"warnings"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON output %q: %v", stdout.String(), err)
	}
	if result.Errors < 1 {
		t.Errorf("errors = %d, want at least 1", result.Errors)
	}
}

func TestRunUnclosedIsAWarning(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "unclosed.html", `<div><p>text`)

	var stdout, stderr bytes.Buffer
	code := run([]string{path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "html-unclosed") {
		t.Errorf("output = %q, want an html-unclosed warning", stdout.String())
	}
}
