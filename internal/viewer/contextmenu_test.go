//go:build browser

package viewer

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"

	"gioui.org/gesture"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// ctxNode appends a new element to parent (nil for a root).
func ctxNode(parent *dom.Node, tag string, attrs ...string) *dom.Node {
	n := &dom.Node{Tag: tag, Attr: map[string]string{}, Parent: parent}
	for i := 0; i+1 < len(attrs); i += 2 {
		n.Attr[attrs[i]] = attrs[i+1]
	}
	if parent != nil {
		parent.Children = append(parent.Children, n)
	}
	return n
}

func ctxKinds(items []*ctxItem) []ctxKind {
	var out []ctxKind
	for _, it := range items {
		out = append(out, it.kind)
	}
	return out
}

func TestCSSSelectorForNodeIDAndClass(t *testing.T) {
	html := ctxNode(nil, "html")
	body := ctxNode(html, "body")
	div := ctxNode(body, "div", "id", "main", "class", "a  b")
	p := ctxNode(div, "p", "class", "lead")
	if got, want := cssSelectorForNode(p), "html > body > div#main.a.b > p.lead"; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
}

func TestCSSSelectorForNodeNthOfType(t *testing.T) {
	html := ctxNode(nil, "html")
	ul := ctxNode(html, "ul")
	ctxNode(ul, "li")
	second := ctxNode(ul, "li", "class", "x")
	ctxNode(ul, "li")
	only := ctxNode(html, "p")
	if got, want := cssSelectorForNode(second), "html > ul > li.x:nth-of-type(2)"; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
	// A tag with no same-tag sibling gets no :nth-of-type, and other
	// tags in between do not count.
	if got, want := cssSelectorForNode(only), "html > p"; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
	// Exactly two same-tag siblings is enough for :nth-of-type.
	div := ctxNode(html, "div")
	ctxNode(div, "span")
	secondSpan := ctxNode(div, "span")
	if got, want := cssSelectorForNode(secondSpan), "html > div > span:nth-of-type(2)"; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
}

func TestCSSSelectorForNodeTextAndNil(t *testing.T) {
	html := ctxNode(nil, "html")
	p := ctxNode(html, "p")
	text := &dom.Node{Text: "hello", Parent: p}
	p.Children = append(p.Children, text)
	if got, want := cssSelectorForNode(text), "html > p"; got != want {
		t.Errorf("text node selector = %q, want %q", got, want)
	}
	if got := cssSelectorForNode(nil); got != "" {
		t.Errorf("nil selector = %q, want empty", got)
	}
}

