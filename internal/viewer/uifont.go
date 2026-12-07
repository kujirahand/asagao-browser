//go:build browser

package viewer

import (
	"bytes"
	"fmt"
	"log"
	"os"

	giofont "gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"github.com/go-text/typesetting/font"
	tsopentype "github.com/go-text/typesetting/font/opentype"

	htext "github.com/kujirahand/asagao-browser/internal/text"
)

// uiFace adapts a parsed go-text font to Gio's font.Face interface.
type uiFace struct {
	face *font.Font
}

func (f uiFace) Face() *font.Face { return font.NewFace(f.face) }

// loadUIFace parses only the face at index of the font file data (a TTC
// member, or the sole face of a single font) instead of every collection
// member, which is slow for large CJK collections.
func loadUIFace(data []byte, index int) (text.FontFace, error) {
	loaders, err := tsopentype.NewLoaders(bytes.NewReader(data))
	if err != nil {
		return text.FontFace{}, err
	}
	if index < 0 || index >= len(loaders) {
		return text.FontFace{}, fmt.Errorf("face index %d out of range (%d faces)", index, len(loaders))
	}
	ft, err := font.NewFont(loaders[index])
	if err != nil {
		return text.FontFace{}, err
	}
	return text.FontFace{
		Font: opentype.DescriptionToFont(ft.Describe()),
		Face: uiFace{face: ft},
	}, nil
}

// uiFontFaces loads the UI fonts of fonts into Gio font faces, in UIFonts()
// order (the first is the resolved sans regular). For each file only the
// resolved face (UIFont.Index) is read, not every face of a TTC. The OS
// color emoji font, when one is installed, is appended last so it serves
// only the glyphs the text fonts lack (an emoji font also holds digits and
// letters for keycap sequences, so it must not win normal text). Files that
// cannot be read or parsed are skipped (the reason is logged when
// ASAGAO_FONT_DEBUG=1).
func uiFontFaces(fonts *htext.FontSet) []text.FontFace {
	debug := os.Getenv("ASAGAO_FONT_DEBUG") == "1"
	ufs := fonts.UIFonts()
	ufs = append(ufs, fonts.EmojiUIFonts()...)
	var faces []text.FontFace
	for _, uf := range ufs {
		data, err := os.ReadFile(uf.Path)
		if err == nil {
			var face text.FontFace
			face, err = loadUIFace(data, uf.Index)
			if err == nil {
				faces = append(faces, face)
				continue
			}
		}
		if debug {
			log.Printf("ui font: skip %s: %v", uf.Path, err)
		}
	}
	return faces
}

var _ giofont.Face = uiFace{}

// uiShaper builds the shaper for the UI chrome (tab bar, toolbar, dialogs)
// from the fonts the page renderer resolved, so UI text is drawn with the
// same OS fonts as the page, Japanese included. It falls back to Gio's
// default shaper when no font file could be loaded.
func uiShaper(fonts *htext.FontSet) *text.Shaper {
	if faces := uiFontFaces(fonts); len(faces) > 0 {
		return text.NewShaper(text.WithCollection(faces))
	}
	return text.NewShaper()
}
