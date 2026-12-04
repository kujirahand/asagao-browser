package lint

import (
	"strings"
	"testing"
)

func codes(fs []Finding) map[string]Finding {
	m := map[string]Finding{}
	for _, f := range fs {
		m[f.Code] = f
	}
	return m
}

func hasError(fs []Finding) bool {
	for _, f := range fs {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}

func skipWithoutFonts(t *testing.T) {
	t.Helper()
	if _, err := loadFonts(); err != nil {
		t.Skipf("no usable font: %v", err)
	}
}

func TestCheckHTML(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	bad := `<html><head><style>p { letter-spacing: 2px }</style></head><body><p>hi</p></body></html>`
	got := CheckHTML("bad.html", []byte(bad), dir)
	f, ok := codes(got)["css-property"]
	if !ok {
		t.Fatalf("no css-property finding: %+v", got)
	}
	if f.Severity != SeverityWarning || f.File != "bad.html" || f.Line != 1 || f.Count < 1 {
		t.Fatalf("finding = %+v", f)
	}
	if hasError(got) {
		t.Fatalf("unexpected error: %+v", got)
	}

	good := `<html><body><h1>Title</h1><p>hello</p></body></html>`
	if got := CheckHTML("good.html", []byte(good), dir); hasError(got) {
		t.Fatalf("unexpected error: %+v", got)
	}
}

func TestCheckCSS(t *testing.T) {
	got := CheckCSS("a.css", "p { letter-spacing: 2px }")
	if f, ok := codes(got)["css-property"]; !ok || f.Severity != SeverityWarning {
		t.Fatalf("got %+v", got)
	}
	if got := CheckCSS("ok.css", "p { color: red; margin: 4px }"); len(got) != 0 {
		t.Fatalf("clean sheet: %+v", got)
	}
}

func TestCheckSVG(t *testing.T) {
	const ns = `xmlns="http://www.w3.org/2000/svg"`
	tests := []struct {
		name string
		svg  string
		code string // wanted code, "" = no findings
		sev  string
	}{
		{"ok", `<svg ` + ns + ` width="10" height="10"><rect width="10" height="10"/></svg>`, "", ""},
		{"viewbox", `<svg ` + ns + ` width="10" height="10" viewBox="0 0 x"><rect width="5" height="5"/></svg>`, "svg-viewbox", SeverityWarning},
		{"script", `<svg ` + ns + ` width="10" height="10"><script>1</script></svg>`, "svg-script", SeverityWarning},
		{"text", `<svg ` + ns + ` width="40" height="10"><text x="0" y="8">hi</text></svg>`, "svg-text", SeverityWarning},
		{"size", `<svg ` + ns + `><rect width="5" height="5"/></svg>`, "svg-size", SeverityWarning},
		{"invalid width", `<svg ` + ns + ` width="invalid"><rect width="5" height="5"/></svg>`, "svg-size", SeverityWarning},
		{"percent width only", `<svg ` + ns + ` width="100%"><rect width="5" height="5"/></svg>`, "svg-size", SeverityWarning},
		{"width only", `<svg ` + ns + ` width="200"><rect width="5" height="5"/></svg>`, "", ""},
		{"viewbox inf", `<svg ` + ns + ` viewBox="0 0 Inf 100"><rect width="5" height="5"/></svg>`, "svg-viewbox", SeverityWarning},
		{"viewbox compact signs", `<svg ` + ns + ` viewBox="0-10 20 30"><rect width="5" height="5"/></svg>`, "svg-viewbox", SeverityWarning},
		{"broken", `<svg ` + ns + ` width="10" height="10"><rect></svg>`, "svg-parse", SeverityError},
		{"not svg", `<html></html>`, "svg-parse", SeverityError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckSVG(tt.name+".svg", []byte(tt.svg))
			if tt.code == "" {
				if len(got) != 0 {
					t.Fatalf("want no findings, got %+v", got)
				}
				return
			}
			f, ok := codes(got)[tt.code]
			if !ok || f.Severity != tt.sev {
				t.Fatalf("want %s %s, got %+v", tt.sev, tt.code, got)
			}
		})
	}
}

