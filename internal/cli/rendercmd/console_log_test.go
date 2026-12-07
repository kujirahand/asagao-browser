//go:build asagao_js

package rendercmd

import (
	"bytes"
	"strings"
	"testing"
)

const consolePage = `<html><body><p>c</p>
<script>console.log("hello-log"); console.warn("hello-warn"); console.error("hello-error");</script>
</body></html>`

func runConsolePage(t *testing.T, extra ...string) string {
	t.Helper()
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", consolePage)
	args := append([]string{"-format", "dom", "-o", "-", "-settle", "100ms", "-timeout", "5s"}, extra...)
	var out, errb bytes.Buffer
	if err := run(append(args, in), &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	return errb.String()
}

func TestConsoleErrorAlwaysShown(t *testing.T) {
	got := runConsolePage(t)
	if !strings.Contains(got, "console.error: hello-error\n") {
		t.Errorf("console.error missing:\n%s", got)
	}
	for _, unwanted := range []string{"hello-log", "hello-warn"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%q shown without -verbose:\n%s", unwanted, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("ANSI codes on a non-terminal:\n%q", got)
	}
}

func TestConsoleAllLevelsWithVerbose(t *testing.T) {
	got := runConsolePage(t, "-verbose")
	for _, want := range []string{"console.log: hello-log\n", "console.warn: hello-warn\n", "console.error: hello-error\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("verbose stderr lacks %q:\n%s", want, got)
		}
	}
}
