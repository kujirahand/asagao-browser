//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// PR #718: DuckDuckGo referenced CharacterData and threw
// "ReferenceError: CharacterData is not defined". CharacterData /
// Text / Comment / ProcessingInstruction / DocumentType must exist
// as globals with the spec prototype chains, and text, comment and
// doctype nodes must actually carry those prototypes (wrap() used to
// reset comment and doctype wrappers to Node.prototype, so
// `comment instanceof Comment` was false even with the globals).
func TestCharacterDataInterfaces718(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<div id="d">hi<!--cmt--></div>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var tn = document.getElementById("d").firstChild;
		var tn2 = document.createTextNode("y");
		var cn = document.createComment("x");
		var dt = document.implementation.createDocumentType("html", "", "");
		console.log("typeofs", typeof CharacterData, typeof Text, typeof Comment,
			typeof DocumentType, typeof ProcessingInstruction);
		console.log("text", tn instanceof Text, tn instanceof CharacterData,
			tn instanceof Node, tn instanceof Comment, tn instanceof Element,
			Object.prototype.toString.call(tn));
		console.log("text2", tn2 instanceof Text, tn2 instanceof CharacterData);
		console.log("comment", cn instanceof Comment, cn instanceof CharacterData,
			cn instanceof Node, cn instanceof Text,
			Object.prototype.toString.call(cn));
		console.log("doctype", dt instanceof DocumentType, dt instanceof Node,
			dt instanceof HTMLElement, Object.prototype.toString.call(dt));
		console.log("chains",
			Object.getPrototypeOf(Text.prototype) === CharacterData.prototype,
			Object.getPrototypeOf(Comment.prototype) === CharacterData.prototype,
			Object.getPrototypeOf(ProcessingInstruction.prototype) === CharacterData.prototype,
			Object.getPrototypeOf(CharacterData.prototype) === Node.prototype,
			Object.getPrototypeOf(DocumentType.prototype) === Node.prototype);
		try { new CharacterData(); console.log("ctor", "no-throw"); }
		catch (e) { console.log("ctor", e instanceof TypeError); }
	`}})
	s.sync(func() {})
	got := logs.String()
	for _, want := range []string{
		"log: typeofs function function function function function",
		"log: text true true true false false [object Text]",
		"log: text2 true true",
		"log: comment true true true false [object Comment]",
		"log: doctype true true false [object DocumentType]",
		"log: chains true true true true true",
		"log: ctor true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}
