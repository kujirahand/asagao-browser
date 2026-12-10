package layout

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
)

func TestDocumentFontsFaceResolveCache(t *testing.T) {
	root := t.TempDir()
	writeFontFixture(t, root, "regular.ttf", gomono.TTF)
	writeFontFixture(t, root, "bold.ttf", gomonobold.TTF)
	fonts := invoiceFonts(t)
	df := newDocumentFonts([]css.FontFace{
		{Family: "Work", Src: []string{"regular.ttf"}, Weight: "400", BaseDir: root},
		{Family: "Work", Src: []string{"bold.ttf"}, Weight: "700", BaseDir: root},
	}, Options{BaseDir: root, RootDir: root, fontFiles: &documentFontFiles{}})
	style := func(weight int, fontStyle string, families ...string) *css.Style {
		return &css.Style{FontWeight: weight, FontStyle: fontStyle, FontFamily: families}
	}

	regular := df.face(fonts, style(400, "normal", "Work"))
	bold := df.face(fonts, style(700, "normal", "Work"))
	if regular == nil || bold == nil || regular == bold || regular == fonts.Regular {
		t.Fatalf("document faces not resolved: regular=%p bold=%p", regular, bold)
	}
	for i := 0; i < 3; i++ {
		if got := df.face(fonts, style(400, "normal", "Work")); got != regular {
			t.Fatalf("repeat call %d: regular face changed", i)
		}
		if got := df.face(fonts, style(700, "normal", "Work")); got != bold {
			t.Fatalf("repeat call %d: bold face changed", i)
		}
	}
	// A different family list must not reuse the Work entry.
	if got := df.face(fonts, style(400, "normal", "Go")); got == regular {
		t.Fatal("family list ignored by the cache key")
	}
	// Italic with only upright faces still resolves, as its own entry.
	if got := df.face(fonts, style(400, "italic", "Work")); got == nil {
		t.Fatal("italic style unresolved")
	}
	if n := len(df.resolved); n != 4 {
		t.Fatalf("len(resolved) = %d, want 4", n)
	}
}

// TestDocumentFontsFaceResolveCacheServesRepeats proves repeats are served
// from the cache rather than re-resolved: after the first resolution the
// document rules are removed, so a fresh resolution would fall back to the
// FontSet and return a different face.
func TestDocumentFontsFaceResolveCacheServesRepeats(t *testing.T) {
	root := t.TempDir()
	writeFontFixture(t, root, "regular.ttf", gomono.TTF)
	fonts := invoiceFonts(t)
	df := newDocumentFonts([]css.FontFace{
		{Family: "Work", Src: []string{"regular.ttf"}, Weight: "400", BaseDir: root},
	}, Options{BaseDir: root, RootDir: root, fontFiles: &documentFontFiles{}})
	newStyle := func() *css.Style {
		return &css.Style{FontWeight: 400, FontStyle: "normal", FontFamily: []string{"Work"}}
	}
	regular := df.face(fonts, newStyle())
	if regular == nil || regular == fonts.Regular {
		t.Fatalf("document face not resolved: %p", regular)
	}
	// Poison the sources: re-resolution can no longer find "Work".
	df.rules = map[string][]fontFaceRule{}
	df.cache = map[fontFaceKey]*text.Face{}
	if got := df.face(fonts, newStyle()); got != regular {
		t.Fatalf("repeat not served from cache: got %p, want %p", got, regular)
	}
}

// TestDocumentFontsFaceCachePerFontSet: the same style resolved against a
// different FontSet must not be served the first FontSet's face.
func TestDocumentFontsFaceCachePerFontSet(t *testing.T) {
	root := t.TempDir()
	writeFontFixture(t, root, "regular.ttf", gomono.TTF)
	df := newDocumentFonts([]css.FontFace{
		{Family: "Work", Src: []string{"regular.ttf"}, Weight: "400", BaseDir: root},
	}, Options{BaseDir: root, RootDir: root, fontFiles: &documentFontFiles{}})
	fontsA := invoiceFonts(t)
	writeFontFixture(t, root, "mono.ttf", gomono.TTF)
	fontsB, err := text.LoadFontSet([]string{root}, filepath.Join(root, "mono.ttf"), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fontsA.Regular == fontsB.Regular {
		t.Fatal("test setup: the two FontSets share a Regular face")
	}
	// "Missing" is not a document family, so resolution falls through to
	// each FontSet's own faces.
	style := func() *css.Style {
		return &css.Style{FontWeight: 400, FontStyle: "normal", FontFamily: []string{"Missing"}}
	}
	if got := df.face(fontsA, style()); got != fontsA.Regular {
		t.Fatalf("FontSet A: got %p, want its Regular %p", got, fontsA.Regular)
	}
	if got := df.face(fontsB, style()); got != fontsB.Regular {
		t.Fatalf("FontSet B: got %p, want its Regular %p", got, fontsB.Regular)
	}
}

// TestDocumentFontsFaceLastMemoRechecksStyle: mutating a Style in place
// must not be served the previous resolution through the last-entry memo.
func TestDocumentFontsFaceLastMemoRechecksStyle(t *testing.T) {
	root := t.TempDir()
	writeFontFixture(t, root, "regular.ttf", gomono.TTF)
	writeFontFixture(t, root, "bold.ttf", gomonobold.TTF)
	fonts := invoiceFonts(t)
	df := newDocumentFonts([]css.FontFace{
		{Family: "Work", Src: []string{"regular.ttf"}, Weight: "400", BaseDir: root},
		{Family: "Work", Src: []string{"bold.ttf"}, Weight: "700", BaseDir: root},
	}, Options{BaseDir: root, RootDir: root, fontFiles: &documentFontFiles{}})
	st := &css.Style{FontWeight: 400, FontStyle: "normal", FontFamily: []string{"Work"}}
	regular := df.face(fonts, st)
	st.FontWeight = 700
	if got := df.face(fonts, st); got == regular || got == nil {
		t.Fatalf("mutated style served stale face %p", got)
	}
}

func TestDocumentFontsFaceResolveCacheBounded(t *testing.T) {
	fonts := invoiceFonts(t)
	df := newDocumentFonts([]css.FontFace{{Family: "Work", Src: []string{"none.ttf"}}}, Options{fontFiles: &documentFontFiles{}})
	for i := 0; i < maxResolvedFaces+100; i++ {
		df.face(fonts, &css.Style{FontWeight: 400, FontStyle: "normal", FontFamily: []string{fmt.Sprint("f", i)}})
	}
	if n := len(df.resolved); n > maxResolvedFaces {
		t.Fatalf("len(resolved) = %d, want <= %d", n, maxResolvedFaces)
	}
}
