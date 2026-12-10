package rendercmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestParseArgsInputFlag(t *testing.T) {
	var errb bytes.Buffer
	c, err := parseArgs([]string{"-i", "page.html", "-o", "out.png"}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.input != "page.html" || c.output != "out.png" {
		t.Errorf("config = %+v", c)
	}
	// -i after other flags and with a URL.
	c, err = parseArgs([]string{"-format", "text", "-i", "https://example.com/a.html"}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.input != "https://example.com/a.html" || c.format != "text" {
		t.Errorf("config = %+v", c)
	}
	for _, bad := range [][]string{
		{"-i", "a.html", "b.html"},
		{"-i"},
	} {
		if _, err := parseArgs(bad, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded", bad)
		}
	}
}

func TestParseArgsJSFlags(t *testing.T) {
	var errb bytes.Buffer
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"a.html"}, true},
		{[]string{"-js", "a.html"}, true},
		{[]string{"-js=false", "a.html"}, false},
		{[]string{"-nojs", "a.html"}, false},
		{[]string{"a.html", "-nojs"}, false},
		{[]string{"-js", "-nojs", "a.html"}, false},
	} {
		c, err := parseArgs(tc.args, &errb)
		if err != nil {
			t.Fatalf("parseArgs(%v): %v", tc.args, err)
		}
		if c.runJS != tc.want {
			t.Errorf("parseArgs(%v).runJS = %v, want %v", tc.args, c.runJS, tc.want)
		}
	}
}

func TestParseArgsScriptFlags(t *testing.T) {
	var errb bytes.Buffer
	dir := t.TempDir()
	jsPath := filepath.Join(dir, "setup.js")
	if err := os.WriteFile(jsPath, []byte("window.__fromFile = 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	// -script and -script-file share one list, in command-line order,
	// also when they come after the input (reorderArgs must pair them).
	c, err := parseArgs([]string{
		"page.html",
		"-script", "window.__a = 1;",
		"-script-file", jsPath,
		"-script", "window.__b = 2;",
	}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.scripts) != 3 {
		t.Fatalf("scripts = %v, want 3 entries", c.scripts)
	}
	if c.scripts[0].name != "-script #1" || c.scripts[0].source != "window.__a = 1;" {
		t.Errorf("scripts[0] = %+v", c.scripts[0])
	}
	if c.scripts[1].name != jsPath || c.scripts[1].source != "window.__fromFile = 1;" {
		t.Errorf("scripts[1] = %+v", c.scripts[1])
	}
	if c.scripts[2].name != "-script #2" || c.scripts[2].source != "window.__b = 2;" {
		t.Errorf("scripts[2] = %+v", c.scripts[2])
	}
	// Scripts with JavaScript off are an error, never silently ignored.
	for _, args := range [][]string{
		{"-nojs", "-script", "1", "page.html"},
		{"-js=false", "-script-file", jsPath, "page.html"},
		{"-script-file", filepath.Join(dir, "missing.js"), "page.html"},
	} {
		if _, err := parseArgs(args, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded, want an error", args)
		}
	}
}

func TestParseArgsWaitFlags(t *testing.T) {
	var errb bytes.Buffer
	c, err := parseArgs([]string{
		"page.html",
		"-wait-selector", ".ready",
		"-wait-ms", "250",
		"-wait-script", "window.ok === true",
		"-wait-timeout", "3s",
	}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.waitSelector != ".ready" || c.waitMs != 250 || c.waitScript != "window.ok === true" || c.waitTimeout.Seconds() != 3 {
		t.Errorf("wait config = %+v", c)
	}
	for _, args := range [][]string{
		{"-wait-ms", "-1", "page.html"},
		{"-wait-timeout", "-1s", "page.html"},
		{"-wait-selector", "div[broken", "page.html"},
		{"-nojs", "-wait-script", "true", "page.html"},
		{"-js=false", "-wait-script", "true", "page.html"},
	} {
		if _, err := parseArgs(args, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded, want an error", args)
		}
	}
}
