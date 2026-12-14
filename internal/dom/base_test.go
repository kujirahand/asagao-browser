package dom

import (
	"strings"
	"testing"
)

func TestBaseHrefAndTarget(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><head>
<base href="https://example.com/sub/" target="_blank">
</head><body><p>x</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.BaseHref(); got != "https://example.com/sub/" {
		t.Errorf("BaseHref: %q", got)
	}
	if got := doc.BaseTarget(); got != "_blank" {
		t.Errorf("BaseTarget: %q", got)
	}
}

// Issue #806: InPageFrameTarget matches iframe/frame elements by name
// and never treats empty or reserved names as frames.
func TestInPageFrameTarget(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><body>
<iframe name="beacon"></iframe>
<iframe name="_blank"></iframe>
<div name="notaframe"></div>
</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"beacon", " beacon "} {
		if !doc.InPageFrameTarget(target) {
			t.Errorf("InPageFrameTarget(%q) = false, want true", target)
		}
	}
	for _, target := range []string{"", "_blank", "_self", "_parent", "_top", "missing", "notaframe"} {
		if doc.InPageFrameTarget(target) {
			t.Errorf("InPageFrameTarget(%q) = true, want false", target)
		}
	}
}

func TestBaseHrefFirstWins(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><head>
<base target="_self">
<base href="/first/">
<base href="/second/" target="_blank">
</head><body></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	// The first base with an href wins for the URL; the target comes
	// from the first base that has one, independently.
	if got := doc.BaseHref(); got != "/first/" {
		t.Errorf("BaseHref: %q", got)
	}
	if got := doc.BaseTarget(); got != "_self" {
		t.Errorf("BaseTarget: %q", got)
	}
}

func TestBaseAbsent(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><body><p>no base</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.BaseHref() != "" || doc.BaseTarget() != "" {
		t.Errorf("want empty, got %q / %q", doc.BaseHref(), doc.BaseTarget())
	}
}

func TestBaseEmptyAttrBlocksLater(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><head>
<base href="" target="">
<base href="/second/" target="_blank">
</head><body></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	// The first <base> has both attributes (empty), so it wins for
	// both; the second element is ignored entirely.
	if got := doc.BaseHref(); got != "" {
		t.Errorf("BaseHref: %q, want empty", got)
	}
	if got := doc.BaseTarget(); got != "" {
		t.Errorf("BaseTarget: %q, want empty", got)
	}
}
