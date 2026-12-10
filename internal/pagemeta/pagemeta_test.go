package pagemeta

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func parse(t *testing.T, src string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func extract(t *testing.T, src string, opt Options) *Meta {
	t.Helper()
	return Extract(parse(t, src), opt)
}

func TestExtractMeta(t *testing.T) {
	base, _ := url.Parse("https://example.com/dir/page")
	resolve := func(ref string) string {
		u, err := base.Parse(ref)
		if err != nil {
			return ref
		}
		return u.String()
	}
	cases := []struct {
		name  string
		html  string
		opt   Options
		check func(t *testing.T, m *Meta)
	}{
		{"openGraph arrays", `<meta property="og:title" content="T"><meta property="og:image" content="a.png"><meta property="og:image" content="b.png">`, Options{},
			func(t *testing.T, m *Meta) {
				want := map[string][]string{"og:title": {"T"}, "og:image": {"a.png", "b.png"}}
				if !reflect.DeepEqual(m.OpenGraph, want) {
					t.Errorf("openGraph = %v", m.OpenGraph)
				}
				if len(m.Meta) != 0 {
					t.Errorf("meta = %v, want empty", m.Meta)
				}
			}},
		{"twitter by name and property", `<meta name="twitter:card" content="summary"><meta property="twitter:site" content="@x">`, Options{},
			func(t *testing.T, m *Meta) {
				want := map[string][]string{"twitter:card": {"summary"}, "twitter:site": {"@x"}}
				if !reflect.DeepEqual(m.Twitter, want) {
					t.Errorf("twitter = %v", m.Twitter)
				}
			}},
		{"robots and viewport go to meta", `<meta name="robots" content="noindex"><meta name="viewport" content="width=device-width">`, Options{},
			func(t *testing.T, m *Meta) {
				want := map[string][]string{"robots": {"noindex"}, "viewport": {"width=device-width"}}
				if !reflect.DeepEqual(m.Meta, want) {
					t.Errorf("meta = %v", m.Meta)
				}
			}},
		{"keywords split and trimmed", `<meta name="keywords" content="a, b ,c">`, Options{},
			func(t *testing.T, m *Meta) {
				if !reflect.DeepEqual(m.Keywords, []string{"a", "b", "c"}) {
					t.Errorf("keywords = %v", m.Keywords)
				}
			}},
		{"description and author first wins", `<meta name="description" content="first"><meta name="description" content="second"><meta name="author" content="A"><meta name="author" content="B">`, Options{},
			func(t *testing.T, m *Meta) {
				if m.Description != "first" || m.Author != "A" {
					t.Errorf("description/author = %q/%q", m.Description, m.Author)
				}
				if got := m.Meta["description"]; len(got) != 2 {
					t.Errorf("meta[description] = %v, want both values", got)
				}
			}},
		{"relative canonical resolved and in links", `<link rel="canonical" href="/c/x">`, Options{Resolve: resolve},
			func(t *testing.T, m *Meta) {
				if m.Canonical != "https://example.com/c/x" {
					t.Errorf("canonical = %q", m.Canonical)
				}
				if len(m.Links) != 1 || m.Links[0].Href != "https://example.com/c/x" || m.Links[0].Rel != "canonical" {
					t.Errorf("links = %+v", m.Links)
				}
			}},
		{"stylesheet is not a link", `<link rel="stylesheet" href="s.css"><link rel="alternate stylesheet" href="t.css"><link rel="icon" href="i.png">`, Options{},
			func(t *testing.T, m *Meta) {
				if len(m.Links) != 1 || m.Links[0].Rel != "icon" {
					t.Errorf("links = %+v", m.Links)
				}
			}},
		{"json-ld valid kept raw", `<script type="application/ld+json">{"@type":"Thing","n":1}</script>`, Options{},
			func(t *testing.T, m *Meta) {
				if len(m.JSONLd) != 1 || string(m.JSONLd[0]) != `{"@type":"Thing","n":1}` {
					t.Errorf("jsonLd = %s", m.JSONLd)
				}
				if len(m.JSONLdErrors) != 0 {
					t.Errorf("errors = %v", m.JSONLdErrors)
				}
			}},
		{"json-ld broken", `<script type="application/ld+json">{"a":</script>`, Options{},
			func(t *testing.T, m *Meta) {
				if len(m.JSONLd) != 0 {
					t.Errorf("jsonLd = %s", m.JSONLd)
				}
				if len(m.JSONLdErrors) != 1 || m.JSONLdErrors[0].Error == "" || m.JSONLdErrors[0].Raw != `{"a":` {
					t.Errorf("errors = %+v", m.JSONLdErrors)
				}
			}},
		{"json-ld with BOM", "<script type=\"application/ld+json\">\uFEFF{\"a\":1}</script>", Options{},
			func(t *testing.T, m *Meta) {
				if len(m.JSONLd) != 1 || string(m.JSONLd[0]) != `{"a":1}` || len(m.JSONLdErrors) != 0 {
					t.Errorf("jsonLd = %s, errors = %+v", m.JSONLd, m.JSONLdErrors)
				}
			}},
		{"json-ld type with charset", `<script type="application/ld+json; charset=utf-8">{"a":1}</script>`, Options{},
			func(t *testing.T, m *Meta) {
				if len(m.JSONLd) != 1 {
					t.Errorf("jsonLd = %s", m.JSONLd)
				}
			}},
		{"other script types ignored", `<script type="text/javascript">var a = {;</script><script>x</script>`, Options{},
			func(t *testing.T, m *Meta) {
				if len(m.JSONLd) != 0 || len(m.JSONLdErrors) != 0 {
					t.Errorf("jsonLd = %s, errors = %+v", m.JSONLd, m.JSONLdErrors)
				}
			}},
		{"title whitespace and lang", `<title>
  Hello   World
 </title>`, Options{URL: "https://example.com/"},
			func(t *testing.T, m *Meta) {
				if m.Title != "Hello World" {
					t.Errorf("title = %q", m.Title)
				}
				if m.URL != "https://example.com/" {
					t.Errorf("url = %q", m.URL)
				}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.check(t, extract(t, "<!DOCTYPE html><html><head>"+c.html+"</head><body></body></html>", c.opt))
		})
	}
}

func TestExtractLang(t *testing.T) {
	m := extract(t, `<html lang=" ja-JP "><head><title>x</title></head><body></body></html>`, Options{})
	if m.Lang != "ja-JP" {
		t.Errorf("lang = %q", m.Lang)
	}
}

func TestExtractScriptsInTree(t *testing.T) {
	doc := parse(t, `<html><head></head><body></body></html>`)
	root := dom.RootOf(doc.Body)
	script := &dom.Node{Tag: "script", Attr: map[string]string{"type": "application/ld+json"}, Parent: root}
	script.Children = []*dom.Node{{Text: `{"a":1}`, Parent: script}}
	root.Children = append(root.Children, script)

	if m := Extract(doc, Options{ScriptsInTree: true}); len(m.JSONLd) != 1 || string(m.JSONLd[0]) != `{"a":1}` {
		t.Errorf("ScriptsInTree=true: jsonLd = %s", m.JSONLd)
	}
	// With ScriptsInTree=false the tree script is ignored (doc.Scripts is empty).
	if m := Extract(doc, Options{}); len(m.JSONLd) != 0 {
		t.Errorf("ScriptsInTree=false: jsonLd = %s", m.JSONLd)
	}
}

func TestExtractEmptyIsNotNull(t *testing.T) {
	for name, doc := range map[string]*dom.Document{
		"empty html": parse(t, ``),
		"nil":        nil,
	} {
		b, err := json.Marshal(Extract(doc, Options{}))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "null") {
			t.Errorf("%s: JSON contains null: %s", name, b)
		}
	}
}

