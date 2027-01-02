package netload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The page is reported once its stylesheet is in, while an image is
// still downloading (Issue #989).
func TestOnPartialBeforeImagesArrive(t *testing.T) {
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><title>T</title><link rel=stylesheet href=/a.css>
<p>hello</p><img id=sized src=/slow.png width=40 height=20><img id=bare src=/slow2.png>`))
	})
	mux.HandleFunc("/a.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write([]byte(`p{color:#123456}`))
	})
	slow := func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.Write(lazyPlaceholderPNG)
	}
	mux.HandleFunc("/slow.png", slow)
	mux.HandleFunc("/slow2.png", slow)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	got := make(chan string, 10)
	type result struct {
		doc *Document
		err error
	}
	done := make(chan result, 1)
	go func() {
		doc, err := (&Loader{Client: srv.Client()}).Load(context.Background(), Request{URL: srv.URL + "/", OnPartial: func(p Partial) {
			b, err := os.ReadFile(p.Path)
			if err != nil {
				t.Error(err)
			}
			got <- string(b)
		}})
		done <- result{doc, err}
	}()
	var page string
	select {
	case page = <-got:
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("no partial page while the image was pending")
	}
	select {
	case <-done:
		t.Fatal("Load returned before the image arrived")
	default:
	}
	close(release)
	for _, want := range []string{"p{color:#123456}", "hello", "width=&#39;40&#39;", `src="` + srv.URL + `/slow2.png"`} {
		if !strings.Contains(page, want) {
			t.Errorf("partial page lacks %q:\n%s", want, page)
		}
	}
	r := <-done
	if r.err != nil {
		t.Fatal(r.err)
	}
	b, err := os.ReadFile(r.doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "data:image/svg+xml") || len(r.doc.Failed) != 0 {
		t.Errorf("finished page is affected by the snapshot: failed=%v\n%s", r.doc.Failed, b)
	}
	dir := filepath.Dir(r.doc.Path)
	r.doc.Cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("directory left behind: %v", err)
	}
}

func newTestReporter(t *testing.T, scripts bool, emit func(Partial)) *partialReporter {
	return &partialReporter{
		emit: emit, body: []byte("<p>x</p>"), dir: &loadDir{path: t.TempDir()},
		prog: newProgress(), scripts: scripts,
		newLocalizer: func() *localizer { return &localizer{deferredSet: map[string]bool{}} },
	}
}

// A load that is over before the first snapshot gets one only when
// scripts still have to run.
func TestPartialReporterFinishedLoad(t *testing.T) {
	for _, tc := range []struct {
		scripts bool
		want    int
	}{{false, 0}, {true, 1}} {
		n := 0
		stop := make(chan struct{})
		close(stop)
		newTestReporter(t, tc.scripts, func(Partial) { n++ }).run(stop)
		if n != tc.want {
			t.Errorf("scripts=%v: %d snapshots, want %d", tc.scripts, n, tc.want)
		}
	}
}

// Nothing is written once the directory has been removed.
func TestPartialReporterAfterCleanup(t *testing.T) {
	r := newTestReporter(t, true, func(Partial) { t.Error("snapshot after cleanup") })
	r.dir.remove()
	stop := make(chan struct{})
	close(stop)
	r.run(stop)
	if _, err := os.Stat(r.dir.path); !os.IsNotExist(err) {
		t.Errorf("directory came back: %v", err)
	}
}

// A frame that has been fetched is reported while the next one is still
// on its way.
func TestOnPartialReportsFrames(t *testing.T) {
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<iframe src=/1></iframe><iframe src=/2></iframe>`))
		case "/2":
			<-gate
			fallthrough
		default:
			w.Write([]byte("<p>frame</p>"))
		}
	}))
	defer srv.Close()
	want := `src="` + frameFileName(srv.URL+"/1") + `"`
	seen := make(chan struct{}, 10)
	done := make(chan error, 1)
	go func() {
		doc, err := (&Loader{Client: srv.Client()}).Load(context.Background(), Request{URL: srv.URL + "/", OnPartial: func(p Partial) {
			if b, _ := os.ReadFile(p.Path); strings.Contains(string(b), want) {
				seen <- struct{}{}
			}
		}})
		if err == nil {
			doc.Cleanup()
		}
		done <- err
	}()
	select {
	case <-seen:
	case <-time.After(10 * time.Second):
		t.Error("first frame not reported while the second was pending")
	}
	close(gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
