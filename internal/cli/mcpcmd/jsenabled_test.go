//go:build asagao_js

package mcpcmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluateAndClickWithJS(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "js.html")
	if err := os.WriteFile(page, []byte(`<!DOCTYPE html>
<html>
<head><title>JS Page</title></head>
<body>
  <h1 id="out">Initial</h1>
  <button id="btn" onclick="document.getElementById('out').textContent = 'Clicked!'">Click me</button>
  <input id="inp" type="text" value="">
</body>
</html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	reqs := []string{
		callToolReq(1, "navigate", map[string]any{"url": page}),
		// Bare expression
		callToolReq(2, "evaluate", map[string]any{"script": "document.title"}),
		// Expression with trailing semicolon
		callToolReq(3, "evaluate", map[string]any{"script": "1 + 2;"}),
		// Function body with return
		callToolReq(4, "evaluate", map[string]any{"script": "const a = 6; const b = 7; return a * b;"}),
		// Returning a DOM element
		callToolReq(5, "evaluate", map[string]any{"script": "document.querySelector('#out')"}),
		// Click triggers JS onclick
		callToolReq(6, "click", map[string]any{"selector": "#btn"}),
		callToolReq(7, "text", map[string]any{"selector": "#out"}),
		// Type updates control value visible to JS
		callToolReq(8, "type", map[string]any{"selector": "#inp", "text": "hello"}),
		callToolReq(9, "evaluate", map[string]any{"script": "document.getElementById('inp').value"}),
		// JS exception returns isError: true
		callToolReq(10, "evaluate", map[string]any{"script": "throw new Error('kaboom')"}),
	}

	resps, stderr, code := runSession(t, []string{"-allow-file"}, reqs)
	if code != 0 {
		t.Fatalf("code = %d (stderr: %s)", code, stderr)
	}
	if len(resps) != len(reqs) {
		t.Fatalf("len(resps) = %d, want %d", len(resps), len(reqs))
	}

	if tr := decodeToolResult(t, resps[1]); tr.IsError || tr.Content[0].Text != `"JS Page"` {
		t.Errorf("eval title = %+v", tr)
	}
	if tr := decodeToolResult(t, resps[2]); tr.IsError || tr.Content[0].Text != "3" {
		t.Errorf("eval 1+2; = %+v", tr)
	}
	if tr := decodeToolResult(t, resps[3]); tr.IsError || tr.Content[0].Text != "42" {
		t.Errorf("eval return = %+v", tr)
	}
	if tr := decodeToolResult(t, resps[4]); tr.IsError {
		t.Errorf("eval element error = %+v", tr)
	} else {
		var el map[string]any
		if err := json.Unmarshal([]byte(tr.Content[0].Text), &el); err != nil {
			t.Fatalf("eval element json: %v (%s)", err, tr.Content[0].Text)
		}
		if el["tag"] != "h1" || el["id"] != "out" || el["text"] != "Initial" {
			t.Errorf("eval element = %+v", el)
		}
	}
	if tr := decodeToolResult(t, resps[6]); tr.IsError || tr.Content[0].Text != "Clicked!" {
		t.Errorf("text after JS click = %+v", tr)
	}
	if tr := decodeToolResult(t, resps[8]); tr.IsError || tr.Content[0].Text != `"hello"` {
		t.Errorf("input value after type = %+v", tr)
	}
	if tr := decodeToolResult(t, resps[9]); !tr.IsError || !strings.Contains(tr.Content[0].Text, "kaboom") {
		t.Errorf("eval exception = %+v", tr)
	}
}
