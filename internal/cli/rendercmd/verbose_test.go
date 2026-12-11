package rendercmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveWithMissingImage serves a page whose only image is a 404.
func serveWithMissingImage(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><body><p>verbose</p><img src="/missing.png"></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// Written to a buffer (a pipe in real use), stderr never carries ANSI codes.
func TestStderrHasNoANSIWhenNotATerminal(t *testing.T) {
	srv := serveWithMissingImage(t)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "dom", "-o", "-", "-settle", "20ms", "-verbose", srv.URL + "/page.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if strings.Contains(errb.String(), "\x1b") {
		t.Errorf("stderr has ANSI codes: %q", errb.String())
	}
	if !strings.Contains(errb.String(), "RESOURCE FAILED "+srv.URL+"/missing.png\n") {
		t.Errorf("RESOURCE FAILED line changed: %q", errb.String())
	}
}

func TestVerboseDebugOutput(t *testing.T) {
	srv := serveWithMissingImage(t)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "dom", "-o", "-", "-settle", "20ms", "-verbose", srv.URL + "/page.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := errb.String()
	for _, want := range []string{
		"input: " + srv.URL + "/page.html\n",
		"format: dom\n",
		"output: -\n",
		"fetch " + srv.URL + "/page.html: status 200, ",
		"subresource " + srv.URL + "/missing.png failed after ",
		"settle warnings: 0\n",
		"elapsed: ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("verbose stderr lacks %q\n%s", want, got)
		}
	}
}

func TestNoVerboseNoDebugOutput(t *testing.T) {
	srv := serveWithMissingImage(t)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "dom", "-o", "-", "-settle", "20ms", srv.URL + "/page.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	for _, unwanted := range []string{"input: ", "fetch ", "subresource ", "elapsed: "} {
		if strings.Contains(errb.String(), unwanted) {
			t.Errorf("stderr has %q without -verbose\n%s", unwanted, errb.String())
		}
	}
}

func TestVerboseLocalFileSummary(t *testing.T) {
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<p>local</p>`)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "dom", "-o", "-", "-settle", "20ms", "-verbose", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	for _, want := range []string{"input: " + in, "format: dom", "elapsed: "} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("stderr lacks %q\n%s", want, errb.String())
		}
	}
}
