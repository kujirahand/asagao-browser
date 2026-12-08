//go:build browser

package viewer

import (
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	htext "github.com/kujirahand/asagao-browser/internal/text"
)

// embeddedFontSet builds a FontSet from the Go fonts compiled into the
// browser (Issue #339). It is the rescue used only when no system font can be
// loaded, so the viewer still starts and shows Latin text. The font bytes live
// in this browser-only package on purpose: gao and the library never embed them.
func embeddedFontSet(dirs []string) (*htext.FontSet, error) {
	regular, err := htext.ParseFace(goregular.TTF)
	if err != nil {
		return nil, err
	}
	bold, err := htext.ParseFace(gobold.TTF)
	if err != nil {
		return nil, err
	}
	return htext.NewFontSet(dirs, regular, bold), nil
}
