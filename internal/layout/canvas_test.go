package layout

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/goregular"
)

// layoutCanvas lays out src after publishing bitmap (when not empty) on the
// first <canvas>, the way the scripting layer does.
func layoutCanvas(t *testing.T, src, bitmap string) []*Page {
	t.Helper()
	path := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	fonts, err := text.LoadFontSet([]string{filepath.Dir(path)}, path, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if bitmap != "" {
		var walk func(n *dom.Node) bool
		walk = func(n *dom.Node) bool {
			if n.Tag == "canvas" {
				n.Attr[dom.CanvasBitmapAttr] = bitmap
				return true
			}
			for _, c := range n.Children {
				if walk(c) {
					return true
				}
			}
			return false
		}
		if !walk(doc.Body) {
			t.Fatal("no canvas in the document")
		}
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{PageWidth: 595.28, PageHeight: 841.89})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func checkCanvasBox(t *testing.T, src string, wantW, wantH float64) ImageItem {
	t.Helper()
	items := imageItems(layoutCanvas(t, src, ""))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-wantW) > 0.01 || math.Abs(items[0].H-wantH) > 0.01 {
		t.Errorf("box = %vx%v, want %vx%v", items[0].W, items[0].H, wantW, wantH)
	}
	return items[0]
}

func TestCanvasBoxFromAttributes(t *testing.T) {
	// 200x100 px = 150x75 pt.
	checkCanvasBox(t, `<body><canvas width="200" height="100"></canvas></body>`, 150, 75)
}

func TestCanvasBoxDefaultSize(t *testing.T) {
	// 300x150 px = 225x112.5 pt.
	checkCanvasBox(t, `<body><canvas></canvas></body>`, 225, 112.5)
	// An invalid size falls back to the default per dimension.
	checkCanvasBox(t, `<body><canvas width="abc" height="-4"></canvas></body>`, 225, 112.5)
}

func TestCanvasBoxFromCSS(t *testing.T) {
	checkCanvasBox(t, `<body><canvas width="200" height="100" style="width:100px;height:40px"></canvas></body>`, 75, 30)
	// One CSS side keeps the aspect ratio of the bitmap.
	checkCanvasBox(t, `<body><canvas width="200" height="100" style="width:100px"></canvas></body>`, 75, 37.5)
}

func TestCanvasFloatedAndBlock(t *testing.T) {
	checkCanvasBox(t, `<body><canvas width="40" height="20" style="float:left"></canvas></body>`, 30, 15)
	checkCanvasBox(t, `<body><canvas width="40" height="20" style="display:block"></canvas></body>`, 30, 15)
}

func TestCanvasZeroSizeHasNoBox(t *testing.T) {
	if items := imageItems(layoutCanvas(t, `<body><canvas width="0" height="50"></canvas></body>`, "")); len(items) != 0 {
		t.Errorf("got %d image items for a zero-width canvas, want 0", len(items))
	}
}

func TestCanvasBitmapIsDrawnAsImage(t *testing.T) {
	uri := testPNGDataURI(t, 20, 10)
	items := imageItems(layoutCanvas(t, `<body><canvas width="20" height="10"></canvas></body>`, uri))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if items[0].Src != uri {
		t.Errorf("image source is not the published bitmap")
	}
	if math.Abs(items[0].W-15) > 0.01 || math.Abs(items[0].H-7.5) > 0.01 {
		t.Errorf("box = %vx%v, want 15x7.5", items[0].W, items[0].H)
	}
}

func TestCanvasUnusableBitmapFallsBack(t *testing.T) {
	items := imageItems(layoutCanvas(t, `<body><canvas width="20" height="10"></canvas></body>`, "data:image/png;base64,AAAA"))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1 (the transparent placeholder)", len(items))
	}
	if items[0].Src == "" || items[0].W != 15 || items[0].H != 7.5 {
		t.Errorf("fallback item = %+v", items[0])
	}
}
