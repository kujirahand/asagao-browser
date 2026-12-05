package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
)

func writeFontFixture(t *testing.T, root, name string, data []byte) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func fontFixtureItems(t *testing.T, src string, fonts *text.FontSet, opt Options) []TextItem {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := css.ResolveSheets(doc, opt.BaseDir, opt.BaseDir, opt.AllowExternalFiles)
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStylesOpts(doc, sheets, nil, css.ComputeOptions{Media: css.Media{Type: "screen"}})
	opt.PageWidth, opt.PageHeight = 550, 700
	pages, err := Layout(doc, styles, fonts, opt)
	if err != nil {
		t.Fatal(err)
	}
	var items []TextItem
	for _, page := range pages {
		for _, item := range page.Items {
			if it, ok := item.(TextItem); ok {
				items = append(items, it)
			}
		}
	}
	return items
}

func TestFontFaceRenderedAndIsolated(t *testing.T) {
	root := t.TempDir()
	fonts := invoiceFonts(t)
	writeFontFixture(t, root, "fonts/work mono.ttf", gomono.TTF)
	writeFontFixture(t, root, "fonts/bold.ttf", gomonobold.TTF)
	writeFontFixture(t, root, "fonts/italic.ttf", goitalic.TTF)
	writeFontFixture(t, root, "fonts/broken.ttf", []byte("not a font"))
	writeFontFixture(t, root, "styles/main.css", []byte(`
		@import "rules/details.css" screen;
		@font-face {font-family: Work; src:url(../fonts/bold.ttf); font-weight:700}
		@media print {@font-face {font-family: Work; src:url(../fonts/bold.ttf)}}
		p {font-family: wOrK, "Go"}
	`))
	writeFontFixture(t, root, "styles/rules/details.css", []byte(`
		@font-face {
			font-family: "Work";
			src: local("Not supported here"), url(../../fonts/broken.ttf),
			     url("../../fonts/work%20mono.ttf") format("truetype");
		}
		@font-face {font-family: Work; src:url(../../fonts/italic.ttf); font-style:italic}
	`))
	src := `<link rel="stylesheet" href="styles/main.css"><p>regular</p>
	<p style="font-weight:700">heavy</p><p style="font-style:italic">slanted</p>`
	items := fontFixtureItems(t, src, fonts, Options{BaseDir: root})
	for i, data := range [][]byte{gomono.TTF, gomonobold.TTF, goitalic.TTF} {
		want, err := text.ParseFace(data)
		if err != nil {
			t.Fatal(err)
		}
		if i >= len(items) || items[i].Face == nil || items[i].Face == fonts.Regular ||
			fmt.Sprint(items[i].Face.Outline('w')) != fmt.Sprint(want.Outline('w')) {
			t.Fatalf("item %d does not render with the expected glyph outline: %+v", i, items)
		}
	}
	// Reusing the same installed FontSet or keeping the font file in the
	// document directory must not make Work visible to another document.
	other := fontFixtureItems(t, `<p style="font-family:Work">regular</p>`, fonts, Options{BaseDir: root})
	if len(other) != 1 || other[0].Face != fonts.Regular {
		t.Fatalf("font registered in the wrong document: %+v", other)
	}
}

func TestFontFaceConfinement(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "doc")
	writeFontFixture(t, root, "outside.ttf", gomono.TTF)
	writeFontFixture(t, base, "valid.ttf", gobold.TTF)
	fonts := invoiceFonts(t)
	check := func(t *testing.T, src string, allowExternal, expectBase bool) {
		t.Helper()
		html := fmt.Sprintf(`<style>@font-face{font-family:Work;src:url("%s")}</style><p style="font-family:Work">test</p>`, src)
		items := fontFixtureItems(t, html, fonts, Options{BaseDir: base, AllowExternalFiles: allowExternal})
		if len(items) != 1 || items[0].Face == nil || (items[0].Face == fonts.Regular) != expectBase {
			t.Fatalf("src %q: rendered items %+v, want base font: %t", src, items, expectBase)
		}
	}
	check(t, "../outside.ttf", false, true)
	check(t, "%2e%2e/outside.ttf", false, true)
	check(t, filepath.ToSlash(filepath.Join(root, "outside.ttf")), false, true)
	check(t, "../outside.ttf", true, false)
	check(t, "valid.ttf", false, false)
	check(t, "%2f%2flocalhost/share/font.ttf", true, true)
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(root, "outside.ttf"), filepath.Join(base, "link.ttf")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		check(t, "link.ttf", false, true)
	})
}

func TestFontFaceFrameIsolation(t *testing.T) {
	root := t.TempDir()
	fonts := invoiceFonts(t)
	writeFontFixture(t, root, "main.ttf", gomono.TTF)
	writeFontFixture(t, root, "child.ttf", gomonobold.TTF)
	writeFontFixture(t, root, "frame/frame.html", []byte(`<style>
		@font-face{font-family:Work;src:url(../child.ttf)}
		p{font-family:Work}</style><p>inside</p>`))
	writeFontFixture(t, root, "frame/no-font.html", []byte(`<p style="font-family:Work">none</p>`))
	items := fontFixtureItems(t, `<style>
		@font-face{font-family:Work;src:url(main.ttf)}
		p{font-family:Work}</style><p>outside</p>
		<iframe src="frame/frame.html"></iframe><iframe src="frame/no-font.html"></iframe>`, fonts, Options{BaseDir: root})
	faces := make(map[string]*text.Face)
	for _, it := range items {
		faces[it.Text] = it.Face
	}
	if len(faces) != 3 || faces["none"] != fonts.Regular || faces["inside"] == fonts.Regular ||
		faces["outside"] == fonts.Regular || faces["inside"] == faces["outside"] {
		t.Fatalf("font families crossed frame boundaries: %+v", items)
	}
}

func TestFontFaceFileSizeLimit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "large.ttf")
	// A valid font followed by trailing bytes would parse if the size
	// limit were removed. Truncating creates the oversize fixture cheaply.
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxFontFaceFileSize+1); err != nil {
		t.Fatal(err)
	}
	files := &documentFontFiles{}
	if face := files.load(root, root, "large.ttf", false); face != nil {
		t.Fatal("oversize font was loaded")
	}
}
