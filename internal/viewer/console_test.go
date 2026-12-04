//go:build browser && asagao_js

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsoleCapturesPageLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "console.html")
	const html = `<!doctype html><title>Console test</title><script>
		let value = 41;
		console.warn("startup warning");
		throw new Error("startup exception");
	</script>`
	if err := os.WriteFile(path, []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	page := loadLocation(path, "", -1)
	if page.err != nil {
		t.Fatal(page.err)
	}
	defer page.parsed.Session.Close()
	if page.consoleLogs == nil {
		t.Fatal("JavaScript logs were not attached to the page")
	}
	logs, revision, _ := page.consoleLogs.snapshot(0)
	for _, want := range []string{"warn startup warning", "Error: startup exception"} {
		if !strings.Contains(logs, want) {
			t.Errorf("initial logs %q are missing %q", logs, want)
		}
	}

	value, has, err := page.parsed.Session.Eval(`console.info("evaluated"); ++value`, "console")
	if err != nil || !has || value != "42" {
		t.Fatalf("Eval = (%q, %t, %v), want (42, true, nil)", value, has, err)
	}
	logs, _, changed := page.consoleLogs.snapshot(revision)
	if !changed || !strings.Contains(logs, "info evaluated") {
		t.Errorf("updated logs = %q, changed = %t", logs, changed)
	}

	_, _, err = page.parsed.Session.Eval(`({toString() { throw new Error("conversion failed") }})`, "console")
	if err == nil || !strings.Contains(err.Error(), "conversion failed") {
		t.Errorf("Eval conversion error = %v", err)
	}
}
