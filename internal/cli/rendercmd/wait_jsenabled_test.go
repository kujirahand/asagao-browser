//go:build asagao_js

package rendercmd

import (
	"strings"
	"testing"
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
