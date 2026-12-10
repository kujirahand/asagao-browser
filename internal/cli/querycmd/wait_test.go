package querycmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseArgsWaitFlags(t *testing.T) {
	var errb bytes.Buffer
	c, err := parseArgs([]string{
		".item", "page.html",
		"-wait-selector", ".ready",
		"-wait-ms", "150",
		"-wait-script", "window.ok",
		"-wait-timeout", "2s",
	}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.waitSelector != ".ready" || c.waitMs != 150 || c.waitScript != "window.ok" || c.waitTimeout.Seconds() != 2 {
		t.Errorf("wait config = %+v", c)
	}
	for _, args := range [][]string{
		{"-wait-ms", "-5", ".item", "page.html"},
		{"-wait-timeout", "-1s", ".item", "page.html"},
		{"-wait-selector", "div[broken", ".item", "page.html"},
		{"-nojs", "-wait-script", "true", ".item", "page.html"},
	} {
		if _, err := parseArgs(args, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded, want an error", args)
		}
	}
}

func TestQueryWaitStaticNoJS(t *testing.T) {
	page := writePage(t)
	rep, code, _ := runQuery(t, "-nojs", "-wait-selector", "#main", "-wait-ms", "20", ".item", page)
	if code != exitOK || rep.Count != 3 {
		t.Fatalf("exit = %d, count = %d, want 0/3", code, rep.Count)
	}
	_, code, errOut := runQuery(t, "-nojs", "-wait-selector", ".missing", ".item", page)
	if code != exitUsage || !strings.Contains(errOut, "JavaScript is disabled") {
		t.Fatalf("exit = %d, stderr = %q, want exitUsage and disabled-JS message", code, errOut)
	}
}
