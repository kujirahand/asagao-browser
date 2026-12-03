package lint

import "testing"

func TestCheckHTMLFindings(t *testing.T) {
	skipWithoutFonts(t)

	type expectedFinding struct {
		code     string
		severity string
	}

	tests := []struct {
		name     string
		html     string
		expected []expectedFinding
	}{
		{
			name:     "broken inline SVG",
			html:     `<svg><rect></svg>`,
			expected: []expectedFinding{{code: "html-unclosed", severity: SeverityWarning}},
		},
		{
			name:     "missing doctype",
			html:     `<html><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "html-doctype", severity: SeverityWarning}},
		},
		{
			name:     "foster parenting",
			html:     `<table><p>stray</p><tr><td>c</td></tr></table>`,
			expected: []expectedFinding{{code: "html-table-structure", severity: SeverityWarning}},
		},
		{
			name:     "stray end tags",
			html:     `</div></span>`,
			expected: []expectedFinding{{code: "html-unmatched-end-tag", severity: SeverityWarning}},
		},
		{
			name:     "mismatched nesting",
			html:     `<b><i>text</b></i>`,
			expected: []expectedFinding{{code: "html-unmatched-end-tag", severity: SeverityWarning}},
		},
		{
			name:     "nested paragraphs",
			html:     `<p>outer<p>inner</p></p>`,
			expected: []expectedFinding{{code: "html-unmatched-end-tag", severity: SeverityWarning}},
		},
		{
			name:     "nested anchors",
			html:     `<a href="#"><a href="#">text</a></a>`,
			expected: []expectedFinding{{code: "html-unmatched-end-tag", severity: SeverityWarning}},
		},
		{
			name:     "nested forms",
			html:     `<form><form><input></form></form>`,
			expected: []expectedFinding{{code: "html-unmatched-end-tag", severity: SeverityWarning}},
		},
		{
			name:     "unclosed tags",
			html:     `<div><p>text`,
			expected: []expectedFinding{{code: "html-unclosed", severity: SeverityWarning}},
		},
		{
			name:     "unclosed script",
			html:     `<html><body><script>var x = 1;</body></html>`,
			expected: []expectedFinding{{code: "html-unclosed", severity: SeverityWarning}},
		},
		{
			name:     "unknown CSS property",
			html:     `<html><head><style>p { nosuchprop: 1px }</style></head><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "css-property", severity: SeverityWarning}},
		},
		{
			name:     "invalid CSS color",
			html:     `<html><head><style>p { color: notacolor }</style></head><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "css-value", severity: SeverityWarning}},
		},
		{
			name:     "unknown CSS at rule",
			html:     `<html><head><style>@nosuch { p { color: red } }</style></head><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "css-at-rule", severity: SeverityWarning}},
		},
		{
			name:     "invalid calc expression",
			html:     `<html><head><style>p { width: calc(1px + ) }</style></head><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "css-value", severity: SeverityWarning}},
		},
		{
			name:     "invalid inline values",
			html:     `<html><body><p style="color: bogus; width: xyz">text</p></body></html>`,
			expected: []expectedFinding{{code: "css-value", severity: SeverityWarning}},
		},
		{
			name:     "unsupported font color attribute",
			html:     `<html><body><font color="red">text</font></body></html>`,
			expected: []expectedFinding{{code: "html-attribute", severity: SeverityWarning}},
		},
		{
			name:     "missing image",
			html:     `<html><body><img src="missing.png"></body></html>`,
			expected: []expectedFinding{{code: "image-decode", severity: SeverityWarning}},
		},
		{
			name:     "invalid data image",
			html:     `<html><body><img src="data:image/png;base64,@@@"></body></html>`,
			expected: []expectedFinding{{code: "image-decode", severity: SeverityWarning}},
		},
		{
			name:     "remote image",
			html:     `<html><body><img src="http://127.0.0.1:1/x.png"></body></html>`,
			expected: []expectedFinding{{code: "remote-resource", severity: SeverityWarning}},
		},
		{
			name:     "missing stylesheet",
			html:     `<html><head><link rel="stylesheet" href="nope.css"></head><body><p>text</p></body></html>`,
			expected: []expectedFinding{{code: "layout", severity: SeverityError}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const name = "input.html"
			findings := CheckHTML(name, []byte(tt.html), t.TempDir())

			for _, finding := range findings {
				if finding.File != name {
					t.Errorf("finding file = %q, want %q", finding.File, name)
				}
			}

			for _, want := range tt.expected {
				var found bool
				for _, finding := range findings {
					if finding.Code == want.code && finding.Severity == want.severity {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("missing finding code=%q severity=%q in %#v", want.code, want.severity, findings)
				}
			}

			if tt.name == "invalid inline values" {
				var count int
				for _, finding := range findings {
					if finding.Code == "css-value" {
						count++
					}
				}
				if count != 2 {
					t.Errorf("css-value findings = %d, want 2", count)
				}
			}
		})
	}
}

func TestCheckHTMLAggregatesFindingCount(t *testing.T) {
	skipWithoutFonts(t)

	findings := CheckHTML(
		"input.html",
		[]byte(`<html><head><style>p { letter-spacing: 1px } div { letter-spacing: 2px }</style></head><body><p>one</p><div>two</div></body></html>`),
		t.TempDir(),
	)
	finding, ok := codes(findings)["css-property"]
	if !ok {
		t.Fatalf("missing css-property finding: %#v", findings)
	}
	if finding.Count < 2 {
		t.Errorf("css-property count = %d, want at least 2", finding.Count)
	}
}

func TestCheckHTMLInvalidButSilent(t *testing.T) {
	skipWithoutFonts(t)

	// GitHub Issue #166 tracks investigation into html5lib-tests and WPT corpora.
	// If any case begins producing findings, that is progress, but this test must
	// be updated deliberately to record the new lint behavior.
	tests := []struct {
		name string
		data []byte
	}{
		{name: "unknown elements", data: []byte(`<foo>one</foo><blink>two</blink>`)},
		{name: "unknown attribute", data: []byte(`<p bogusattr="1">text</p>`)},
		{name: "duplicate id", data: []byte(`<p id="a">one</p><p id="a">two</p>`)},
		{name: "duplicate attribute", data: []byte(`<p id="a" id="b">text</p>`)},
		{name: "bad entity", data: []byte(`<p>&nosuchentity;</p>`)},
		{name: "title in body", data: []byte(`<!doctype html><html><body><title>Title</title></body></html>`)},
		{name: "unclosed comment", data: []byte(`<!-- oops`)},
		{name: "obsolete elements", data: []byte(`<center>text</center><marquee>text</marquee>`)},
		{name: "empty input", data: []byte(``)},
		{name: "plain text", data: []byte(`plain text with no tags`)},
		{name: "invalid UTF-8", data: []byte{'<', 'p', '>', 0xff, '<', '/', 'p', '>'}},
		{name: "bogus charset", data: []byte(`<meta charset="bogus-charset">`)},
		{name: "undefined CSS variable", data: []byte(`<style>p { color: var(--nope) }</style><p>text</p>`)},
		{name: "unclosed CSS block", data: []byte(`<style>p { color: red; </style><p>text</p>`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckHTML("input.html", tt.data, t.TempDir())
			if len(findings) != 0 {
				t.Errorf("findings = %#v, want none", findings)
			}
		})
	}
}

func TestCheckHTMLValidControls(t *testing.T) {
	skipWithoutFonts(t)

	tests := []struct {
		name string
		html string
	}{
		{
			name: "basic document",
			html: `<!doctype html><html><body><h1>Title</h1><p>hello</p></body></html>`,
		},
		{
			name: "doctype and valid stylesheet",
			html: `<!doctype html><html><head><style>p { color: red; margin: 4px }</style></head><body><p>hello</p></body></html>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckHTML("input.html", []byte(tt.html), t.TempDir())
			if len(findings) != 0 {
				t.Errorf("findings = %#v, want none", findings)
			}
		})
	}
}
