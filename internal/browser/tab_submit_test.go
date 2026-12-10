//go:build asagao_js

package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// scriptSubmitServer serves a form page at /form and records the query
// of each /result request.
func scriptSubmitServer(t *testing.T) (*httptest.Server, func() []url.Values) {
	t.Helper()
	var mu sync.Mutex
	var queries []url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/form", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>
<form id="f" action="/result" method="get">
<input name="q" value="hello">
<button id="b" type="submit" name="which" value="b1">Go</button>
</form></body></html>`)
	})
	mux.HandleFunc("/page2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>page2</body></html>`)
	})
	mux.HandleFunc("/result", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.Query())
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>result</body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, func() []url.Values {
		mu.Lock()
		defer mu.Unlock()
		return append([]url.Values(nil), queries...)
	}
}

func TestTabScriptFormSubmit(t *testing.T) {
	for _, tc := range []struct {
		name, js  string
		wantWhich string
	}{
		{"submit", `document.getElementById("f").submit()`, ""},
		{"requestSubmit", `document.getElementById("f").requestSubmit()`, ""},
		{"requestSubmit with submitter", `document.getElementById("f").requestSubmit(document.getElementById("b"))`, "b1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, queries := scriptSubmitServer(t)
			tab := NewTab(nil)
			defer tab.Close()
			if err := tab.Get(srv.URL + "/form"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := tab.Session().Eval(tc.js, "test"); err != nil {
				t.Fatal(err)
			}
			if err := tab.AfterAction(); err != nil {
				t.Fatal(err)
			}
			if loc := tab.Location(); !strings.HasPrefix(loc, srv.URL+"/result") {
				t.Fatalf("location = %q, want the /result page", loc)
			}
			qs := queries()
			if len(qs) != 1 {
				t.Fatalf("/result requests = %d, want 1", len(qs))
			}
			if got := qs[0].Get("q"); got != "hello" {
				t.Errorf("q = %q, want hello", got)
			}
			if got := qs[0].Get("which"); got != tc.wantWhich {
				t.Errorf("which = %q, want %q", got, tc.wantWhich)
			}
		})
	}
}

// A submission queued by one page is dropped when the tab has since
// moved to another page.
func TestTabScriptSubmitStaleAfterNavigation(t *testing.T) {
	srv, queries := scriptSubmitServer(t)
	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(srv.URL + "/form"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tab.Session().Eval(`document.getElementById("f").requestSubmit()`, "test"); err != nil {
		t.Fatal(err)
	}
	if err := tab.Get(srv.URL + "/page2"); err != nil {
		t.Fatal(err)
	}
	if err := tab.AfterAction(); err != nil {
		t.Fatal(err)
	}
	if loc := tab.Location(); !strings.HasSuffix(loc, "/page2") {
		t.Errorf("location = %q, want to stay on /page2", loc)
	}
	if n := len(queries()); n != 0 {
		t.Errorf("/result requests = %d, want 0", n)
	}
}

// A submit handler that cancels requestSubmit keeps the page where it is.
func TestTabScriptRequestSubmitPrevented(t *testing.T) {
	srv, queries := scriptSubmitServer(t)
	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(srv.URL + "/form"); err != nil {
		t.Fatal(err)
	}
	js := `var f = document.getElementById("f");
		f.addEventListener("submit", function (e) { e.preventDefault(); });
		f.requestSubmit()`
	if _, _, err := tab.Session().Eval(js, "test"); err != nil {
		t.Fatal(err)
	}
	if err := tab.AfterAction(); err != nil {
		t.Fatal(err)
	}
	if loc := tab.Location(); !strings.HasSuffix(loc, "/form") {
		t.Errorf("location = %q, want to stay on /form", loc)
	}
	if n := len(queries()); n != 0 {
		t.Errorf("/result requests = %d, want 0", n)
	}
}
