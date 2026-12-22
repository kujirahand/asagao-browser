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

func TestStructuralQuerySelectors(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t,
		`<div id="group"><p id="a">A</p><span id="b"> </span><p id="c">C</p><p id="d"></p></div>`),
		nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var group = document.querySelector("#group");
		console.log(document.querySelector("#group > :nth-child(even)").id);
		console.log(group.querySelector("p:nth-last-of-type(2)").id);
		console.log(group.querySelectorAll(":empty").map(function (e) { return e.id; }).join(","));
		console.log(document.querySelectorAll("#group > p:nth-child(odd)").length);
		try {
			document.querySelectorAll("p:nth-child(foo)");
		} catch (e) {
			console.log("invalid selector");
		}
	`}})
	s.sync(func() {})
	// :empty counts a whitespace-only text node as content
	// (Selectors 4), so span#b (a single space) is not :empty;
	// only the childless p#d is.
	if got, want := logs.String(), "log: b|log: c|log: d|log: 2|log: invalid selector"; got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
