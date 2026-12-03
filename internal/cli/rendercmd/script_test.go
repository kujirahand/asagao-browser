//go:build asagao_js

package rendercmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runRender runs the render command in dir and returns stdout, stderr
// and the run error.
func runRender(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := run(args, &out, &errb)
	return out.String(), errb.String(), err
}

func baseArgs(dir string, extra ...string) []string {
	args := []string{"-format", "dom", "-o", "-", "-settle", "120ms", "-timeout", "5s"}
	args = append(args, extra...)
	return append(args, filepath.Join(dir, "page.html"))
}

const plainPage = `<html><body><p id="t">ORIGINAL</p></body></html>`

func TestScriptInjectRewritesDOM(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	got, _, err := runRender(t, baseArgs(dir,
		"-script", `document.getElementById('t').textContent = 'INJECTED'`)...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "INJECTED") || strings.Contains(got, "ORIGINAL") {
		t.Errorf("DOM = %s, want INJECTED without ORIGINAL", got)
	}
}

func TestScriptOrderAndScriptFile(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	jsPath := filepath.Join(dir, "setup.js")
	if err := os.WriteFile(jsPath, []byte(
		`document.getElementById('t').textContent = window.__v + 'second';`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := runRender(t, baseArgs(dir,
		"-script", `window.__v = 'first-'`,
		"-script-file", jsPath)...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "first-second") {
		t.Errorf("DOM = %s, want first-second (scripts must run in order)", got)
	}
}

func TestScriptTimerIsWaitedFor(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	got, _, err := runRender(t, baseArgs(dir,
		"-script", `setTimeout(function(){ document.getElementById('t').textContent = 'AFTERTIMER'; }, 50)`)...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "AFTERTIMER") {
		t.Errorf("DOM = %s, want AFTERTIMER (the timer must be waited for)", got)
	}
}

func TestScriptResultPrintedToStderr(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	_, errb, err := runRender(t, baseArgs(dir, "-script", `1 + 2`)...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errb, "SCRIPT RESULT 3") {
		t.Errorf("stderr = %q, want SCRIPT RESULT 3", errb)
	}
}

func TestScriptErrorAbortsWithName(t *testing.T) {
	dir := t.TempDir()
	writeHTML(t, dir, "page.html", plainPage)
	_, _, err := runRender(t, baseArgs(dir,
		"-script", `throw new Error("boom")`)...)
	if err == nil {
		t.Fatal("run succeeded, want a script error")
	}
	if !strings.Contains(err.Error(), "-script #1") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error = %v, want it to name -script #1 and boom", err)
	}
}
