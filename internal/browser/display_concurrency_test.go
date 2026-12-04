package browser

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// TestTabConcurrentDisplayAccess drives the tab from several
// goroutines the way the visible automation window does (Issue
// #305): navigations on one side, LayoutForDisplay / Title /
// ScreenshotPNG reads on the other. It exists to catch data races
// and deadlocks in Tab's locking; run it with -race for the full
// effect.
func TestTabConcurrentDisplayAccess(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.html")
	if err := os.WriteFile(p, []byte("<title>x</title><p>hello</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	tab := NewTab(nil)
	defer tab.Close()
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 3; j++ {
				_ = tab.Get(p)
				_, _ = tab.LayoutForDisplay(giobackend.NewRenderer())
				_ = tab.Title()
				_ = tab.CurrentURL()
				_, _ = tab.ScreenshotPNG()
			}
		}()
	}
	wg.Wait()
}
