//go:build asagao_js

package scripting

import "testing"

// item() / namedItem() on collections (Issue #789).
func TestCollectionItemAndNamedItem(t *testing.T) {
	_, logs := frameSession(t, `<div id="d"><meta name="a" content="1"><meta id="b" name="c" content="2"><span>t</span></div>`, `
		var m = document.getElementsByTagName("meta");
		console.log("first", m.item(0) === m[0], m.item(0).getAttribute("name"));
		console.log("range", m.item(99), m.item(-1), m.item(NaN));
		console.log("qsa", document.querySelectorAll("meta").item(1) === m[1]);
		console.log("child", document.getElementById("d").childNodes.item(2).tagName);
		console.log("named-id", m.namedItem("b") === m[1]);
		console.log("named-name", m.namedItem("a") === m[0]);
		console.log("named-none", m.namedItem("zzz"));
		console.log("len", m.length);
	`)
	// item(NaN) converts like a WebIDL unsigned long: NaN becomes
	// 0, so it returns the first element (Issue #866); item(-1)
	// wraps to 4294967295 and is out of range.
	wantLogs(t, logs, "log: first true a", "log: range null null [object HTMLMetaElement]",
		"log: qsa true", "log: child SPAN", "log: named-id true",
		"log: named-name true", "log: named-none null", "log: len 2")
}
