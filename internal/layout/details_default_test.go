package layout

import (
	"strings"
	"testing"
)

func summaryControls(pages []*Page) []Control {
	var out []Control
	for _, c := range allControls(pages) {
		if c.Kind == "summary" {
			out = append(out, c)
		}
	}
	return out
}

func TestDefaultSummaryClosed(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	pages := run(t, `<details><p>Body text</p></details>`)
	got := pageTexts(pages[0])
	if !strings.Contains(got, "Details") {
		t.Errorf("default label missing: %q", got)
	}
	if strings.Contains(got, "Body") {
		t.Errorf("closed details shows its body: %q", got)
	}
	sc := summaryControls(pages)
	if len(sc) != 1 {
		t.Fatalf("summary controls = %d, want 1", len(sc))
	}
	if sc[0].W <= 0 || sc[0].H <= 0 {
		t.Errorf("summary control size = %vx%v, want positive", sc[0].W, sc[0].H)
	}
}

func TestDefaultSummaryOpen(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	pages := run(t, `<details open><p>Body text</p></details>`)
	got := pageTexts(pages[0])
	if !strings.Contains(got, "Details") || !strings.Contains(got, "Body") {
		t.Errorf("want label and body, got %q", got)
	}
	if n := len(summaryControls(pages)); n != 1 {
		t.Errorf("summary controls = %d, want 1", n)
	}
}
