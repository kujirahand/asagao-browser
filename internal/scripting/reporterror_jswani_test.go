//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #551: window.reportError exists, reports the value to the
// session log as an error, and never throws.
func TestReportError551(t *testing.T) {
	var logs []string
	// Use a session whose log we capture directly.
	doc := parseDoc(t, `<div id="a"></div>`)
	s := NewSession(doc, nil, nil, func(level, text string) {
		if level == "error" {
			logs = append(logs, text)
		}
	})
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var hostile = {};
Object.defineProperty(hostile, "name", { get: function() { throw new Error("nope"); } });
var survives = true;
try {
  reportError(null); reportError(42); reportError(true); reportError(hostile);
} catch (e) { survives = false; }
typeof reportError + ":" + String(reportError(new Error("boom")) === undefined) + ":" +
String(reportError("plain") === undefined) + ":" + String(reportError() === undefined) + ":" + survives`, "reportError-test")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "function:true:true:true:true" {
		t.Fatalf("got %q", got)
	}
	joined := strings.Join(logs, "|")
	if !strings.Contains(joined, "could not be serialized") {
		t.Errorf("hostile value not handled: %q", joined)
	}
	if len(logs) != 7 {
		t.Errorf("want 7 error log entries, got %d: %q", len(logs), joined)
	}
	if !strings.Contains(joined, "Error: boom") {
		t.Errorf("error value not reported: %q", joined)
	}
	if !strings.Contains(joined, "plain") {
		t.Errorf("string value not reported: %q", joined)
	}
	if !strings.Contains(joined, "undefined") {
		t.Errorf("no-arg call not reported: %q", joined)
	}
}
