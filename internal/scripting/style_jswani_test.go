//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// TestStyleObject drives el.style the way page scripts do: named
// properties, the getPropertyValue family, cssText, and deletion.
func TestStyleObject(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p id="m" style="color: red">x</p>`), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		const el = document.getElementById("m");
		console.log(el.style.color, el.style.display, el.style.length, el.style.cssText);
		el.style.display = "none";
		el.style.backgroundColor = "blue";
		console.log(el.style.display, el.style.getPropertyValue("background-color"), el.getAttribute("style"));
		el.style.setProperty("font-size", "20px");
		console.log(el.style.fontSize, el.style.length, el.style.item(0), el.style.item(2));
		console.log(el.style.removeProperty("color"), el.style.color, el.style.length);
		delete el.style.display;
		console.log(el.style.display, el.getAttribute("style"));
		el.style.cssText = "visibility: hidden";
		console.log(el.style.display, el.style.visibility, el.getAttribute("style"));
		el.style.display = "block";
		console.log(el.getAttribute("style"));
	`}})
	// Serialized declaration blocks end each declaration with a
	// semicolon, per CSSOM (Issue #907, WPT style_attribute_html);
	// these expectations previously recorded the un-suffixed form.
	want := []string{
		"log: red  1 color: red;",
		"log: none blue color: red; display: none; background-color: blue;",
		"log: 20px 4 color background-color",
		"log: red  3",
		"log:  background-color: blue; font-size: 20px;",
		"log:  hidden visibility: hidden",
		"log: visibility: hidden; display: block;",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

// TestClassList drives el.classList and its interplay with the
// class attribute and className.
func TestClassList(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p id="m" class="a b">x</p>`), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		const el = document.getElementById("m");
		console.log(el.classList.length, el.classList.item(0), el.classList.contains("b"), el.classList.contains("z"));
		el.classList.add("open", "x");
		el.classList.add("open");
		console.log(el.getAttribute("class"), el.className);
		console.log(el.classList.toggle("open"), el.getAttribute("class"));
		console.log(el.classList.toggle("open"), el.classList.toggle("b", false), el.getAttribute("class"));
		el.classList.remove("a", "x");
		console.log(el.getAttribute("class"), el.classList.length, String(el.classList));
		el.className = "fresh";
		console.log(el.classList.contains("fresh"), el.classList.length);
	`}})
	want := []string{
		"log: 2 a true false",
		"log: a b open x a b open x",
		"log: false a b x",
		"log: true false a x open",
		"log: open 1 open",
		"log: true 1",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

// TestStyleToggleViaClick is the hamburger-menu pattern end to end:
// a button's click listener flips the menu's display, and the style
// attribute (what the next layout reads) follows.
func TestStyleToggleViaClick(t *testing.T) {
	doc := parseDoc(t, `<button id="b">menu</button><div id="m" style="display:none">links</div>`)
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(doc, u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		const m = document.getElementById("m");
		document.getElementById("b").addEventListener("click", () => {
			m.style.display = m.style.display === "none" ? "block" : "none";
		});
	`}})
	btn := byID(doc, "b")
	menu := byID(doc, "m")
	// The written attribute is the CSSOM serialization, with a
	// trailing semicolon (Issue #907).
	for i, want := range []string{"display: block;", "display: none;"} {
		s.dispatchClick(btn)
		if got := menu.Attr["style"]; got != want {
			t.Errorf("after click %d: style = %q, want %q", i+1, got, want)
		}
	}
}
