package browser

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/svgout"
)

func writeTestPage(t *testing.T, dir, name, html string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTabQueryTextMarkdownStructuredAndScreenshots(t *testing.T) {
	dir := t.TempDir()
	page := writeTestPage(t, dir, "sample.html", `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Sample Page</title>
  <meta name="description" content="Demo description">
  <meta property="og:title" content="OG Sample">
  <style>
    .hidden-css { display: none; }
    .invis-css { visibility: hidden; }
    #box { width: 200px; height: 60px; padding: 10px; border: 2px solid black; }
  </style>
</head>
<body>
  <h1 id="title" class="hero">Hello Asagao</h1>
  <div id="box"><p>Visible paragraph</p></div>
  <div class="hidden-css"><p id="gone">Hidden by display</p></div>
  <p class="invis-css">Hidden by visibility</p>
  <p hidden>Hidden by attribute</p>
  <script>var secretScriptText = "do not leak";</script>
  <details id="det"><summary>More</summary><p>Detail body</p></details>
  <a href="next.html">Next page</a>
</body>
</html>`)

	tab := NewTab(nil)
	defer tab.Close()

	// Before any load, inspection methods fail cleanly.
	if _, err := tab.Query("h1"); err == nil {
		t.Fatal("Query before load should fail")
	}
	if _, err := tab.Text(""); err == nil {
		t.Fatal("Text before load should fail")
	}
	if _, err := tab.Markdown(); err == nil {
		t.Fatal("Markdown before load should fail")
	}
	if _, err := tab.Structured(); err == nil {
		t.Fatal("Structured before load should fail")
	}
	if _, err := tab.ScreenshotSVG(svgout.Options{}); err == nil {
		t.Fatal("ScreenshotSVG before load should fail")
	}

	if err := tab.Get(page); err != nil {
		t.Fatalf("Get: %v", err)
	}

	// Query with BoxGeometry coordinates.
	matches, err := tab.Query("#box")
	if err != nil {
		t.Fatalf("Query(#box): %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("Query(#box) count = %d, want 1", len(matches))
	}
	if matches[0].Box == nil || matches[0].Box.Width <= 0 || matches[0].Box.Height <= 0 {
		t.Fatalf("Query(#box) box = %+v, want positive width and height", matches[0].Box)
	}
	if matches[0].Tag != "div" || matches[0].ID != "box" {
		t.Errorf("Query(#box) = %+v", matches[0])
	}

	// Hidden element has no box.
	hiddenMatches, err := tab.Query("#gone")
	if err != nil {
		t.Fatalf("Query(#gone): %v", err)
	}
	if len(hiddenMatches) != 1 || hiddenMatches[0].Box != nil {
		t.Errorf("Query(#gone) = %+v, want 1 match with nil box", hiddenMatches)
	}

	// Invalid selector returns error.
	if _, err := tab.Query("div["); err == nil {
		t.Error("invalid selector should fail")
	}

	// Text omits script, display:none, visibility:hidden, and [hidden].
	txt, err := tab.Text("")
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if !strings.Contains(txt, "Hello Asagao") || !strings.Contains(txt, "Visible paragraph") {
		t.Errorf("Text missing visible content: %q", txt)
	}
	for _, bad := range []string{"Hidden by display", "Hidden by visibility", "Hidden by attribute", "secretScriptText"} {
		if strings.Contains(txt, bad) {
			t.Errorf("Text leaked %q: %q", bad, txt)
		}
	}

	scoped, err := tab.Text("#title")
	if err != nil {
		t.Fatalf("Text(#title): %v", err)
	}
	if scoped != "Hello Asagao" {
		t.Errorf("Text(#title) = %q, want %q", scoped, "Hello Asagao")
	}

	// Markdown converts body and preserves closed <details> in the live DOM.
	md, err := tab.Markdown()
	if err != nil {
		t.Fatalf("Markdown: %v", err)
	}
	if !strings.Contains(md, "# Hello Asagao") || !strings.Contains(md, "Detail body") || !strings.Contains(md, "[Next page](next.html)") {
		t.Errorf("unexpected Markdown:\n%s", md)
	}
	detMatches, err := tab.Query("#det")
	if err != nil || len(detMatches) != 1 {
		t.Fatalf("Query(#det): %v (%d)", err, len(detMatches))
	}
	if _, hasOpen := detMatches[0].Attributes["open"]; hasOpen {
		t.Errorf("Markdown mutated live <details> open attribute: %+v", detMatches[0].Attributes)
	}

	// Structured metadata.
	meta, err := tab.Structured()
	if err != nil {
		t.Fatalf("Structured: %v", err)
	}
	if meta.Title != "Sample Page" || meta.Description != "Demo description" || len(meta.OpenGraph["og:title"]) != 1 || meta.OpenGraph["og:title"][0] != "OG Sample" {
		t.Errorf("unexpected Structured: %+v", meta)
	}

	// PNG screenshot.
	pngBytes, err := tab.ScreenshotPNGScale(1)
	if err != nil {
		t.Fatalf("ScreenshotPNGScale: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.DecodeConfig: %v", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		t.Errorf("unexpected PNG dimensions: %dx%d", cfg.Width, cfg.Height)
	}

	// SVG screenshot (default and debug).
	svgBytes, err := tab.ScreenshotSVG(svgout.Options{TextMode: svgout.TextModeText, Debug: true})
	if err != nil {
		t.Fatalf("ScreenshotSVG: %v", err)
	}
	svgStr := string(svgBytes)
	if !strings.Contains(svgStr, "<svg") || !strings.Contains(svgStr, "data-node-path") {
		t.Errorf("unexpected SVG output (len=%d)", len(svgStr))
	}
}
