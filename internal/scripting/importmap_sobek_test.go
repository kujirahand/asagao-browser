//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
)

func mustImportMap(t *testing.T, text, base string) *importMap {
	t.Helper()
	b, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseImportMap(text, b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestImportMapResolve(t *testing.T) {
	m := mustImportMap(t, `{"imports":{
		"react": "https://cdn.example.com/react.js",
		"react-dom/": "/vendor/react-dom/",
		"react-dom/client": "./client-exact.js",
		"app/": "/app/",
		"app/ui/": "/ui-bundle/"
	}}`, "https://example.com/dir/page.html")
	cases := []struct{ spec, want string }{
		{"react", "https://cdn.example.com/react.js"},                       // exact
		{"react-dom/server", "https://example.com/vendor/react-dom/server"}, // trailing-slash prefix
		{"react-dom/client", "https://example.com/dir/client-exact.js"},     // exact beats prefix; value resolved against base
		{"app/main.js", "https://example.com/app/main.js"},
		{"app/ui/button.js", "https://example.com/ui-bundle/button.js"}, // longest prefix wins
	}
	for _, c := range cases {
		u, err := m.resolve(c.spec)
		if err != nil {
			t.Errorf("resolve(%q): %v", c.spec, err)
			continue
		}
		if u.String() != c.want {
			t.Errorf("resolve(%q) = %s, want %s", c.spec, u, c.want)
		}
	}
}

func TestImportMapUnmapped(t *testing.T) {
	m := mustImportMap(t, `{"imports":{"a/":"/a/"}}`, "https://example.com/")
	if _, err := m.resolve("lodash"); err == nil || !strings.Contains(err.Error(), `"lodash"`) {
		t.Errorf("err = %v, want one naming lodash", err)
	}
	var none *importMap
	if _, err := none.resolve("react"); err == nil || !strings.Contains(err.Error(), `"react"`) {
		t.Errorf("nil map err = %v, want one naming react", err)
	}
}

func TestDocumentImportMapFirstValidWins(t *testing.T) {
	doc := parseDoc(t, `<script type="importmap">{not json</script>
		<script type="importmap">{"imports":{"x":"/first.js"}}</script>
		<script type="importmap">{"imports":{"x":"/second.js"}}</script>`)
	base, _ := url.Parse("https://example.com/")
	m := documentImportMap(doc, base)
	if m == nil {
		t.Fatal("no import map found")
	}
	u, err := m.resolve("x")
	if err != nil || u.String() != "https://example.com/first.js" {
		t.Errorf("resolve(x) = %v, %v; want the first valid map's /first.js", u, err)
	}
	if documentImportMap(parseDoc(t, `<p>x</p>`), base) != nil {
		t.Error("document without an import map returned one")
	}
}

func TestImportMapNullBlockedAndNonStringSkipped(t *testing.T) {
	m := mustImportMap(t, `{"imports":{
		"react": null,
		"bad": 42,
		"ok": "https://cdn.example.com/ok.js"
	}}`, "https://example.com/dir/page.html")
	if _, err := m.resolve("react"); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("null entry: err = %v, want a blocked error", err)
	}
	if _, err := m.resolve("bad"); err == nil || !strings.Contains(err.Error(), "not in the import map") {
		t.Fatalf("non-string entry: err = %v, want it skipped (not in map)", err)
	}
	u, err := m.resolve("ok")
	if err != nil || u.String() != "https://cdn.example.com/ok.js" {
		t.Fatalf("valid entry after bad ones: u = %v, err = %v", u, err)
	}
}
