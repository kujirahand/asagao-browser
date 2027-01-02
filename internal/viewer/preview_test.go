//go:build browser

package viewer

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func pollUntil(t *testing.T, st *browserState, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); {
		st.pollNavigation()
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// slowImageServer serves a page whose image waits for release.
func slowImageServer(t *testing.T) (url string, release func()) {
	t.Helper()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><title>Slow</title><p>text</p><input name=q value=v><img src=/i.png><p style="height:3000px">tall</p><p id=end>end</p>`))
	})
	mux.HandleFunc("/i.png", func(w http.ResponseWriter, r *http.Request) {
		<-gate
		w.Write(img.Bytes())
	})
	srv := httptest.NewServer(mux)
	open := true
	release = func() {
		if open {
			open = false
			close(gate)
		}
	}
	t.Cleanup(func() { release(); srv.Close() })
	return srv.URL + "/", release
}

// The tab shows the page while its image is still on the way, and the
// finished page replaces the preview without a second history entry or
// a scroll jump (Issue #989).
func TestPreviewWhileLoading(t *testing.T) {
	url, release := slowImageServer(t)
	st := newTabState(newToolbar())
	t.Cleanup(st.closeNow)
	st.navigate(url, "", -1)
	pollUntil(t, st, "the preview", func() bool { return st.page.doc != nil })
	if !st.page.preview || !st.loading {
		t.Fatalf("preview=%v loading=%v, want a preview of a load in flight", st.page.preview, st.loading)
	}
	if got := pageTitle(st.page); got != "Slow" {
		t.Errorf("title = %q", got)
	}
	if len(st.widgets) != 1 || !st.widgets[0].ed.ReadOnly {
		t.Errorf("preview text field accepts input that the finished page would lose")
	}
	st.scroll.Position.Offset = 123
	release()
	pollUntil(t, st, "the finished page", func() bool { return !st.loading })
	if st.page.preview {
		t.Error("still a preview after the load finished")
	}
	if st.widgets[0].ed.ReadOnly {
		t.Error("text field still read-only")
	}
	if st.scroll.Position.Offset != 123 {
		t.Errorf("scroll offset = %d, want 123 kept", st.scroll.Position.Offset)
	}
	if st.hist.Len() != 1 {
		t.Errorf("history length = %d, want 1", st.hist.Len())
	}
}

// Going back through a preview keeps the forward entries, and a fragment
// is jumped to again unless the user scrolled.
func TestPreviewHistoryAndFragment(t *testing.T) {
	url, release := slowImageServer(t)
	st := newTabState(newToolbar())
	t.Cleanup(st.closeNow)
	st.navigate(blankPageLoc, "", -1)
	pollUntil(t, st, "the blank page", func() bool { return !st.loading })
	st.navigate(startPageLoc, "", -1)
	pollUntil(t, st, "the start page", func() bool { return !st.loading })
	st.navigate(url, "end", 0)
	pollUntil(t, st, "the preview", func() bool { return st.page.preview })
	if st.pending == nil {
		t.Error("preview did not jump to the fragment")
	}
	// What the frame loop does with the jump.
	st.pending = nil
	st.scroll.Position.Offset = 2000
	st.noteFragJump()
	release()
	pollUntil(t, st, "the finished page", func() bool { return !st.loading })
	if st.pending == nil {
		t.Error("finished page did not jump to the fragment again")
	}
	if st.hist.Len() != 2 || st.hist.Index() != 0 {
		t.Errorf("history length=%d index=%d, want 2 and 0", st.hist.Len(), st.hist.Index())
	}
}

// A late preview is dropped, and a closed tab accepts none.
func TestPreviewSinkFinished(t *testing.T) {
	s := new(previewSink)
	cleaned := 0
	lp := loadedPage{cleanup: func() { cleaned++ }}
	s.offer(lp)
	s.offer(lp) // supersedes the first
	s.finish()
	s.offer(lp)
	if s.take() != nil || cleaned != 3 {
		t.Errorf("discarded %d previews, want 3", cleaned)
	}
}

// A load that fails after its preview leaves an ordinary page behind.
func TestPreviewThenFailure(t *testing.T) {
	url, _ := slowImageServer(t)
	st := newTabState(newToolbar())
	st.navigate(url, "", -1)
	pollUntil(t, st, "the preview", func() bool { return st.page.preview })
	st.navCh <- loadedPage{err: errors.New("boom")}
	st.pollNavigation()
	if st.page.preview || st.page.doc == nil || st.loadErr == nil {
		t.Errorf("preview=%v doc=%v err=%v", st.page.preview, st.page.doc != nil, st.loadErr)
	}
	st.loading = true // the real load is still running: let close discard it
	st.close()
}

// A finished page waits for the pointer to be released, so a click or a
// selection begun on the preview is not lost.
func TestFinishedPageWaitsForPointer(t *testing.T) {
	for name, hold := range map[string]func(*browserState, bool){
		"press": func(st *browserState, on bool) {
			st.press = nil
			if on {
				st.press = &pressState{}
			}
		},
		"selection": func(st *browserState, on bool) { st.selection.held = on },
	} {
		t.Run(name, func(t *testing.T) {
			url, release := slowImageServer(t)
			st := newTabState(newToolbar())
			t.Cleanup(st.closeNow)
			st.navigate(url, "", -1)
			pollUntil(t, st, "the preview", func() bool { return st.page.preview })
			hold(st, true)
			release()
			pollUntil(t, st, "the load", func() bool { return len(st.navCh) == 1 })
			if st.pollNavigation() || !st.page.preview {
				t.Fatal("page replaced while the pointer was held")
			}
			if st.takeDeferredSwap() {
				t.Error("frame requested before the release")
			}
			hold(st, false)
			if !st.takeDeferredSwap() || st.takeDeferredSwap() {
				t.Error("want exactly one frame requested after the release")
			}
			if !st.pollNavigation() || st.page.preview {
				t.Error("finished page not shown after the release")
			}
		})
	}
}

// A frame document in a preview hides <noscript>, as its page does.
func TestPreviewFrameHidesNoscript(t *testing.T) {
	if !scripting.New().Enabled() {
		t.Skip("needs JavaScript")
	}
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	links := func(frame string) int {
		write("frame-1.html", frame)
		p := write("index.html", `<!doctype html><iframe src=frame-1.html width=300 height=200></iframe>`)
		lp, err := loadPreview(netload.Partial{Path: p, Base: &url.URL{Scheme: "http", Host: "127.0.0.1", Path: "/"}}, "", -1)
		if err != nil {
			t.Fatal(err)
		}
		defer discardLoad(lp)
		return len(lp.clicks)
	}
	if n := links(`<a href=/a>shown</a><noscript><a href=/b>hidden</a></noscript>`); n != 1 {
		t.Errorf("frame shows %d links, want only the one outside <noscript>", n)
	}
}
