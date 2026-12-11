//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

func runComputedScript(t *testing.T, html, script string) []string {
	t.Helper()
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: script}})
	return strings.Split(logs.String(), "|")
}

func expectLogs(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("logs:\n got  %q\n want %q", got, want)
	}
}

func TestGetComputedStyleSheetAndInline(t *testing.T) {
	got := runComputedScript(t, `<style>#m { display: block; color: rgb(1, 2, 3); }</style>
<div id="m"></div><div id="f" style="font-size: 20px"></div><div id="p"></div><span id="s"></span><h1 id="h">x</h1>
<div id="w" style="width: 120px"></div>`, `
		const g = (id) => getComputedStyle(document.getElementById(id));
		const m = g("m");
		console.log(m.display, m.getPropertyValue("color"), m.color);
		console.log(g("f").fontSize, g("f").getPropertyValue("font-size"));
		console.log(g("p").display, g("s").display, g("h").fontSize);
		console.log(g("w").width, g("p").width);
	`)
	expectLogs(t, got, []string{
		"log: block rgb(1, 2, 3) rgb(1, 2, 3)",
		"log: 20px 20px",
		"log: block inline 32px",
		"log: 120px auto",
	})
}

func TestGetComputedStyleUnknownAndEnumeration(t *testing.T) {
	got := runComputedScript(t, `<div id="m"></div>`, `
		const cs = getComputedStyle(document.getElementById("m"));
		console.log(JSON.stringify(cs.getPropertyValue("opacity")), JSON.stringify(cs.getPropertyValue("nope")), JSON.stringify(cs.opacity));
		console.log(cs.item(0), cs.item(cs.length - 1) !== "", JSON.stringify(cs.item(cs.length)));
		console.log(cs[0] === cs.item(0), cs.getPropertyValue(cs.item(0)) === cs[cs.item(0)]);
		let n = 0; for (const name of cs) { n++; }
		const keys = Object.keys(cs);
		console.log(n === cs.length, keys.filter((k) => /^\d+$/.test(k)).length === cs.length, keys.includes("display"));
		console.log(cs.display === cs.getPropertyValue("display"), cs.backgroundColor === cs.getPropertyValue("background-color"));
		console.log(cs.backgroundColor, JSON.stringify(cs.cssText), cs.getPropertyPriority("display") === "", cs.parentRule);
		cs.display = "none"; cs.setProperty("display", "none"); cs.removeProperty("display");
		console.log(cs.display);
	`)
	expectLogs(t, got, []string{
		`log: "" "" undefined`,
		"log: display true \"\"",
		"log: true true",
		"log: true true true",
		"log: true true",
		`log: rgba(0, 0, 0, 0) "" true null`,
		"log: block",
	})
}

func TestGetComputedStyleErrorsAndPseudo(t *testing.T) {
	got := runComputedScript(t, `<div id="m" style="color: red"></div>`, `
		for (const v of [null, "x", document, undefined]) {
			try { getComputedStyle(v); console.log("no throw"); } catch (e) { console.log(e.name); }
		}
		const el = document.getElementById("m");
		console.log(getComputedStyle(el, "::before").color, getComputedStyle(el, null).color);
	`)
	expectLogs(t, got, []string{
		"log: TypeError", "log: TypeError", "log: TypeError", "log: TypeError",
		"log: rgb(255, 0, 0) rgb(255, 0, 0)",
	})
}

func TestGetComputedStyleReflectsChanges(t *testing.T) {
	got := runComputedScript(t, `<style>.a { color: red } .b { color: blue }</style><div id="m" class="a"></div>`, `
		const el = document.getElementById("m");
		const cs = getComputedStyle(el);
		console.log(cs.display, cs.color);
		el.style.display = "none";
		console.log(getComputedStyle(el).display, cs.display);
		el.className = "b";
		console.log(getComputedStyle(el).color, cs.color);
	`)
	expectLogs(t, got, []string{
		"log: block rgb(255, 0, 0)",
		"log: none none",
		"log: rgb(0, 0, 255) rgb(0, 0, 255)",
	})
}

func TestGetComputedStyleShorthands(t *testing.T) {
	got := runComputedScript(t, `<div id="m" style="margin: 0 auto; padding: 8px; border: 2px solid rgb(0, 128, 0); line-height: 1.5; font-size: 16px"></div>`, `
		const cs = getComputedStyle(document.getElementById("m"));
		console.log(cs.margin, cs.marginLeft, cs.padding, cs.borderTopWidth, cs.borderStyle, cs.borderColor, cs.lineHeight);
	`)
	expectLogs(t, got, []string{
		"log: 0px auto auto 8px 2px solid rgb(0, 128, 0) 24px",
	})
}

func TestGetComputedStyleDetachedAndRemoved(t *testing.T) {
	got := runComputedScript(t, `<div id="m"></div>`, `
		const d = document.createElement("div");
		const dc = getComputedStyle(d);
		console.log(dc.display, dc.color);
		const el = document.getElementById("m");
		const before = getComputedStyle(el);
		console.log(before.display);
		el.remove();
		console.log(before.display, getComputedStyle(el).display);
	`)
	expectLogs(t, got, []string{
		"log: inline rgb(0, 0, 0)",
		"log: block",
		"log: inline inline",
	})
}

func TestGetComputedStyleNonExtensibleAndFrozen(t *testing.T) {
	got := runComputedScript(t, `<div id="m"></div>`, `
		const cs = getComputedStyle(document.getElementById("m"));
		Object.preventExtensions(cs);
		console.log(Object.keys(cs).length > 0, cs.display);
		Object.freeze(cs);
		console.log(Object.keys(cs).includes("display"), cs.display);
		(() => { "use strict"; cs.display = "none"; console.log("strict write:", cs.display); })();
	`)
	expectLogs(t, got, []string{
		"log: true block",
		"log: true block",
		"log: strict write: block",
	})
}

func TestGetComputedStyleChecked(t *testing.T) {
	got := runComputedScript(t, `<style>input { color: rgb(1, 1, 1) } input:checked { color: rgb(2, 2, 2) }</style><input type="checkbox" id="c">`, `
		const el = document.getElementById("c");
		console.log(getComputedStyle(el).color);
		el.checked = true;
		console.log(getComputedStyle(el).color);
	`)
	expectLogs(t, got, []string{
		"log: rgb(1, 1, 1)",
		"log: rgb(2, 2, 2)",
	})
}

func TestGetComputedStyleDynamicStyleElement(t *testing.T) {
	got := runComputedScript(t, `<div id="m"></div>`, `
		const el = document.getElementById("m");
		console.log(getComputedStyle(el).color);
		const st = document.createElement("style");
		st.textContent = "#m { color: rgb(9, 8, 7) }";
		document.head.appendChild(st);
		console.log(getComputedStyle(el).color);
	`)
	expectLogs(t, got, []string{
		"log: rgb(0, 0, 0)",
		"log: rgb(9, 8, 7)",
	})
}
