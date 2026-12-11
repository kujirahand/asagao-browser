//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// TestSetViewport checks that the host viewport size reaches
// innerWidth / screen and that a later change fires "resize" (Issue #347).
func TestSetViewport(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader("<html><body></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(doc, &url.URL{Scheme: "file", Path: "/x.html"}, nil, func(string, string) {})
	defer s.Close()
	s.SetViewport(800, 600)
	s.Run([]Script{{Name: "a", Source: `var resized = 0; addEventListener("resize", function(){ resized++ });`}})
	eval := func(src string) string {
		t.Helper()
		v, _, err := s.Eval(src, "t")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := eval(`innerWidth + "x" + innerHeight + " " + screen.width + " " + resized`); got != "800x600 800 0" {
		t.Fatalf("initial = %q", got)
	}
	s.SetViewport(1200, 700)
	if got := eval(`innerWidth + "x" + innerHeight + " " + resized`); got != "1200x700 1" {
		t.Fatalf("after resize = %q", got)
	}
	s.SetViewport(1200, 700) // unchanged: no event
	if got := eval(`resized`); got != "1" {
		t.Fatalf("same size fired resize: %q", got)
	}
}
