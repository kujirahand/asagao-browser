//go:build asagao_js

package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Issue #806: a script form submission whose target names an iframe of
// the same document (the tag-manager beacon pattern) must not navigate
// the tab. The beacon endpoint is not even requested: frame loading is
// Issue #787 stage 2, so the submission is dropped.
func TestTabScriptSubmitToInPageFrameDoesNotNavigate(t *testing.T) {
	var beacons atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/form", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>
<iframe name="beacon" style="display:none"></iframe>
<form id="f" action="/beacon" method="post" target="beacon">
<input name="q" value="hello">
</form></body></html>`)
	})
	mux.HandleFunc("/beacon", func(w http.ResponseWriter, r *http.Request) {
		beacons.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>beacon</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(srv.URL + "/form"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tab.Session().Eval(`document.getElementById("f").submit()`, "test"); err != nil {
		t.Fatal(err)
	}
	if err := tab.AfterAction(); err != nil {
		t.Fatal(err)
	}
	if loc := tab.Location(); !strings.HasPrefix(loc, srv.URL+"/form") {
		t.Fatalf("location = %q, want to stay on /form", loc)
	}
	if n := beacons.Load(); n != 0 {
		t.Fatalf("beacon requests = %d, want 0 (submission dropped)", n)
	}
}

// The tag-manager pattern end to end: the page's script creates the
// iframe and the form, sets method/target/action as properties, and
// submits. The tab must stay put and the beacon must not be requested.
func TestTabScriptRTMBeaconPatternDoesNotNavigate(t *testing.T) {
	var beacons atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/form", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>top</body></html>`)
	})
	mux.HandleFunc("/beacon", func(w http.ResponseWriter, r *http.Request) {
		beacons.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>beacon</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(srv.URL + "/form"); err != nil {
		t.Fatal(err)
	}
	js := `var a = document.createElement("iframe");
		a.style.display = "none"; a.name = "grp15if_1"; a.id = "grp15if_1";
		document.body.appendChild(a);
		var f = document.createElement("form");
		f.method = "POST"; f.target = a.name; f.acceptCharset = "UTF-8";
		f.action = "` + srv.URL + `/beacon";
		var i = document.createElement("input");
		i.type = "hidden"; i.name = "service"; i.value = "ichiba";
		f.appendChild(i);
		document.body.appendChild(f);
		f.submit();`
	if _, _, err := tab.Session().Eval(js, "test"); err != nil {
		t.Fatal(err)
	}
	if err := tab.AfterAction(); err != nil {
		t.Fatal(err)
	}
	if loc := tab.Location(); !strings.HasPrefix(loc, srv.URL+"/form") {
		t.Fatalf("location = %q, want to stay on /form", loc)
	}
	if n := beacons.Load(); n != 0 {
		t.Fatalf("beacon requests = %d, want 0 (submission dropped)", n)
	}
}

// The same page without the named iframe keeps the old behaviour: the
// named target navigates (the headless tab has no extra tabs, so the
// submission is followed in place by submitScriptForm).
func TestTabScriptSubmitToMissingFrameStillSubmits(t *testing.T) {
	var beacons atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/form", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>
<form id="f" action="/beacon" method="get" target="beacon">
<input name="q" value="hello">
</form></body></html>`)
	})
	mux.HandleFunc("/beacon", func(w http.ResponseWriter, r *http.Request) {
		beacons.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body>beacon</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(srv.URL + "/form"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tab.Session().Eval(`document.getElementById("f").submit()`, "test"); err != nil {
		t.Fatal(err)
	}
	if err := tab.AfterAction(); err != nil {
		t.Fatal(err)
	}
	if n := beacons.Load(); n != 1 {
		t.Fatalf("beacon requests = %d, want 1", n)
	}
}
