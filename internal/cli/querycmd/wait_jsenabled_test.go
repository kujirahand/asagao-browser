//go:build asagao_js

package querycmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempHTML(t *testing.T, html string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestQueryWaitSelectorDynamic(t *testing.T) {
	page := writeTempHTML(t, `<html><body>
		<div id="list"></div>
		<script>
			setTimeout(function() {
				var p = document.createElement('p');
				p.className = 'late';
				p.textContent = 'ARRIVED';
				document.getElementById('list').appendChild(p);
			}, 400);
		</script>
	</body></html>`)

	rep, code, errOut := runQuery(t,
		"-settle", "100ms",
		"-wait-selector", ".late",
		"-wait-timeout", "3s",
		".late", page)
	if code != exitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	if rep.Count != 1 || rep.Matches[0].Text != "ARRIVED" {
		t.Errorf("rep = %+v, want 1 match ARRIVED", rep)
	}
}

func TestQueryWaitScriptDynamic(t *testing.T) {
	page := writeTempHTML(t, `<html><body>
		<p id="out">waiting</p>
		<script>
			setTimeout(function() {
				document.getElementById('out').textContent = 'DONE';
				window.__ready = true;
			}, 150);
		</script>
	</body></html>`)

	rep, code, errOut := runQuery(t,
		"-wait-script", "window.__ready",
		"-wait-timeout", "3s",
		"#out", page)
	if code != exitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	if rep.Count != 1 || rep.Matches[0].Text != "DONE" {
		t.Errorf("rep = %+v, want DONE", rep)
	}
}

func TestQueryWaitTimeoutReturnsUsageExit(t *testing.T) {
	page := writeTempHTML(t, `<html><body><p>static</p></body></html>`)
	_, code, errOut := runQuery(t,
		"-wait-selector", ".never",
		"-wait-timeout", "150ms",
		"p", page)
	if code != exitUsage || !strings.Contains(errOut, "timed out") {
		t.Fatalf("exit = %d, stderr = %q, want exitUsage and timeout message", code, errOut)
	}
}
