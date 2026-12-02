package lint

import "testing"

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
	if f.Severity != SeverityWarning || f.File != "bad.html" || f.Line != 0 || f.Count < 1 {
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
