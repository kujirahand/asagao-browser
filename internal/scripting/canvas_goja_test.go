//go:build asagao_js

package scripting

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// runCanvas runs src against html and returns the session and its log.
func runCanvas(t *testing.T, html, src string) (*gojaSession, string) {
	t.Helper()
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(s.close)
	s.run([]Script{{Name: "inline", Source: src}})
	return s, logs.String()
}

func expectLog(t *testing.T, got string, want ...string) {
	t.Helper()
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

// pixel is a JS helper both tests and scripts use: the RGBA of one pixel.
const pixelJS = `function px(ctx, x, y) { return Array.prototype.join.call(ctx.getImageData(x, y, 1, 1).data, ","); }`

func TestCanvasGetContext(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c"></canvas>`, `
		var c = document.getElementById("c");
		var ctx = c.getContext("2d");
		console.log(typeof ctx.fillRect, c.getContext("webgl"), c.getContext("2d") === ctx,
			ctx.canvas === c, c.width, c.height, ctx instanceof CanvasRenderingContext2D,
			c instanceof HTMLCanvasElement);
	`)
	expectLog(t, got, "log: function null true true 300 150 true true")
}

func TestCanvasFillRectAndPixels(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="10"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		console.log(ctx.fillStyle, ctx.strokeStyle);
		ctx.fillStyle = "#ff0000";
		ctx.fillRect(2, 2, 5, 5);
		console.log(ctx.fillStyle, px(ctx, 3, 3), px(ctx, 0, 0), px(ctx, 7, 7));
		ctx.fillStyle = "rgba(0, 0, 255, 0.5)";
		console.log(ctx.fillStyle);
		ctx.fillStyle = "not a color";
		console.log(ctx.fillStyle);
		ctx.globalAlpha = 0.5;
		ctx.fillStyle = "#00ff00";
		ctx.fillRect(10, 0, 4, 4);
		var a = ctx.getImageData(11, 1, 1, 1).data[3];
		console.log(a >= 127 && a <= 129, ctx.globalAlpha);
		ctx.globalAlpha = 2;
		console.log(ctx.globalAlpha);
		ctx.clearRect(0, 0, 4, 4);
		console.log(px(ctx, 3, 3), px(ctx, 5, 5));
	`)
	expectLog(t, got,
		"log: #000000 #000000",
		"log: #ff0000 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: rgba(0, 0, 255, 0.5)",
		"log: rgba(0, 0, 255, 0.5)",
		"log: true 0.5",
		"log: 0.5",
		"log: 0,0,0,0 255,0,0,255")
}

func TestCanvasPathsAndStroke(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="20"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.strokeStyle = "#ff0000";
		ctx.lineWidth = 4;
		ctx.beginPath(); ctx.moveTo(2, 10); ctx.lineTo(18, 10); ctx.stroke();
		console.log(px(ctx, 10, 10), px(ctx, 10, 5), px(ctx, 10, 15));
		ctx.clearRect(0, 0, 20, 20);
		ctx.fillStyle = "#0000ff";
		ctx.beginPath(); ctx.arc(10, 10, 5, 0, Math.PI * 2); ctx.fill();
		console.log(px(ctx, 10, 10), px(ctx, 0, 0), px(ctx, 10, 3));
		ctx.clearRect(0, 0, 20, 20);
		ctx.beginPath(); ctx.rect(2, 2, 6, 6); ctx.fill();
		ctx.beginPath(); ctx.moveTo(12, 12); ctx.lineTo(18, 12); ctx.lineTo(15, 18); ctx.closePath(); ctx.fill();
		console.log(px(ctx, 4, 4), px(ctx, 15, 14), px(ctx, 10, 10));
		ctx.clearRect(0, 0, 20, 20);
		ctx.strokeRect(4, 4, 12, 12);
		console.log(px(ctx, 4, 10), px(ctx, 10, 10));
		try { ctx.arc(1, 1, -1, 0, 1); } catch (e) { console.log(e.name); }
	`)
	expectLog(t, got,
		"log: 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: 0,0,255,255 0,0,0,0 0,0,0,0",
		"log: 0,0,255,255 0,0,255,255 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: IndexSizeError")
}

func TestCanvasLineCapAndJoin(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="20"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.lineWidth = 6;
		ctx.lineCap = "square";
		ctx.beginPath(); ctx.moveTo(6, 10); ctx.lineTo(14, 10); ctx.stroke();
		console.log(px(ctx, 4, 10), px(ctx, 2, 10));
		ctx.clearRect(0, 0, 20, 20);
		ctx.lineCap = "butt";
		ctx.beginPath(); ctx.moveTo(6, 10); ctx.lineTo(14, 10); ctx.stroke();
		console.log(px(ctx, 4, 10));
		ctx.lineCap = "bogus"; ctx.lineJoin = "bogus"; ctx.lineWidth = -1; ctx.miterLimit = 0;
		console.log(ctx.lineCap, ctx.lineJoin, ctx.lineWidth, ctx.miterLimit);
	`)
	expectLog(t, got,
		"log: 0,0,0,255 0,0,0,0",
		"log: 0,0,0,0",
		"log: butt miter 6 10")
}

