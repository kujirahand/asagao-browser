//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// SetEditableText applies a native editor's edit to a plaintext editing
// host and fires a trusted input event, but it must leave a decorated
// host (element children) untouched: those are not plaintext editors.
func TestSetEditableTextPlainAndDecorated(t *testing.T) {
	doc := parseDoc(t, `<div id="a" contenteditable="plaintext-only">old</div><div id="b" contenteditable="plaintext-only">x<b>bold</b></div>`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
document.getElementById("a").addEventListener("input", function(e) {
  console.log("input", e.isTrusted, e.target.textContent);
});
`}})
	s.SetEditableText(byID(doc, "a"), "new text")
	if v, _, err := s.Eval(`document.getElementById("a").textContent`, "t"); err != nil || v != "new text" {
		t.Errorf("a.textContent = %q, %v; want %q", v, err, "new text")
	}
	if got := strings.Join(*logs, "|"); !strings.Contains(got, "log: input true new text") {
		t.Errorf("logs = %s, want a trusted input event with the new text", got)
	}
	s.SetEditableText(byID(doc, "b"), "nope")
	if v, _, err := s.Eval(`document.getElementById("b").textContent`, "t"); err != nil || v != "xbold" {
		t.Errorf("b.textContent = %q, %v; want %q (decorated host unchanged)", v, err, "xbold")
	}
}
