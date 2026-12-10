//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestSelectorDynamicPseudoClasses checks that :target, :focus and the
// other dynamic pseudo-classes are valid in querySelector and friends
// (GitHub's turbo:load listener queried ":target" and threw before).
func TestSelectorDynamicPseudoClasses(t *testing.T) {
	u, _ := url.Parse("https://example.com/page.html#sec")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<div id="wrap"><p id="sec">x</p><input id="in"></div><a name="old">a</a>`),
		u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var t = document.querySelector(":target");
		console.log(t && t.id, document.querySelectorAll(":hover, :active, :visited").length,
			document.getElementById("sec").matches(":target"), document.querySelector("#wrap:target-within") !== null);
		var inp = document.getElementById("in");
		console.log(document.querySelector(":focus"));
		inp.focus();
		console.log(document.querySelector(":focus").id, document.querySelector("div:focus-within").id,
			inp.matches(":not(:focus)"), document.querySelectorAll("p:not(:focus)").length);
		history.replaceState(null, "", "#old");
		console.log(document.querySelector(":target").tagName);
	`}})
	want := []string{
		"log: sec 0 true true",
		"log: null",
		"log: in wrap false 1",
		"log: A",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}