func TestExtractEmptyFirstValueWins(t *testing.T) {
	doc := parse(t, `<html><head>`+
		`<meta name="description" content=""><meta name="description" content="second">`+
		`<meta name="author" content=""><meta name="author" content="second">`+
		`<link rel="canonical"><link rel="canonical" href="https://example.com/second">`+
		`</head><body>x</body></html>`)
	m := Extract(doc, Options{})
	if m.Description != "" {
		t.Errorf("description = %q, want the empty first value", m.Description)
	}
	if m.Author != "" {
		t.Errorf("author = %q, want the empty first value", m.Author)
	}
	if m.Canonical != "" {
		t.Errorf("canonical = %q, want the empty first value", m.Canonical)
	}
	// The meta map still keeps every value in document order.
	if got := m.Meta["description"]; len(got) != 2 || got[0] != "" || got[1] != "second" {
		t.Errorf("meta[description] = %q", got)
	}
}

func TestExtractSingleMetaKey(t *testing.T) {
	// A <meta> with several key attributes registers under the first
	// non-empty one only (name before property before itemprop).
	doc := parse(t, `<html><head>`+
		`<meta name="description" property="og:description" content="x">`+
		`<meta name="author" itemprop="author" content="a">`+
		`</head><body>x</body></html>`)
	m := Extract(doc, Options{})
	if len(m.OpenGraph) != 0 {
		t.Errorf("openGraph = %v, want empty (name wins over property)", m.OpenGraph)
	}
	if m.Description != "x" {
		t.Errorf("description = %q", m.Description)
	}
	if got := m.Meta["author"]; len(got) != 1 {
		t.Errorf("meta[author] = %q, want exactly one entry", got)
	}
}

func TestExtractTitleSkipsSVG(t *testing.T) {
	doc := parse(t, `<html><head></head><body><svg><title>SVG title</title></svg><p>x</p></body></html>`)
	if m := Extract(doc, Options{}); m.Title != "" {
		t.Errorf("title = %q, want empty (an SVG title is not the page title)", m.Title)
	}
}

func TestExtractLinkWithoutHrefNotListed(t *testing.T) {
	doc := parse(t, `<html><head><link rel="icon"><link rel="canonical" href="https://example.com/x"></head><body>x</body></html>`)
	m := Extract(doc, Options{})
	if len(m.Links) != 1 || m.Links[0].Rel != "canonical" {
		t.Errorf("links = %+v, want only the canonical link", m.Links)
	}
	if m.Canonical != "https://example.com/x" {
		t.Errorf("canonical = %q", m.Canonical)
	}
}
