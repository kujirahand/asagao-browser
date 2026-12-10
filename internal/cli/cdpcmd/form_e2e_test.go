//go:build asagao_js && asagao_websocket

package cdpcmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const formGetHTML = `<h1>GET form</h1>
<form method="GET" action="/result">
  <input type="text" name="q" value="">
  <input type="submit" name="go" value="Search">
</form>`

const formPostHTML = `<h1>POST form</h1>
<form method="POST" action="/result">
  <input type="text" name="title" value="old-title">
  <textarea name="body">old-body</textarea>
  <input type="password" name="pw" value="secret">
  <input type="hidden" name="hid" value="fixed">
  <label><input type="checkbox" name="chk" value="yes"> check</label>
  <label><input type="radio" name="r" value="a" checked> A</label>
  <label><input type="radio" name="r" value="b"> B</label>
  <select name="sel">
    <option value="a" selected>A</option>
    <option value="b">B</option>
  </select>
  <input type="submit" name="save" value="yes">
</form>`

const formMultiHTML = `<h1>Multipart form</h1>
<form method="POST" action="/result" enctype="multipart/form-data">
  <input type="text" name="m" value="">
  <input type="submit" name="send" value="Send">
</form>`

// firstValues turns url.Values into a params map: a single value
// stays a string, several values become an array.
func firstValues(v url.Values) map[string]any {
	out := map[string]any{}
	for k, vs := range v {
		if len(vs) == 1 {
			out[k] = vs[0]
		} else {
			out[k] = vs
		}
	}
	return out
}

// newFormFixture serves the form pages, /result and /api used by
// puppeteer_form_e2e.js.
func newFormFixture(t *testing.T) *httptest.Server {
	t.Helper()
	record := func(method string, params map[string]any) []byte {
		b, err := json.Marshal(map[string]any{"method": method, "params": params})
		if err != nil {
			t.Errorf("marshal result: %v", err)
		}
		return b
	}
	mux := http.NewServeMux()
	for path, html := range map[string]string{
		"/get-form":   formGetHTML,
		"/post-form":  formPostHTML,
		"/multi-form": formMultiHTML,
	} {
		path, html := path, html
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			title := strings.TrimPrefix(path, "/")
			fmt.Fprint(w, page(title, html))
		})
	}
	mux.HandleFunc("/result", func(w http.ResponseWriter, r *http.Request) {
		var params map[string]any
		switch {
		case r.Method == http.MethodGet:
			params = firstValues(r.URL.Query())
		case strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			params = firstValues(r.MultipartForm.Value)
		default:
			body, _ := io.ReadAll(r.Body)
			vals, _ := url.ParseQuery(string(body))
			params = firstValues(vals)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, page("result", `<pre id="out">`+string(record(r.Method, params))+`</pre>`))
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		params := firstValues(r.URL.Query())
		body, _ := io.ReadAll(r.Body)
		if len(body) > 0 {
			vals, _ := url.ParseQuery(string(body))
			for k, v := range firstValues(vals) {
				params[k] = v
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(record(r.Method, params))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// TestNodeCDPFormE2E fills and submits forms (GET / POST / multipart)
// and issues fetch PUT / DELETE through the CDP server with
// puppeteer-core (testdata/puppeteer_form_e2e.js). It is skipped
// unless node and puppeteer-core are available (see TestNodeCDPE2E).
func TestNodeCDPFormE2E(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	nodePath := os.Getenv("CDP_E2E_NODE_MODULES")
	if nodePath == "" {
		nodePath = filepath.Join("testdata", "node_modules")
	}
	if _, err := os.Stat(filepath.Join(nodePath, "puppeteer-core")); err != nil {
		t.Skip("puppeteer-core is not installed (set CDP_E2E_NODE_MODULES or run npm ci in testdata/)")
	}
	nodePath, err = filepath.Abs(nodePath)
	if err != nil {
		t.Fatal(err)
	}

	fixture := newFormFixture(t)
	port, _ := startServer(t)

	version := getObject(t, "http://127.0.0.1:"+port+"/json/version", testToken)
	wsURL, ok := version["webSocketDebuggerUrl"].(string)
	if !ok || wsURL == "" {
		t.Fatalf("/json/version has no webSocketDebuggerUrl: %v", version)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join("testdata", "puppeteer_form_e2e.js"), wsURL, fixture.URL)
	cmd.Env = append(os.Environ(), "NODE_PATH="+nodePath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node puppeteer_form_e2e.js failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "FORM E2E PASS") {
		t.Fatalf("node puppeteer_form_e2e.js did not report %q:\n%s", "FORM E2E PASS", out)
	}
}
