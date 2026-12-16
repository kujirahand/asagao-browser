package css

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
	"strings"
	"testing"
)

func TestWarnings(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>@charset "utf-8"; @media print { p { nope: 1 } } @import "x"; .no { font-style: italic; display: inline-grid } p { font-style: italic }</style><p style="font-style: italic">a</p><table><tr><td align="right">b</td></tr></table>`))
	if err != nil {
		t.Fatal(err)
	}
	w := new(warn.Collector)
	sheets, err := ResolveSheets(doc, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	ComputeStylesOpts(doc, sheets, w, ComputeOptions{Media: DefaultMedia()})
	got := w.Sorted()
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Kind+":"+v.Key] = v.Count
	}
	// @media print now matches the print environment, so its inner rule
	// is parsed and the unknown property inside it is reported instead of
	// the at-rule itself. @import is supported now, so it no longer
	// produces a css-at-rule warning either (the missing file is skipped).
	// display: inline-grid is accepted by the cascade (normalizeDisplay),
	// so the validator no longer warns about it (Issue #473).
	for k, n := range map[string]int{"css-property:nope": 1, "html-attribute:td[align]": 1} {
		if counts[k] != n {
			t.Errorf("%s: %+v", k, got)
		}
	}
	if len(got) != 2 {
		t.Fatalf("unexpected warnings: %+v", got)
	}
}
func TestSupportedSamples(t *testing.T) {
	for prop, check := range supported {
		sample := "1px"
		switch {
		case prop == "content":
			sample = `"generated text"`
		case prop == "display":
			sample = "block"
		case prop == "box-shadow":
			sample = "1px 2px"
		case prop == "grid-template-columns":
			sample = "repeat(auto-fill, minmax(280px, 1fr))"
		case prop == "clip":
			sample = "rect(0, 0, 0, 0)"
		case prop == "clip-path":
			sample = "inset(50%)"
		case prop == "visibility":
			sample = "hidden"
		case strings.HasPrefix(prop, "overflow"):
			sample = "hidden"
		case prop == "opacity":
			sample = "0"
		case prop == "box-sizing":
			sample = "border-box"
		case prop == "float" || prop == "clear":
			sample = "left"
		case prop == "position":
			sample = "absolute"
		case prop == "z-index":
			sample = "1"
		case prop == "font-weight":
			sample = "bold"
		case prop == "font-style":
			sample = "italic"
		case prop == "font-family":
			sample = "serif"
		case prop == "font":
			sample = "12px serif"
		case prop == "user-select":
			sample = "none"
		case prop == "text-align":
			sample = "left"
		case prop == "transform":
			sample = "translate(1px, 2px)"
		case strings.HasPrefix(prop, "text-decoration"):
			sample = "underline"
		case prop == "background-image":
			sample = "none"
		case prop == "background-repeat":
			sample = "repeat"
		case prop == "background-position":
			sample = "center"
		case prop == "fill" || prop == "stroke":
			sample = "none"
		case prop == "stroke-linecap" || prop == "stroke-linejoin":
			sample = "round"
		case prop == "fill-opacity" || prop == "stroke-opacity":
			sample = "0.5"
		case prop == "object-fit":
			sample = "contain"
		case prop == "object-position":
			sample = "center"
		case prop == "background-size":
			sample = "auto"
		case prop == "background-clip":
			sample = "border-box"
		case prop == "background-origin":
			sample = "padding-box"
		case strings.HasSuffix(prop, "mask-image"):
			sample = "none"
		case strings.HasSuffix(prop, "mask-repeat"):
			sample = "no-repeat"
		case strings.HasSuffix(prop, "mask-position"):
			sample = "center"
		case strings.HasSuffix(prop, "mask-size"):
			sample = "auto"
		case prop == "mask":
			sample = "none"
		case strings.Contains(prop, "color") || prop == "background":
			sample = "red"
		case prop == "list-style" || prop == "list-style-type":
			sample = "disc"
		case prop == "list-style-position":
			sample = "inside"
		case prop == "list-style-image":
			sample = "none"
		case strings.HasSuffix(prop, "style"):
			sample = "solid"
		case prop == "page-break-inside" || prop == "break-inside":
			sample = "avoid"
		case prop == "flex-direction":
			sample = "row"
		case prop == "grid-auto-flow":
			sample = "column"
		case prop == "flex-wrap":
			sample = "nowrap"
		case prop == "justify-content":
			sample = "center"
		case prop == "align-items":
			sample = "stretch"
		case prop == "align-self":
			sample = "auto"
		case prop == "flex-grow" || prop == "flex-shrink" || prop == "flex":
			sample = "1"
		case prop == "grid-template":
			sample = `"icon label" / min-content 1fr`
		case prop == "grid-template-areas":
			sample = `"icon label"`
		case prop == "grid-area":
			sample = "label"
		case prop == "grid-column":
			sample = "span 2"
		case prop == "grid-row":
			sample = "2"
		case prop == "flex-basis":
			sample = "auto"
		case prop == "aspect-ratio":
			sample = "16 / 9"
		case prop == "container-type":
			sample = "inline-size"
		case prop == "container-name":
			sample = "sidebar"
		case prop == "container":
			sample = "sidebar / inline-size"
		case prop == "contain":
			sample = "size"
		case prop == "appearance":
			sample = "none"
		case prop == "page":
			sample = "chapter"
		case strings.HasPrefix(prop, "break-") || strings.HasPrefix(prop, "page-break-"):
			sample = "always"
		}
		if !check(sample) {
			t.Errorf("%s rejects %s", prop, sample)
		}
	}
	w := new(warn.Collector)
	parseSheetW(uaSheet, w)
	parseSheetW("p { color: red; margin: 1em; display: block }", w)
	if got := w.Sorted(); len(got) > 0 {
		t.Fatalf("%+v", got)
	}
}

func TestOverflowNotWarned(t *testing.T) {
	for _, d := range []decl{{prop: "overflow", val: "hidden"}, {prop: "overflow", val: "hidden auto"}, {prop: "overflow-x", val: "auto"}, {prop: "overflow-y", val: "scroll"}} {
		w := &warn.Collector{}
		checkDecl(d, w)
		if got := w.Sorted(); len(got) != 0 {
			t.Errorf("%s: %s warned: %v", d.prop, d.val, got)
		}
	}
	for _, d := range []decl{{prop: "overflow", val: "bogus"}, {prop: "overflow", val: "hidden auto scroll"}, {prop: "overflow-x", val: "bogus"}, {prop: "overflow-y", val: "bogus"}} {
		w := &warn.Collector{}
		checkDecl(d, w)
		if len(w.Sorted()) != 1 {
			t.Errorf("%s: %s not warned", d.prop, d.val)
		}
	}
}