func TestCheckHTMLPositions(t *testing.T) {
	// Line numbers below are the point of the test; keep the layout.
	page := "<!doctype html>\n" + // 1
		"<style>\n" + // 2
		"p { letter-spacing: 2px; }\n" + // 3
		"</style>\n" + // 4
		"<p style=\"transform: rotate(1deg)\">x</p>\n" + // 5
		"<table><tr><td align=\"left\">y</td></tr></table>\n" // 6
	got := CheckHTML("pos.html", []byte(page), t.TempDir())
	byKey := map[string]Finding{}
	for _, f := range got {
		byKey[f.Code+"/"+f.Message] = f
	}
	for _, want := range []struct {
		key  string
		line int
	}{
		{"css-property/unsupported CSS property: letter-spacing", 3},
		{"css-property/unsupported CSS property: transform", 5},
		{"html-attribute/ignored HTML attribute: td[align]", 6},
	} {
		f, ok := byKey[want.key]
		if !ok {
			t.Fatalf("missing finding %s in %+v", want.key, got)
		}
		if f.Line != want.line {
			t.Errorf("%s: line = %d, want %d", want.key, f.Line, want.line)
		}
	}
}

func TestCheckCSSPositions(t *testing.T) {
	sheet := "p { color: red; }\ndiv { letter-spacing: 1px; }\nspan { display: inline-grid; }\n"
	got := CheckCSS("pos.css", sheet)
	lines := map[string]int{}
	for _, f := range got {
		lines[f.Message] = f.Line
	}
	if l := lines["unsupported CSS property: letter-spacing"]; l != 2 {
		t.Errorf("letter-spacing line = %d, want 2 (%+v)", l, got)
	}
	if l := lines["unsupported CSS value: display: inline-grid"]; l != 3 {
		t.Errorf("display:inline-grid line = %d, want 3 (%+v)", l, got)
	}
}

func TestCheckSVGPositions(t *testing.T) {
	svg := "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 x y\">\n" + // 1
		"<script>alert(1)</script>\n" + // 2
		"<text x=\"10\" y=\"20\">label</text>\n" + // 3
		"<rect width=\"100\" height=\"50\"/>\n</svg>\n"
	got := CheckSVG("pos.svg", []byte(svg))
	lines := map[string]int{}
	for _, f := range got {
		lines[f.Code] = f.Line
	}
	for code, want := range map[string]int{"svg-viewbox": 1, "svg-script": 2, "svg-text": 3, "svg-size": 1} {
		if lines[code] != want {
			t.Errorf("%s line = %d, want %d (%+v)", code, lines[code], want, got)
		}
	}
}

func TestCheckHTMLPositionOrderAndComments(t *testing.T) {
	// The inline style on line 2 precedes the <style> block on line 5,
	// so the transform finding must point at line 2. The comment inside
	// the style block mentions letter-spacing a line before the real
	// declaration, which is on line 7.
	page := "<!doctype html>\n" + // 1
		"<p style=\"transform: rotate(1deg)\">x</p>\n" + // 2
		"<pre>p { color: red; }</pre>\n" + // 3: same text as the sheet below, earlier in the body
		"<style>\n" + // 4
		"p { color: red; }\n" + // 5
		"/* letter-spacing: 9px */\n" + // 6
		"p { letter-spacing: 2px; transform: rotate(2deg); }\n" + // 7
		"</style>\n" // 8
	got := CheckHTML("ord.html", []byte(page), t.TempDir())
	lines := map[string]int{}
	for _, f := range got {
		lines[f.Message] = f.Line
	}
	if l := lines["unsupported CSS property: transform"]; l != 2 {
		t.Errorf("transform line = %d, want 2 (inline style precedes the style block): %+v", l, got)
	}
	if l := lines["unsupported CSS property: letter-spacing"]; l != 7 {
		t.Errorf("letter-spacing line = %d, want 7 (comment mention must not win): %+v", l, got)
	}
}

// An SVG that declares a huge raster size is an svg-render error,
// not an out-of-memory crash (Issue #330): lint used to rasterize at
// the intrinsic size with no limit.
func TestCheckSVGOversized(t *testing.T) {
	const ns = `xmlns="http://www.w3.org/2000/svg"`
	svg := `<svg ` + ns + ` width="100000" height="100000"><rect width="10" height="10"/></svg>`
	got := CheckSVG("huge.svg", []byte(svg))
	f, ok := codes(got)["svg-render"]
	if !ok || f.Severity != SeverityError {
		t.Fatalf("want an svg-render error, got %+v", got)
	}
	if !strings.Contains(f.Message, "exceeds the limit") {
		t.Fatalf("svg-render message = %q, want the size limit", f.Message)
	}
}
