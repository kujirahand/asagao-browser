//go:build asagao_js

package scripting

import "testing"

func TestDefinedPseudoClassWithRegistry(t *testing.T) {
	got := runCustomElements(t, `<div><x-a></x-a><react-partial></react-partial><p></p></div>`, `
		const names = (sel) => Array.from(document.querySelectorAll(sel)).map((e) => e.tagName.toLowerCase()).join(",");
		try {
			console.log("before", names(":not(:defined)"));
			customElements.define("x-a", class extends HTMLElement {});
			console.log("after", names(":not(:defined)"));
			console.log("x-a", document.querySelector("x-a").matches(":defined"));
			console.log("p", document.querySelector("p").matches(":defined"));
			console.log("rp", document.querySelector("react-partial").matches(":defined"));
		} catch (e) {
			console.log("error", e.message);
		}
	`)
	checkCE(t, got,
		"log: before x-a,react-partial",
		"log: after react-partial",
		"log: x-a true",
		"log: p true",
		"log: rp false",
	)
}
