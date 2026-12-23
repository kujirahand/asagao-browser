//go:build asagao_js

package scripting

import (
	"path/filepath"
	"testing"
)

// Issue #881 phase 10: a frame inside a frame's document (reached
// through contentDocument) navigates when its src is a file: URL
// under the base directory, runs its scripts in a sub-session, and
// the frameAPI it stores on top is the top-level window's — the
// shape of WPT's not-fully-active nested tests.
func TestNestedFrameFileURLNavigates(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "blank.html",
		`<html><body></body></html>`)
	writeDynFrame(t, dir, "inner.html",
		`<html><body><script>top.frameAPI = { mark: "inner" };</script></body></html>`)
	innerURL := "file://" + filepath.Join(dir, "inner.html")
	logs := &syncLog{}
	fullyActiveSession(t, logs, dir, `<body></body>`, `
var outer = document.createElement("iframe");
outer.onload = function() {
  var outerDoc = outer.contentDocument;
  var inner = outerDoc.createElement("iframe");
  inner.addEventListener("load", function() {
    console.log("inner-loaded", window.frameAPI && window.frameAPI.mark);
  });
  inner.src = "`+innerURL+`";
  outerDoc.body.appendChild(inner);
};
outer.src = "/blank.html";
document.body.appendChild(outer);
`)
	wantLogs(t, logs, "log: inner-loaded inner")
}