func TestCanvasTransformsAndState(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="20"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.fillStyle = "#ff0000";
		ctx.save();
		ctx.translate(5, 5);
		ctx.fillRect(0, 0, 2, 2);
		ctx.fillStyle = "#00ff00";
		ctx.restore();
		ctx.fillRect(0, 0, 2, 2);
		console.log(px(ctx, 5, 5), px(ctx, 0, 0), ctx.fillStyle);
		ctx.clearRect(0, 0, 20, 20);
		ctx.save();
		ctx.scale(2, 3);
		ctx.fillRect(1, 1, 2, 2);
		console.log(px(ctx, 3, 4), px(ctx, 1, 2), px(ctx, 6, 9));
		ctx.restore();
		ctx.clearRect(0, 0, 20, 20);
		ctx.translate(10, 10);
		ctx.rotate(Math.PI / 2);
		ctx.fillRect(0, 0, 4, 2);
		console.log(px(ctx, 9, 12), px(ctx, 11, 12));
		ctx.setTransform(1, 0, 0, 1, 0, 0);
		ctx.transform(1, 0, 0, 1, 15, 15);
		ctx.fillRect(0, 0, 1, 1);
		ctx.resetTransform();
		ctx.fillRect(18, 0, 1, 1);
		console.log(px(ctx, 15, 15), px(ctx, 18, 0));
		ctx.restore(); ctx.restore();
	`)
	// restore brings back the red fill style and the identity transform.
	expectLog(t, got,
		"log: 255,0,0,255 255,0,0,255 #ff0000",
		"log: 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: 255,0,0,255 255,0,0,255")
}

func TestCanvasToDataURLAndPublish(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="6" height="4"></canvas>`, `
		var c = document.getElementById("c");
		var ctx = c.getContext("2d");
		ctx.fillStyle = "#336699";
		ctx.fillRect(0, 0, 6, 4);
		console.log(c.toDataURL().indexOf("data:image/png;base64,") === 0,
			c.toDataURL("image/jpeg", 0.5).indexOf("data:image/png;base64,") === 0);
		c.width = 0;
		console.log(c.toDataURL());
	`)
	expectLog(t, got, "log: true true", "log: data:,")

	// A second canvas, painted but never read back: layout learns about it
	// through the published attribute.
	s2, _ := runCanvas(t, `<canvas id="d" width="3" height="2"></canvas>`, `
		var ctx = document.getElementById("d").getContext("2d");
		ctx.fillStyle = "#ff0000";
		ctx.fillRect(0, 0, 3, 2);
	`)
	var attr string
	s2.sync(func() { attr = findByID(s2.doc.Body, "d").Attr[dom.CanvasBitmapAttr] })
	data, isData, err := datauri.Decode(attr)
	if !isData || err != nil {
		t.Fatalf("published attribute %q is not a data URI (err %v)", attr, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 1)).(color.NRGBA); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("published pixel = %v, want opaque red", got)
	}
	if b := img.Bounds(); b.Dx() != 3 || b.Dy() != 2 {
		t.Errorf("published size = %v, want 3x2", b)
	}
	// The internal attribute stays out of innerHTML.
	var html string
	s2.sync(func() { html = innerHTMLOf(s2.doc.Body) })
	if !strings.Contains(html, "<canvas") || strings.Contains(html, dom.CanvasBitmapAttr) {
		t.Errorf("innerHTML exposes the bitmap attribute: %.80s", html)
	}
}

func findByID(n *dom.Node, id string) *dom.Node {
	if n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if f := findByID(c, id); f != nil {
			return f
		}
	}
	return nil
}