func TestCSSSelectorEscapesIdentifiers(t *testing.T) {
	html := ctxNode(nil, "html")
	body := ctxNode(html, "body")
	div := ctxNode(body, "div", "id", "a:b", "class", "x.y 1st")
	if got, want := cssSelectorForNode(div), `html > body > div#a\:b.x\.y.\31 st`; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
	for in, want := range map[string]string{
		"plain-1_x": "plain-1_x",
		"-":         "\\-",
		"-9lives":   "-\\39 lives",
		"日本語":       "日本語",
	} {
		if got := cssEscapeIdent(in); got != want {
			t.Errorf("cssEscapeIdent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContextMenuTarget(t *testing.T) {
	body := ctxNode(nil, "body")
	doc := &giobackend.Document{DOM: &dom.Document{Body: body}}
	if got := contextMenuTarget(nil, doc); got != body {
		t.Errorf("margin target = %v, want body", got)
	}
	el := ctxNode(body, "p")
	box := &giobackend.ElementBox{Node: el}
	if got := contextMenuTarget(box, doc); got != el {
		t.Errorf("element target = %v, want the element", got)
	}
	if got := contextMenuTarget(nil, nil); got != nil {
		t.Errorf("no document target = %v, want nil", got)
	}
}

func TestBuildContextItems(t *testing.T) {
	cases := []struct {
		name   string
		isLink bool
		copy   string
		want   []ctxKind
	}{
		{"link", true, "https://example.com/", []ctxKind{ctxCopy, ctxOpenNewTab, ctxViewSource, ctxShowInfo}},
		{"not a link", false, "https://example.com/", []ctxKind{ctxCopy, ctxViewSource, ctxShowInfo}},
		{"nothing to copy", false, "", []ctxKind{ctxViewSource, ctxShowInfo}},
	}
	for _, c := range cases {
		items := buildContextItems(c.isLink, c.copy)
		if got := ctxKinds(items); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: kinds = %v, want %v", c.name, got, c.want)
		}
		for _, it := range items {
			if it.label == "" || it.click == nil {
				t.Errorf("%s: item %d has no label or click", c.name, it.kind)
			}
		}
	}
}

func TestChooseCopyTextPriority(t *testing.T) {
	if got := chooseCopyText("sel", "https://l/", "https://p/"); got != "sel" {
		t.Errorf("selection should win, got %q", got)
	}
	if got := chooseCopyText("", "https://l/", "https://p/"); got != "https://l/" {
		t.Errorf("link should win over the page URL, got %q", got)
	}
	if got := chooseCopyText("", "", "https://p/"); got != "https://p/" {
		t.Errorf("page URL is the fallback, got %q", got)
	}
}

func TestNearestLinkHref(t *testing.T) {
	html := ctxNode(nil, "html")
	a := ctxNode(html, "a", "href", " /next#top ")
	span := ctxNode(a, "span")
	bare := ctxNode(html, "a", "name", "anchor")
	if href, ok := nearestLinkHref(span); !ok || href != "/next#top" {
		t.Errorf("href = %q, %v", href, ok)
	}
	if _, ok := nearestLinkHref(bare); ok {
		t.Error("an <a> without href is not a link")
	}
	if _, ok := nearestLinkHref(nil); ok {
		t.Error("nil node is not a link")
	}
	if got := linkURLString("https://e/x", "top"); got != "https://e/x#top" {
		t.Errorf("linkURLString = %q", got)
	}
	if got := linkURLString("https://e/x", ""); got != "https://e/x" {
		t.Errorf("linkURLString without fragment = %q", got)
	}
}

func TestBuildContextInfo(t *testing.T) {
	logs := new(consoleLog)
	logs.add("log", "hello")
	for i := 1; i <= 7; i++ {
		logs.add("error", fmt.Sprintf("boom %d", i))
	}
	logs.add("warn", "careful")
	html := ctxNode(nil, "html")
	h1 := ctxNode(html, "h1", "id", "top")
	page := loadedPage{loc: "https://example.com/a", consoleLogs: logs}

	info := buildContextInfo(page, h1, "https://example.com/b")
	if info.Title != "https://example.com/a" || info.URL != "https://example.com/a" {
		t.Errorf("title/url = %q / %q", info.Title, info.URL)
	}
	if info.Selector != "html > h1#top" || info.Tag != "h1" || info.Link != "https://example.com/b" {
		t.Errorf("selector/tag/link = %q / %q / %q", info.Selector, info.Tag, info.Link)
	}
	if info.Errors != 7 || info.Warnings != 1 {
		t.Errorf("counts = %d errors, %d warnings", info.Errors, info.Warnings)
	}
	if len(info.Recent) != contextRecentMax {
		t.Fatalf("recent = %v, want %d entries", info.Recent, contextRecentMax)
	}
	if !strings.HasSuffix(info.Recent[0], "boom 4") || !strings.HasSuffix(info.Recent[contextRecentMax-1], "careful") {
		t.Errorf("recent entries are not the latest, oldest first: %v", info.Recent)
	}
}

func TestBuildContextInfoNoErrors(t *testing.T) {
	// A page without a log, a log without issues, and a page margin
	// (no element) all give empty error data and an empty selector.
	for _, logs := range []*consoleLog{nil, new(consoleLog)} {
		info := buildContextInfo(loadedPage{loc: "/tmp/a.html", consoleLogs: logs}, nil, "")
		if info.Errors != 0 || info.Warnings != 0 || len(info.Recent) != 0 {
			t.Errorf("issues = %+v", info)
		}
		if info.Selector != "" || info.Tag != "" || info.Link != "" {
			t.Errorf("element data = %+v", info)
		}
		rows := info.rows()
		last := rows[len(rows)-1]
		if last.label != uiText.InfoErrors || len(last.values) != 1 || last.values[0].text != uiText.InfoNone {
			t.Errorf("errors row = %+v, want the none marker", last)
		}
	}
}

func TestContextInfoRowsListRecent(t *testing.T) {
	info := contextInfo{Title: "T", URL: "U", Errors: 1, Warnings: 0, Recent: []string{"error x"}}
	rows := info.rows()
	last := rows[len(rows)-1]
	if len(last.values) != 2 || last.values[1].text != "error x" {
		t.Errorf("errors row = %+v", last)
	}
}

func TestContextInfoRowsValuesAreCopyable(t *testing.T) {
	// Every value in the info panel must carry its own click handler,
	// so clicking it can copy it (Issue #784 follow-up). Handlers must
	// be distinct objects: sharing one would copy the wrong value.
	info := contextInfo{Title: "T", URL: "https://example.com/", Selector: "html > a", Tag: "a", Link: "https://l/"}
	seen := map[*gesture.Click]string{}
	n := 0
	for _, r := range info.rows() {
		for _, v := range r.values {
			if v.click == nil {
				t.Errorf("row %s value %q has no click handler", r.label, v.text)
				continue
			}
			if prev, dup := seen[v.click]; dup {
				t.Errorf("values %q and %q share one click handler", prev, v.text)
			}
			seen[v.click] = v.text
			n++
		}
	}
	if n == 0 {
		t.Fatal("no values in rows")
	}
}

func TestClampMenuOrigin(t *testing.T) {
	win := image.Pt(800, 600)
	cases := []struct {
		name       string
		x, y, w, h int
		want       image.Point
	}{
		{"fits", 100, 100, 200, 120, image.Pt(100, 100)},
		{"flips left", 700, 100, 200, 120, image.Pt(500, 100)},
		{"flips up", 100, 550, 200, 120, image.Pt(100, 430)},
		{"flips both", 790, 590, 200, 120, image.Pt(590, 470)},
		{"clamps when flipping leaves the window", 50, 50, 900, 700, image.Pt(0, 0)},
		{"negative anchor", -5, -5, 200, 120, image.Pt(0, 0)},
	}
	for _, c := range cases {
		if got := clampMenuOrigin(c.x, c.y, c.w, c.h, win); got != c.want {
			t.Errorf("%s: origin = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPlaceInfoPanel(t *testing.T) {
	win := image.Pt(800, 600)
	if got := placeInfoPanel(100, 100, 400, 300, win); got != image.Pt(100, 100) {
		t.Errorf("fits at the anchor, got %v", got)
	}
	if got := placeInfoPanel(600, 100, 400, 300, win); got != image.Pt(200, 150) {
		t.Errorf("should center when it does not fit, got %v", got)
	}
}

func TestContextMenuStateClose(t *testing.T) {
	st := &browserState{}
	st.ctxMenu = contextMenuState{open: true, info: true, copyText: "x"}
	if !st.contextMenuActive() {
		t.Fatal("menu should be active")
	}
	st.closeContextMenu()
	if st.contextMenuActive() || st.ctxMenu.copyText != "" {
		t.Errorf("menu not reset: %+v", st.ctxMenu)
	}
}
