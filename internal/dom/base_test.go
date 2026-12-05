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
