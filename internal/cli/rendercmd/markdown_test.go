package rendercmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveFormatMarkdown(t *testing.T) {
	for _, tc := range []struct{ format, output, want string }{
		{"markdown", "", "markdown"},
		{"md", "", "markdown"},
		{"", "out.md", "markdown"},
		{"", "out.markdown", "markdown"},
		{"", "out.json", "json"}, // .json keeps meaning the item dump
	} {
		got, err := resolveFormat(tc.format, tc.output)
		if err != nil {
			t.Fatalf("resolveFormat(%q, %q): %v", tc.format, tc.output, err)
		}
		if got != tc.want {
			t.Errorf("resolveFormat(%q, %q) = %q, want %q", tc.format, tc.output, got, tc.want)
		}
	}
}

func TestDefaultOutputMarkdown(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"page.html", "page.md"},
		{"README.md", "README.page.md"}, // never overwrite the input
		{"docs/guide.markdown", "docs/guide.md"},
		{"https://example.com/a/b.html", "b.md"},
		{"README.MD", "README.page.md"}, // case-insensitive filesystems
		{"guide.Md", "guide.page.md"},
	} {
		if got := defaultOutput(tc.input, "markdown"); got != tc.want {
			t.Errorf("defaultOutput(%q, markdown) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestNewResolverWithOrigins(t *testing.T) {
	page, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, `<html><head><title>t</title></head><body>x</body></html>`)
	origins := map[string]string{"img_0.png": "https://cdn.example.com/x.png"}
	r := newResolverWithOrigins(doc, page, origins)
	if got := r("img_0.png"); got != "https://cdn.example.com/x.png" {
		t.Errorf("localized name = %q, want the origin URL", got)
	}
	if got := r("a.html"); got != "https://example.com/dir/a.html" {
		t.Errorf("relative = %q", got)
	}
	if got := newResolverWithOrigins(doc, page, nil)("a.html"); got != "https://example.com/dir/a.html" {
		t.Errorf("nil origins relative = %q", got)
	}
}

func TestRunMarkdownFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	html := `<!doctype html><html><head><title>Doc</title></head><body>` +
		`<h1>Heading</h1><p>See <a href="next.html">next</a>.</p>` +
		`<ul><li>one</li><li>two</li></ul>` +
		`<p><img src="pic.png" alt="pic"></p></body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "markdown", "-o", "-", path}, &out, &errb); err != nil {
		t.Fatalf("run: %v (%s)", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{"# Heading", "[next](next.html)", "- one", "- two", "![pic](pic.png)"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown output lacks %q:\n%s", want, got)
		}
	}
	// The md alias and a default output name work too.
	out.Reset()
	if err := run([]string{"-format", "md", path}, &out, &errb); err != nil {
		t.Fatalf("run md alias: %v (%s)", err, errb.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, "page.md"))
	if err != nil {
		t.Fatalf("default output page.md: %v", err)
	}
	if !strings.Contains(string(b), "# Heading") {
		t.Errorf("page.md lacks the heading:\n%s", b)
	}
}

// TestRunMarkdownFromURL runs the full pipeline for a URL input: the
// loader localizes the image, and the Markdown must still show the
// original URL (via netload's Origins), with relative links resolved.
func TestRunMarkdownFromURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><body><h1>Remote</h1>`+
			`<p><a href="next.html">next</a></p><p><img src="/pic.png" alt="p"></p></body></html>`)
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "markdown", "-o", "-", srv.URL + "/page"}, &out, &errb); err != nil {
		t.Fatalf("run: %v (%s)", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{"# Remote", "[next](" + srv.URL + "/next.html)", "![p](" + srv.URL + "/pic.png)"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown output lacks %q: %s", want, got)
		}
	}
}

// TestRunMarkdownByOutputExt checks that -o with a .md extension
// selects the markdown format without an explicit -format.
func TestRunMarkdownByOutputExt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	if err := os.WriteFile(path, []byte(`<html><body><h1>ByExt</h1></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "out.md")
	var out, errb bytes.Buffer
	if err := run([]string{"-o", outPath, path}, &out, &errb); err != nil {
		t.Fatalf("run: %v (%s)", err, errb.String())
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "# ByExt") {
		t.Errorf("out.md = %q, want markdown", b)
	}
}

// TestRunMarkdownInput checks a Markdown input: the loader converts
// it to HTML first, so -format markdown round-trips the structure.
func TestRunMarkdownInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("# Title\n\n- one\n- two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "markdown", "-o", "-", path}, &out, &errb); err != nil {
		t.Fatalf("run: %v (%s)", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{"# Title", "- one", "- two"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown round trip lacks %q:\n%s", want, got)
		}
	}
	// The default output must not overwrite the input.
	if got := defaultOutput(path, "markdown"); got != filepath.Join(dir, "doc.page.md") {
		t.Errorf("defaultOutput = %q, want doc.page.md", got)
	}
}

func TestMarkdownSkipsCSSHiddenButKeepsDetails(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "p.html")
	page := `<style>.x{display:none}</style><p class="x">hidden</p><details><summary>More</summary><p>inside</p></details>`
	if err := os.WriteFile(in, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"-format", "markdown", "-o", "-", in}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "More\n\ninside\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}
