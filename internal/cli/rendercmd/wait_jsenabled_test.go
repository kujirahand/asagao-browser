//go:build asagao_js

package rendercmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRenderWaitSelector(t *testing.T) {
	dir := t.TempDir()
	// Fires after 400ms (longer than default 300ms settle), so -wait-selector
	// must wait for it and include it in the rendered DOM.
	writeHTML(t, dir, "page.html", `<html><body>
		<div id="box"></div>
		<script>
			setTimeout(function() {
				var p = document.createElement('p');
				p.className = 'async-done';
				p.textContent = 'LOADED';
				document.getElementById('box').appendChild(p);
			}, 400);
		</script>
	</body></html>`)

	got, _, err := runRender(t, baseArgs(dir,
		"-wait-selector", ".async-done",
		"-wait-timeout", "3s")...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "LOADED") {
		t.Errorf("DOM = %s, want LOADED", got)
	}
}

func TestRenderWaitScript(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", `<html><body>
		<p id="status">init</p>
		<script>
			setTimeout(function() {
				document.getElementById('status').textContent = 'READY';
				window.__done = true;
			}, 200);
		</script>
	</body></html>`)

	got, _, err := runRender(t, baseArgs(dir,
		"-wait-script", "window.__done === true",
		"-wait-timeout", "3s")...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "READY") {
		t.Errorf("DOM = %s, want READY", got)
	}
}

func TestRenderWaitMs(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", `<html><body>
		<p id="status">init</p>
		<script>
			setTimeout(function() {
				document.getElementById('status').textContent = 'DELAYED';
			}, 80);
		</script>
	</body></html>`)

	got, _, err := runRender(t, baseArgs(dir, "-wait-ms", "200")...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "DELAYED") {
		t.Errorf("DOM = %s, want DELAYED", got)
	}
}

func TestRenderWaitTimeoutError(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	_, _, err := runRender(t, baseArgs(dir,
		"-wait-selector", ".never-appears",
		"-wait-timeout", "150ms")...)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout error", err)
	}
}

func TestRenderTimeoutPropagatesToFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte("<html><body>slow</body></html>"))
		}
	}))
	defer srv.Close()

	var out, errb bytes.Buffer
	start := time.Now()
	err := run([]string{"-format", "dom", "-o", "-", "-timeout", "200ms", srv.URL}, &out, &errb)
	if err == nil {
		t.Fatalf("run succeeded, want timeout error")
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("run took %v, want prompt cancellation at -timeout", d)
	}
}

func TestRenderTimeoutInterruptsLongScript(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", `<html><body>
		<p id="p">visible</p>
		<script>
			setTimeout(function() { while (true) {} }, 20);
		</script>
	</body></html>`)

	var out, errb bytes.Buffer
	start := time.Now()
	err := run([]string{"-format", "dom", "-o", "-", "-settle", "100ms", "-timeout", "250ms", "-profile", dir + "/page.html"}, &out, &errb)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("run took %v, want prompt interrupt at -timeout", d)
	}
	if !strings.Contains(out.String(), "visible") {
		t.Errorf("output lacks page content: %s", out.String())
	}
	if !strings.Contains(errb.String(), "warning:") {
		t.Errorf("stderr lacks timeout warning:\n%s", errb.String())
	}
	if !strings.Contains(errb.String(), "うち 静穏待ち (settle):") {
		t.Errorf("stderr lacks settle breakdown:\n%s", errb.String())
	}
}