func TestCanvasSizeProperties(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="30" height="20"></canvas>`, pixelJS+`
		var c = document.getElementById("c");
		var ctx = c.getContext("2d");
		console.log(c.width, c.height, c.getAttribute("width"));
		ctx.fillStyle = "#0000ff";
		ctx.fillRect(0, 0, 30, 20);
		console.log(px(ctx, 5, 5), ctx.fillStyle);
		c.width = 40;
		console.log(c.width, c.height, c.getAttribute("width"), px(ctx, 5, 5), ctx.fillStyle);
		ctx.fillRect(0, 0, 40, 20);
		c.height = c.height;
		console.log(px(ctx, 5, 5), ctx.getImageData(0, 0, 40, 20).data.length);
		c.setAttribute("width", "10");
		console.log(ctx.getImageData(0, 0, 100, 100).width, ctx.getImageData(0, 0, 100, 100).height);
		c.width = -5;
		console.log(c.width);
		var d = document.createElement("canvas");
		console.log(d.width, d.height, d.getContext("2d").getImageData(0, 0, 1, 1).data.length);
	`)
	expectLog(t, got,
		"log: 30 20 30",
		"log: 0,0,255,255 #0000ff",
		"log: 40 20 40 0,0,0,0 #000000",
		"log: 0,0,0,0 3200",
		"log: 100 100",
		"log: 300",
		"log: 300 150 4")
}

func TestCanvasImageData(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="4" height="4"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		var id = ctx.createImageData(2, 2);
		console.log(id.width, id.height, id.data.length, id instanceof ImageData, id.data instanceof Uint8ClampedArray);
		id.data[0] = 0; id.data[1] = 255; id.data[2] = 0; id.data[3] = 255;
		ctx.putImageData(id, 1, 1);
		console.log(px(ctx, 1, 1), px(ctx, 2, 1), px(ctx, 0, 0));
		var src = new ImageData(new Uint8ClampedArray([9, 8, 7, 255, 1, 2, 3, 255]), 2);
		console.log(src.width, src.height);
		ctx.putImageData(src, 0, 3, 1, 0, 1, 1);
		console.log(px(ctx, 1, 3), px(ctx, 0, 3));
		var half = ctx.getImageData(-1, -1, 2, 2);
		console.log(Array.prototype.join.call(half.data, ","));
		ctx.fillStyle = "rgba(255, 0, 0, 0.5)";
		ctx.fillRect(3, 0, 1, 1);
		var a = ctx.getImageData(3, 0, 1, 1).data;
		console.log(a[0], a[1], a[2], a[3] >= 127 && a[3] <= 129);
		try { ctx.createImageData(0, 5); } catch (e) { console.log(e.name); }
		try { new ImageData(new Uint8ClampedArray(7), 1); } catch (e) { console.log(e.name); }
		console.log(ctx.createImageData(id).width, new ImageData(3, 2).data.length);
	`)
	expectLog(t, got,
		"log: 2 2 16 true true",
		"log: 0,255,0,255 0,0,0,0 0,0,0,0",
		"log: 2 1",
		"log: 1,2,3,255 0,0,0,0",
		"log: 0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0",
		"log: 255 0 0 true",
		"log: IndexSizeError",
		"log: InvalidStateError",
		"log: 2 24")
}

