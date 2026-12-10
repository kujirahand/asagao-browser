package rendercmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const structuredPage = `<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<title>  Sample   Page </title>
<meta name="description" content="A fictional page.">
<meta name="keywords" content="alpha, beta">
<meta property="og:title" content="OG Sample">
<meta name="twitter:card" content="summary">
<meta name="robots" content="noindex">
<link rel="canonical" href="/canon">
<link rel="stylesheet" href="style.css">
<script type="application/ld+json">{"@context":"https://schema.org","@type":"Thing","name":"Sample"}</script>
<script type="application/ld+json">{broken</script>
</head>
<body><p>body</p></body>
</html>`

func TestRunStructuredFormat(t *testing.T) {
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", structuredPage)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "structured", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	var got struct {
		URL          string              `json:"url"`
		Lang         string              `json:"lang"`
		Title        string              `json:"title"`
		Description  string              `json:"description"`
		Canonical    string              `json:"canonical"`
		Keywords     []string            `json:"keywords"`
		OpenGraph    map[string][]string `json:"openGraph"`
		Twitter      map[string][]string `json:"twitter"`
		Meta         map[string][]string `json:"meta"`
		Links        []map[string]string `json:"links"`
		JSONLd       []map[string]any    `json:"jsonLd"`
		JSONLdErrors []map[string]string `json:"jsonLdErrors"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if got.URL != "" {
		t.Errorf("url = %q, want empty for a file input", got.URL)
	}
	if got.Lang != "ja" || got.Title != "Sample Page" || got.Description != "A fictional page." {
		t.Errorf("lang/title/description = %q/%q/%q", got.Lang, got.Title, got.Description)
	}
	// A file input has no http base, so the reference stays as written.
	if got.Canonical != "/canon" {
		t.Errorf("canonical = %q, want /canon", got.Canonical)
	}
	if len(got.Keywords) != 2 || got.Keywords[0] != "alpha" || got.Keywords[1] != "beta" {
		t.Errorf("keywords = %v", got.Keywords)
	}
	if v := got.OpenGraph["og:title"]; len(v) != 1 || v[0] != "OG Sample" {
		t.Errorf("openGraph = %v", got.OpenGraph)
	}
	if v := got.Twitter["twitter:card"]; len(v) != 1 || v[0] != "summary" {
		t.Errorf("twitter = %v", got.Twitter)
	}
	if v := got.Meta["robots"]; len(v) != 1 || v[0] != "noindex" {
		t.Errorf("meta = %v", got.Meta)
	}
	if len(got.Links) != 1 || got.Links[0]["rel"] != "canonical" {
		t.Errorf("links = %v (stylesheet must be excluded)", got.Links)
	}
	if len(got.JSONLd) != 1 || got.JSONLd[0]["name"] != "Sample" {
		t.Errorf("jsonLd = %v", got.JSONLd)
	}
	if len(got.JSONLdErrors) != 1 || !strings.Contains(got.JSONLdErrors[0]["raw"], "broken") {
		t.Errorf("jsonLdErrors = %v", got.JSONLdErrors)
	}
	if !strings.HasSuffix(out.String(), "}\n") {
		t.Errorf("output should end with a newline: %q", out.String())
	}
}

func TestRunStructuredFormatToFile(t *testing.T) {
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<title>T</title><p>x</p>`)
	if err := run([]string{"-format", "structured", "-settle", "20ms", in}, new(bytes.Buffer), new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "page.structured.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m["title"] != "T" {
		t.Errorf("output = %s, %v", b, err)
	}
}

// TestRunStructuredNoJS checks that JSON-LD is still collected when
// scripts are disabled: the scripts then stay in doc.Scripts, so the
// extractor must not look for them in the tree (Issue #649).
func TestRunStructuredNoJS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	page := `<!doctype html><html><head><title>T</title>` +
		`<script type="application/ld+json">{"@type":"Thing","name":"x"}</script>` +
		`</head><body><p>body</p></body></html>`
	if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "structured", "-nojs", "-o", "-", path}, &out, &errb); err != nil {
		t.Fatalf("run: %v (%s)", err, errb.String())
	}
	if !strings.Contains(out.String(), `"Thing"`) {
		t.Errorf("structured output with -nojs lacks the JSON-LD block:\n%s", out.String())
	}
}
