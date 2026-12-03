package css

import "testing"

func TestVerticalAlignParse(t *testing.T) {
	cases := []struct {
		decl    string
		keyword string
		length  bool
	}{
		{"vertical-align: super", "super", false},
		{"vertical-align: SUB", "sub", false},
		{"vertical-align: middle", "middle", false},
		{"vertical-align: text-top", "text-top", false},
		{"vertical-align: text-bottom", "text-bottom", false},
		{"vertical-align: top", "top", false},
		{"vertical-align: bottom", "bottom", false},
		{"vertical-align: baseline", "", false},
		{"vertical-align: 5pt", "", true},
		{"vertical-align: -2px", "", true},
		{"vertical-align: 50%", "", true},
		{"vertical-align: calc(1em + 2px)", "", true},
		{"vertical-align: 0", "", true},
		{"vertical-align: 3", "", false}, // a non-zero bare number is invalid
		{"vertical-align: bogus", "", false},
	}
	for _, tc := range cases {
		doc, styles := compute(t, `<p style="`+tc.decl+`">x</p>`)
		s := styles.Style(find(doc.Body, "p"))
		if s.VerticalAlign != tc.keyword || (s.VerticalAlignLen != nil) != tc.length {
			t.Errorf("%s: VerticalAlign=%q len=%v, want %q len=%v", tc.decl, s.VerticalAlign, s.VerticalAlignLen, tc.keyword, tc.length)
		}
	}
}

func TestVerticalAlignInvalidKeepsPrevious(t *testing.T) {
	doc, styles := compute(t, `<p style="vertical-align: super; vertical-align: bogus">x</p>`)
	if got := styles.Style(find(doc.Body, "p")).VerticalAlign; got != "super" {
		t.Errorf("VerticalAlign = %q, want super", got)
	}
}

func TestVerticalAlignNotInherited(t *testing.T) {
	doc, styles := compute(t, `<p style="vertical-align: super"><span>x</span></p>`)
	if s := styles.Style(find(doc.Body, "span")); s.VerticalAlign != "" || s.VerticalAlignLen != nil {
		t.Errorf("child inherited vertical-align: %q %v", s.VerticalAlign, s.VerticalAlignLen)
	}
}

func TestVerticalAlignUA(t *testing.T) {
	doc, styles := compute(t, `<p><sub>a</sub><sup>b</sup></p>`)
	if got := styles.Style(find(doc.Body, "sub")).VerticalAlign; got != "sub" {
		t.Errorf("sub = %q", got)
	}
	if got := styles.Style(find(doc.Body, "sup")).VerticalAlign; got != "super" {
		t.Errorf("sup = %q", got)
	}
	doc, styles = compute(t, `<style>sup { vertical-align: baseline }</style><p><sup>b</sup></p>`)
	if got := styles.Style(find(doc.Body, "sup")).VerticalAlign; got != "" {
		t.Errorf("author override: sup = %q, want baseline", got)
	}
}
