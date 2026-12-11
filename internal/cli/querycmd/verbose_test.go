package querycmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerboseSummaryAndNoANSI(t *testing.T) {
	page := writePage(t)
	var out, errb bytes.Buffer
	code := Run([]string{"-verbose", "#main", page}, &out, &errb)
	if code != exitOK {
		t.Fatalf("exit = %d\n%s", code, errb.String())
	}
	got := errb.String()
	for _, want := range []string{"input: " + page + "\n", "elapsed: "} {
		if !strings.Contains(got, want) {
			t.Errorf("verbose stderr lacks %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("stderr has ANSI codes: %q", got)
	}
}

func TestNoVerboseNoSummary(t *testing.T) {
	page := writePage(t)
	_, _, stderr := runQuery(t, "#main", page)
	if strings.Contains(stderr, "elapsed: ") || strings.Contains(stderr, "input: ") {
		t.Errorf("debug lines without -verbose:\n%s", stderr)
	}
}

func TestVerboseFetchLogOverHTTP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><body><p id="a">x</p><img src="/missing.png"></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	var out, errb bytes.Buffer
	code := Run([]string{"-verbose", "-nojs", "#a", srv.URL + "/page.html"}, &out, &errb)
	if code != exitOK {
		t.Fatalf("exit = %d\n%s", code, errb.String())
	}
	got := errb.String()
	for _, want := range []string{
		"fetch " + srv.URL + "/page.html: status 200, ",
		"subresource " + srv.URL + "/missing.png failed after ",
		"RESOURCE FAILED " + srv.URL + "/missing.png\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr lacks %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("stderr has ANSI codes: %q", got)
	}
}