// redPNGDataURI is a w x h opaque red PNG as a data URI.
func redPNGDataURI(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestCanvasDrawImage(t *testing.T) {
	uri := redPNGDataURI(t, 4, 4)
	_, got := runCanvas(t, `<canvas id="a" width="4" height="4"></canvas><canvas id="b" width="8" height="8"></canvas><img id="i" src="`+uri+`">`, pixelJS+`
		var a = document.getElementById("a").getContext("2d");
		var b = document.getElementById("b").getContext("2d");
		a.fillStyle = "#ff0000";
		a.fillRect(0, 0, 4, 4);
		b.drawImage(document.getElementById("a"), 2, 2);
		console.log(px(b, 3, 3), px(b, 5, 5), px(b, 6, 6), px(b, 1, 1));
		b.clearRect(0, 0, 8, 8);
		b.drawImage(document.getElementById("a"), 0, 0, 8, 8);
		console.log(px(b, 7, 7), px(b, 0, 0));
		b.clearRect(0, 0, 8, 8);
		b.drawImage(document.getElementById("a"), 1, 1, 2, 2, 4, 4, 4, 4);
		console.log(px(b, 4, 4), px(b, 7, 7), px(b, 3, 3));
		b.clearRect(0, 0, 8, 8);
		b.drawImage(document.getElementById("i"), 0, 0);
		console.log(px(b, 3, 3), px(b, 4, 4));
		b.clearRect(0, 0, 8, 8);
		var img = new Image();
		img.src = "` + uri + `";
		b.globalAlpha = 0.5;
		b.drawImage(img, 0, 0, 2, 2);
		var al = b.getImageData(0, 0, 1, 1).data[3];
		console.log(al >= 127 && al <= 129, px(b, 3, 3));
		b.drawImage(new Image(), 0, 0);
		b.drawImage(a.canvas, 0, 0);
		try { b.drawImage({}, 0, 0); } catch (e) { console.log(e.name); }
		try { b.drawImage(img, 0); } catch (e) { console.log(e.name); }
		a.canvas.width = 0;
		try { b.drawImage(a.canvas, 0, 0); } catch (e) { console.log(e.name); }
	`)
	expectLog(t, got,
		"log: 255,0,0,255 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: 255,0,0,255 255,0,0,255",
		"log: 255,0,0,255 255,0,0,255 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: true 0,0,0,0",
		"log: TypeError",
		"log: TypeError",
		"log: InvalidStateError")
}

func TestCanvasDrawImageFromFile(t *testing.T) {
	dir := t.TempDir()
	data, _, err := datauri.Decode(redPNGDataURI(t, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "red.png"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<canvas id="c" width="4" height="4"></canvas><img id="i" src="red.png"><img id="out" src="../red.png">`), u,
		webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setBaseDir(dir)
	s.run([]Script{{Name: "inline", Source: pixelJS + `
		var ctx = document.getElementById("c").getContext("2d");
		ctx.drawImage(document.getElementById("i"), 0, 0);
		ctx.drawImage(document.getElementById("out"), 2, 2);
		console.log(px(ctx, 1, 1), px(ctx, 3, 3));
	`}})
	expectLog(t, logs.String(), "log: 255,0,0,255 0,0,0,0")
}

func TestCanvasText(t *testing.T) {
	if defaultCanvasFonts() == nil {
		t.Skip("no system font available")
	}
	_, got := runCanvas(t, `<canvas id="c" width="60" height="30"></canvas>`, `
		var ctx = document.getElementById("c").getContext("2d");
		console.log(ctx.font, ctx.textAlign, ctx.textBaseline);
		ctx.font = "20px sans-serif";
		console.log(ctx.font);
		ctx.font = "garbage";
		console.log(ctx.font);
		var w1 = ctx.measureText("H").width, w2 = ctx.measureText("HH").width;
		console.log(w1 > 0, Math.abs(w2 - 2 * w1) < 0.001);
		function ink() {
			var d = ctx.getImageData(0, 0, 60, 30).data, n = 0;
			for (var i = 3; i < d.length; i += 4) if (d[i] > 0) n++;
			return n;
		}
		ctx.fillText("Hi", 2, 22);
		var filled = ink();
		console.log(filled > 20);
		ctx.clearRect(0, 0, 60, 30);
		ctx.strokeText("Hi", 2, 22);
		console.log(ink() > 20);
		ctx.clearRect(0, 0, 60, 30);
		ctx.fillText("Hi", 2, 22, 5);
		console.log(ink() > 0 && ink() < filled);
		ctx.clearRect(0, 0, 60, 30);
		ctx.textBaseline = "top";
		ctx.fillText("H", 2, 0);
		var d = ctx.getImageData(0, 0, 60, 30).data, last = 0;
		for (var y = 0; y < 30; y++) for (var x = 0; x < 60; x++) if (d[(y * 60 + x) * 4 + 3] > 0) last = y;
		console.log(last > 5 && last < 25);
		ctx.clearRect(0, 0, 60, 30);
		ctx.textAlign = "right";
		ctx.fillText("H", 60, 22);
		var minX = 60;
		d = ctx.getImageData(0, 0, 60, 30).data;
		for (var y = 0; y < 30; y++) for (var x = 0; x < 60; x++) if (d[(y * 60 + x) * 4 + 3] > 0) minX = Math.min(minX, x);
		console.log(minX > 30, ctx.measureText("H").actualBoundingBoxLeft === w1);
	`)
	expectLog(t, got,
		"log: 10px sans-serif start alphabetic",
		"log: 20px sans-serif",
		"log: 20px sans-serif",
		"log: true true",
		"log: true",
		"log: true",
		"log: true",
		"log: true",
		"log: true true")
}

func TestCanvasUnsupportedFeatures(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="4" height="4"></canvas>`, `
		var ctx = document.getElementById("c").getContext("2d");
		ctx.clip(); ctx.clip();
		ctx.setLineDash([2, 2]);
		console.log(ctx.getLineDash().length, ctx.isPointInPath(1, 1));
		["createLinearGradient", "createRadialGradient", "createPattern", "roundRect"].forEach(function (m) {
			try { ctx[m](0, 0, 1, 1); } catch (e) { console.log(m, e.name); }
		});
		ctx.fillStyle = ctx.createLinearGradient ? "#00f" : "#f00";
		console.log(ctx.fillStyle, ctx.globalCompositeOperation);
	`)
	expectLog(t, got,
		"warn: canvas: clip is not supported (ignored)",
		"warn: canvas: setLineDash is not supported (ignored)",
		"warn: canvas: isPointInPath is not supported (ignored)",
		"log: 0 false",
		"log: createLinearGradient NotSupportedError",
		"log: createRadialGradient NotSupportedError",
		"log: createPattern NotSupportedError",
		"log: roundRect NotSupportedError",
		"log: #0000ff source-over")
}
