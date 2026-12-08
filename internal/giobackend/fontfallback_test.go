package giobackend

import (
	"errors"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/kujirahand/asagao-browser/internal/text"
)

// noFontsRenderer returns a Renderer whose system font loading always fails.
func noFontsRenderer() *Renderer {
	r := NewRenderer()
	r.loadFontSet = func([]string, string, string, string, string) (*text.FontSet, error) {
		return nil, errors.New("no fonts")
	}
	return r
}

func TestFontSetFallback(t *testing.T) {
	r := noFontsRenderer()
	if _, err := r.fontSet(); err == nil {
		t.Fatal("without a fallback, a font load failure must be an error")
	}

	face, err := text.ParseFace(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	r.SetFontFallback(func(dirs []string) (*text.FontSet, error) {
		return text.NewFontSet(dirs, face, nil), nil
	})
	fs, err := r.fontSet()
	if err != nil {
		t.Fatalf("with a fallback, fontSet must succeed: %v", err)
	}
	if fs.BaseFace(false, false) != face {
		t.Error("fallback face not used")
	}
}

func TestFontSetFallbackFailureKeepsOriginalError(t *testing.T) {
	r := noFontsRenderer()
	r.SetFontFallback(func([]string) (*text.FontSet, error) {
		return nil, errors.New("fallback broke")
	})
	_, err := r.fontSet()
	if err == nil || err.Error() != "no fonts" {
		t.Fatalf("want the original error, got %v", err)
	}
}

// TestFontSetFallbackEmbeddedFonts mirrors the viewer's embeddedFontSet: regular
// and bold Go fonts handed to NewFontSet.
func TestFontSetFallbackEmbeddedFonts(t *testing.T) {
	regular, err := text.ParseFace(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	bold, err := text.ParseFace(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	r := noFontsRenderer()
	r.SetFontFallback(func(dirs []string) (*text.FontSet, error) {
		return text.NewFontSet(dirs, regular, bold), nil
	})
	fs, err := r.fontSet()
	if err != nil {
		t.Fatalf("fontSet with embedded fallback: %v", err)
	}
	if fs.BaseFace(false, false) != regular {
		t.Error("BaseFace(false,false) is not the embedded regular face")
	}
}
