package layout

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// layoutWithMedia lays out a document whose styles are computed
// against a media environment matching the page size (the viewport
// is the page, in CSS pixels), the way the conversion entry points
// drive it.
func layoutWithMedia(t *testing.T, src string, pageW, pageH float64) []*Page {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	pages, err := layoutWithMediaE(fonts, src, pageW, pageH)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// layoutWithMediaE is layoutWithMedia without testing.T, for use in
// worker goroutines (t.Fatal must run in the test goroutine).
func layoutWithMediaE(fonts *text.FontSet, src string, pageW, pageH float64) ([]*Page, error) {
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		return nil, err
	}
	media := css.Media{Type: "screen", Width: pageW / 0.75, Height: pageH / 0.75}
	styles := css.ComputeStylesOpts(doc, css.SheetsOf(doc.StylesheetText), nil, css.ComputeOptions{Media: media})
	return Layout(doc, styles, fonts, Options{PageWidth: pageW, PageHeight: pageH, BaseDir: "../../testdata"})
}

const vwDoc = `<div style="width:50vw;background:#f00">A</div>`

func fillWidth(t *testing.T, pages []*Page) float64 {
	t.Helper()
	fs := fills(pages)
	if len(fs) != 1 {
		t.Fatalf("fills = %d, want 1", len(fs))
	}
	return fs[0].W
}

// Viewport units resolve against the document's own media, not any
// package-level state (Issue #194).
func TestViewportUnitsFollowDocumentMedia(t *testing.T) {
	if got := fillWidth(t, layoutWithMedia(t, vwDoc, 800, 1000)); !posNearEq(got, 400) {
		t.Errorf("50vw on an 800pt page = %v, want 400", got)
	}
	if got := fillWidth(t, layoutWithMedia(t, vwDoc, 400, 1000)); !posNearEq(got, 200) {
		t.Errorf("50vw on a 400pt page = %v, want 200", got)
	}
}

// Two conversions with different page sizes running in parallel must
// never see each other's viewport. Run with -race to also catch data
// races on any shared state.
func TestParallelConversionsKeepViewports(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	worker := func(pageW, want float64) {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			pages, err := layoutWithMediaE(fonts, vwDoc, pageW, 1000)
			if err != nil {
				errs <- err
				return
			}
			fs := fills(pages)
			if len(fs) != 1 || !posNearEq(fs[0].W, want) {
				errs <- &viewportError{pageW: pageW, got: fs}
				return
			}
		}
	}
	wg.Add(2)
	go worker(800, 400)
	go worker(400, 200)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

type viewportError struct {
	pageW float64
	got   []RectItem
}

func (e *viewportError) Error() string {
	if len(e.got) == 0 {
		return fmt.Sprintf("page width %v: no fill produced", e.pageW)
	}
	return fmt.Sprintf("page width %v: fill width %v", e.pageW, e.got[0].W)
}

func posNearEq(a, b float64) bool {
	d := a - b
	return d < 0.01 && d > -0.01
}
