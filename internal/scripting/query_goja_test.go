//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #78: querySelector existed on document only; scripts calling
// it on an element (typically inside a DOMContentLoaded listener)
// got "Object has no member 'querySelector'".
func TestElementQuerySelector(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t,
		`<div id="outer"><p class="x">one</p><span><p class="x">two</p></span></div><p class="x">three</p>`),
		nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		document.addEventListener("DOMContentLoaded", function() {
			var outer = document.getElementById("outer");
			console.log("first", outer.querySelector(".x").textContent);
			console.log("all", outer.querySelectorAll(".x").length);
			console.log("scoped", outer.querySelectorAll("p").length,
				document.querySelectorAll("p").length);
			console.log("descendant", outer.querySelector("span p").textContent);
			console.log("outside", outer.querySelector(".y"));
			console.log("self-not-matched", outer.querySelector("div"));
		});
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: first one",
		"log: all 2",
		"log: scoped 2 3",
		"log: descendant two",
		"log: outside null",
		"log: self-not-matched null",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
