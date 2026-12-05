package rendercmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func TestRenderSVGOutlineWithDocumentFontFace(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	for name, data := range map[string][]byte{"regular.ttf": goregular.TTF, "mono.ttf": gomono.TTF} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outline := func(source string) string {
		input := writeHTML(t, dir, "index.html", `<style>
			@font-face { font-family: DocumentFont; src:`+source+` }
			p { font-family: DocumentFont }
		</style><p>wigwam</p>`)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"-format", "svg", "-svg-text", "outline", "-o", "-", input}, &stdout, &stderr); code != 0 {
			t.Fatalf("render failed: %d: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `<path d="`) {
			t.Fatalf("render did not include glyph outlines: %s", stdout.String())
		}
		return stdout.String()
	}
	mono := outline("url(mono.ttf)")
	if regular := outline("url(regular.ttf)"); mono == regular {
		t.Error("switching the document font did not change the rendered SVG")
	}
	if fallback := outline("url(missing.woff2), url(mono.ttf)"); mono != fallback {
		t.Error("an unavailable first source prevented the next source from rendering")
	}
}
