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
func runCanvas(t *testing.T, html, src string) (*jswaniSession, string) {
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
		img.src = "`+uri+`";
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
		ctx.setLineDash([2, 2]); ctx.setLineDash([1]);
		console.log(ctx.getLineDash().length, ctx.isPointInStroke(1, 1));
		console.log(typeof ctx.createLinearGradient, typeof ctx.createPattern, typeof ctx.roundRect, typeof ctx.getTransform);
		ctx.fillStyle = "#00f";
		console.log(ctx.fillStyle, ctx.globalCompositeOperation);
		ctx.globalCompositeOperation = "hue";
		ctx.globalCompositeOperation = "luminosity";
		console.log(ctx.globalCompositeOperation);
		ctx.globalCompositeOperation = "bogus";
		console.log(ctx.globalCompositeOperation);
		ctx.fill("evenodd");
	`)
	expectLog(t, got,
		"log: 2 false",
		"log: function function function function",
		"log: #0000ff source-over",
		"log: luminosity",
		"log: luminosity")
}

func TestCanvasGradients(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="4"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		var g = ctx.createLinearGradient(0, 0, 20, 0);
		g.addColorStop(0, "#ff0000");
		g.addColorStop(1, "#0000ff");
		ctx.fillStyle = g;
		console.log(ctx.fillStyle === g, g instanceof CanvasGradient);
		ctx.fillRect(0, 0, 20, 4);
		var l = ctx.getImageData(0, 1, 1, 1).data, r = ctx.getImageData(19, 1, 1, 1).data;
		console.log(l[0] > 230 && l[2] < 25, r[0] < 25 && r[2] > 230, l[3], r[3]);
		try { g.addColorStop(2, "red"); } catch (e) { console.log(e.name); }
		try { g.addColorStop(0.5, "not a color"); } catch (e) { console.log(e.name); }
		// A transform moves the gradient with the drawing.
		ctx.clearRect(0, 0, 20, 4);
		ctx.translate(10, 0);
		ctx.fillRect(-10, 0, 20, 4);
		var l2 = ctx.getImageData(0, 1, 1, 1).data, r2 = ctx.getImageData(19, 1, 1, 1).data;
		console.log(l2[0] > 230, r2[0] > 100 && r2[0] < 160);
		// Strokes use gradients too; a gradient without stops paints nothing.
		ctx.setTransform(1, 0, 0, 1, 0, 0);
		ctx.clearRect(0, 0, 20, 4);
		ctx.strokeStyle = g;
		ctx.lineWidth = 4;
		ctx.beginPath(); ctx.moveTo(0, 2); ctx.lineTo(20, 2); ctx.stroke();
		console.log(ctx.getImageData(1, 2, 1, 1).data[0] > ctx.getImageData(18, 2, 1, 1).data[0]);
		ctx.clearRect(0, 0, 20, 4);
		ctx.fillStyle = ctx.createLinearGradient(0, 0, 20, 0);
		ctx.fillRect(0, 0, 20, 4);
		console.log(px(ctx, 5, 1));
	`)
	expectLog(t, got,
		"log: true true",
		"log: true true 255 255",
		"log: IndexSizeError",
		"log: SyntaxError",
		"log: true true",
		"log: true",
		"log: 0,0,0,0")
}

func TestCanvasRadialAndConicGradients(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="21" height="21"></canvas>`, `
		var ctx = document.getElementById("c").getContext("2d");
		var g = ctx.createRadialGradient(10, 10, 0, 10, 10, 10);
		g.addColorStop(0, "#ffffff");
		g.addColorStop(1, "#000000");
		ctx.fillStyle = g;
		ctx.fillRect(0, 0, 21, 21);
		var c0 = ctx.getImageData(10, 10, 1, 1).data[0], c1 = ctx.getImageData(10, 1, 1, 1).data[0];
		console.log(c0 > 220, c1 < 60, c0 > c1);
		try { ctx.createRadialGradient(0, 0, -1, 0, 0, 1); } catch (e) { console.log(e.name); }
		var k = ctx.createConicGradient(0, 10, 10);
		k.addColorStop(0, "#ff0000");
		k.addColorStop(0.5, "#00ff00");
		k.addColorStop(1, "#0000ff");
		ctx.fillStyle = k;
		ctx.fillRect(0, 0, 21, 21);
		// Angle 0 points right; just below it the color is still red-ish,
		// on the left side (half a turn) it is green.
		var a = ctx.getImageData(20, 11, 1, 1).data, b = ctx.getImageData(0, 10, 1, 1).data;
		console.log(a[0] > 200 && a[1] < 50, b[1] > 200 && b[0] < 60);
	`)
	expectLog(t, got, "log: true true true", "log: IndexSizeError", "log: true true")
}

func TestCanvasPatterns(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="8" height="4"></canvas><canvas id="t" width="2" height="1"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		var tile = document.getElementById("t");
		var tctx = tile.getContext("2d");
		tctx.fillStyle = "#ff0000"; tctx.fillRect(0, 0, 1, 1);
		tctx.fillStyle = "#0000ff"; tctx.fillRect(1, 0, 1, 1);
		var p = ctx.createPattern(tile, "repeat");
		console.log(p instanceof CanvasPattern);
		ctx.fillStyle = p;
		ctx.fillRect(0, 0, 8, 4);
		console.log(px(ctx, 0, 0), px(ctx, 1, 0), px(ctx, 2, 0), px(ctx, 3, 3), px(ctx, 7, 2));
		ctx.clearRect(0, 0, 8, 4);
		ctx.fillStyle = ctx.createPattern(tile, "no-repeat");
		ctx.fillRect(0, 0, 8, 4);
		console.log(px(ctx, 1, 0), px(ctx, 2, 0), px(ctx, 0, 1));
		ctx.clearRect(0, 0, 8, 4);
		ctx.fillStyle = ctx.createPattern(tile, "repeat-x");
		ctx.fillRect(0, 0, 8, 4);
		console.log(px(ctx, 4, 0), px(ctx, 4, 1));
		ctx.clearRect(0, 0, 8, 4);
		ctx.fillStyle = ctx.createPattern(tile, "repeat-y");
		ctx.fillRect(0, 0, 8, 4);
		console.log(px(ctx, 0, 3), px(ctx, 1, 3), px(ctx, 2, 3));
		ctx.clearRect(0, 0, 8, 4);
		ctx.strokeStyle = ctx.createPattern(tile, "repeat");
		ctx.lineWidth = 4;
		ctx.beginPath(); ctx.moveTo(0, 2); ctx.lineTo(8, 2); ctx.stroke();
		console.log(px(ctx, 0, 2), px(ctx, 3, 2));
		try { ctx.createPattern(tile, "bogus"); } catch (e) { console.log(e.name); }
		console.log(ctx.createPattern(null, "repeat"));
		var off = new OffscreenCanvas(1, 1);
		console.log(ctx.createPattern(off, "repeat") instanceof CanvasPattern);
	`)
	expectLog(t, got,
		"log: true",
		"log: 255,0,0,255 0,0,255,255 255,0,0,255 0,0,255,255 0,0,255,255",
		"log: 0,0,255,255 0,0,0,0 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: 255,0,0,255 0,0,255,255 0,0,0,0",
		"log: 255,0,0,255 0,0,255,255",
		"log: TypeError",
		"log: null",
		"log: true")
}

// A huge blur on a thin, wide canvas must not allocate a shadow plane
// wildly larger than the canvas itself: the blur radius shrinks until
// the plane fits its budget, and drawing still completes.
func TestCanvasShadowBlurBudget(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="200000" height="1"></canvas>`, `
		var ctx = document.getElementById("c").getContext("2d");
		ctx.shadowColor = "#ff0000";
		ctx.shadowBlur = 500;
		ctx.shadowOffsetY = 0;
		ctx.fillStyle = "#000000";
		ctx.fillRect(10, 0, 5, 1);
		var d = ctx.getImageData(12, 0, 1, 1).data;
		console.log(d[0], d[1], d[2], d[3]);
	`)
	expectLog(t, got, "log: 0 0 0 255")
}

func TestCanvasShadows(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="30" height="30"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		console.log(ctx.shadowColor, ctx.shadowBlur, ctx.shadowOffsetX, ctx.shadowOffsetY);
		ctx.shadowColor = "#ff0000";
		ctx.shadowOffsetX = 10;
		ctx.shadowOffsetY = 10;
		ctx.fillStyle = "#000000";
		ctx.fillRect(2, 2, 6, 6);
		console.log(px(ctx, 4, 4), px(ctx, 14, 14), px(ctx, 9, 9), px(ctx, 20, 20));
		// A blur spreads the shadow past the silhouette and softens it.
		ctx.clearRect(0, 0, 30, 30);
		ctx.shadowBlur = 8;
		ctx.fillRect(2, 2, 6, 6);
		var inside = ctx.getImageData(15, 15, 1, 1).data[3];
		var edge = ctx.getImageData(18, 15, 1, 1).data[3];
		var far = ctx.getImageData(29, 29, 1, 1).data[3];
		console.log(inside > 0 && inside < 255, edge > 0, edge < inside, far < 5);
		// Strokes cast shadows too, and the offset ignores the transform.
		ctx.clearRect(0, 0, 30, 30);
		ctx.shadowBlur = 0;
		ctx.scale(2, 2);
		ctx.strokeStyle = "#000000";
		ctx.lineWidth = 1;
		ctx.strokeRect(1, 1, 3, 3);
		console.log(px(ctx, 2, 2), px(ctx, 12, 12));
		// Transparent shadow color: no shadow.
		ctx.setTransform(1, 0, 0, 1, 0, 0);
		ctx.clearRect(0, 0, 30, 30);
		ctx.shadowColor = "rgba(0, 0, 0, 0)";
		ctx.fillRect(2, 2, 6, 6);
		console.log(px(ctx, 14, 14));
	`)
	expectLog(t, got,
		"log: rgba(0, 0, 0, 0) 0 0 0",
		"log: 0,0,0,255 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: true true true true",
		"log: 0,0,0,255 255,0,0,255",
		"log: 0,0,0,0")
}

func TestCanvasCompositing(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="12" height="4"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		function base() {
			ctx.globalCompositeOperation = "source-over";
			ctx.clearRect(0, 0, 12, 4);
			ctx.fillStyle = "#ff0000";
			ctx.fillRect(0, 0, 8, 4);          // destination: red, x 0..7
		}
		function over(op) {
			base();
			ctx.globalCompositeOperation = op;
			ctx.fillStyle = "#0000ff";
			ctx.fillRect(4, 0, 8, 4);          // source: blue, x 4..11
			return [px(ctx, 2, 1), px(ctx, 6, 1), px(ctx, 10, 1)].join(" ");
		}
		["source-over", "source-in", "source-out", "source-atop", "destination-over",
		 "destination-in", "destination-out", "destination-atop", "copy", "xor", "lighter"].forEach(function (op) {
			console.log(op, over(op));
		});
		var bad = ctx.globalCompositeOperation;
		ctx.globalCompositeOperation = "nonsense";
		console.log(bad === ctx.globalCompositeOperation);
	`)
	expectLog(t, got,
		"log: source-over 255,0,0,255 0,0,255,255 0,0,255,255",
		"log: source-in 0,0,0,0 0,0,255,255 0,0,0,0",
		"log: source-out 0,0,0,0 0,0,0,0 0,0,255,255",
		"log: source-atop 255,0,0,255 0,0,255,255 0,0,0,0",
		"log: destination-over 255,0,0,255 255,0,0,255 0,0,255,255",
		"log: destination-in 0,0,0,0 255,0,0,255 0,0,0,0",
		"log: destination-out 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: destination-atop 0,0,0,0 255,0,0,255 0,0,255,255",
		"log: copy 0,0,0,0 0,0,255,255 0,0,255,255",
		"log: xor 255,0,0,255 0,0,0,0 0,0,255,255",
		"log: lighter 255,0,0,255 255,0,255,255 0,0,255,255",
		"log: true")
}

func TestCanvasBlendModes(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="2" height="2"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		function blend(op, dst, src) {
			ctx.globalCompositeOperation = "source-over";
			ctx.clearRect(0, 0, 2, 2);
			ctx.fillStyle = dst; ctx.fillRect(0, 0, 2, 2);
			ctx.globalCompositeOperation = op;
			ctx.fillStyle = src; ctx.fillRect(0, 0, 2, 2);
			return px(ctx, 0, 0);
		}
		console.log(blend("multiply", "#ff8000", "#808080"));
		console.log(blend("screen", "#000000", "#336699"));
		console.log(blend("darken", "#ff0000", "#00ff00"));
		console.log(blend("lighten", "#ff0000", "#00ff00"));
		console.log(blend("difference", "#ffffff", "#336699"));
		console.log(blend("multiply", "rgba(0, 0, 0, 0)", "#336699"));
	`)
	expectLog(t, got,
		"log: 128,64,0,255",
		"log: 51,102,153,255",
		"log: 0,0,0,255",
		"log: 255,255,0,255",
		"log: 204,153,102,255",
		"log: 51,102,153,255")
}

func TestCanvasClip(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="20"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.beginPath();
		ctx.rect(5, 5, 10, 10);
		ctx.clip();
		ctx.fillStyle = "#ff0000";
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 2, 2), px(ctx, 10, 10), px(ctx, 17, 17));
		// save/restore brings the old clip back.
		ctx.clearRect(0, 0, 20, 20);
		ctx.save();
		ctx.beginPath();
		ctx.rect(0, 0, 8, 8);
		ctx.clip();            // intersects with the first clip: 5..8
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 6, 6), px(ctx, 10, 10), px(ctx, 3, 3));
		ctx.restore();
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 10, 10), px(ctx, 2, 2));
		// The clip follows the transform at the time of clip().
		ctx.resetTransform();
		ctx.reset();
		ctx.fillStyle = "#00ff00";
		ctx.translate(10, 10);
		ctx.beginPath(); ctx.arc(0, 0, 5, 0, Math.PI * 2); ctx.clip();
		ctx.resetTransform();
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 10, 10), px(ctx, 10, 17), px(ctx, 2, 2));
		// An empty path clips everything.
		ctx.reset();
		ctx.beginPath();
		ctx.clip();
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 10, 10));
		// clearRect obeys the clip; clip(path2d) and clip(path2d, rule) work.
		ctx.reset();
		ctx.fillStyle = "#0000ff";
		ctx.fillRect(0, 0, 20, 20);
		ctx.clip(new Path2D("M0 0 H10 V20 H0 Z"));
		ctx.clearRect(0, 0, 20, 20);
		console.log(px(ctx, 5, 5), px(ctx, 15, 5));
		ctx.reset();
		ctx.fillStyle = "#0000ff";
		ctx.rect(0, 0, 10, 20);
		ctx.clip("nonzero");
		ctx.clip(new Path2D("M0 0 H20 V10 H0 Z"), "nonzero");
		ctx.fillRect(0, 0, 20, 20);
		console.log(px(ctx, 5, 5), px(ctx, 5, 15), px(ctx, 15, 5));
	`)
	expectLog(t, got,
		"log: 0,0,0,0 255,0,0,255 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: 0,255,0,255 0,0,0,0 0,0,0,0",
		"log: 0,0,0,0",
		"log: 0,0,0,0 0,0,255,255",
		"log: 0,0,255,255 0,0,0,0 0,0,0,0")
}

func TestCanvasPath2D(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="30" height="30"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.fillStyle = "#ff0000";
		// An SVG path string: absolute and relative commands.
		var sq = new Path2D("M2 2 L12 2 h0 V12 l-10 0 Z");
		ctx.fill(sq);
		console.log(px(ctx, 5, 5), px(ctx, 20, 20));
		console.log(ctx.isPointInPath(sq, 5, 5), ctx.isPointInPath(sq, 20, 20), ctx.isPointInPath(5, 5));
		// The current path version, and the transform not applying to the point.
		ctx.beginPath(); ctx.rect(20, 20, 5, 5);
		console.log(ctx.isPointInPath(22, 22), ctx.isPointInPath(5, 5), ctx.isPointInPath(22, 22, "evenodd"));
		ctx.translate(100, 0);
		console.log(ctx.isPointInPath(22, 22), ctx.isPointInPath(sq, 5, 5));
		ctx.resetTransform();
		// nonzero and evenodd on nested squares of the same direction.
		var nest = new Path2D("M0 0 H10 V10 H0 Z M2 2 H8 V8 H2 Z");
		console.log(ctx.isPointInPath(nest, 5, 5), ctx.isPointInPath(nest, 5, 5, "evenodd"), ctx.isPointInPath(nest, 1, 1, "evenodd"));
		// Copy, addPath (with a transform) and the path methods.
		ctx.clearRect(0, 0, 30, 30);
		var copy = new Path2D(sq);
		var both = new Path2D();
		both.addPath(copy);
		both.addPath(copy, { a: 1, b: 0, c: 0, d: 1, e: 15, f: 15 });
		ctx.fill(both);
		console.log(px(ctx, 5, 5), px(ctx, 20, 20), px(ctx, 14, 14));
		var p = new Path2D();
		p.moveTo(0, 0); p.lineTo(10, 0); p.quadraticCurveTo(10, 10, 0, 10); p.closePath();
		p.rect(20, 20, 4, 4);
		p.moveTo(18, 15); p.arc(15, 15, 3, 0, Math.PI * 2); p.closePath();
		p.moveTo(8, 25); p.ellipse(5, 25, 3, 2, 0, 0, Math.PI * 2); p.closePath();
		p.moveTo(0, 0); p.bezierCurveTo(0, 0, 1, 1, 2, 2); p.arcTo(10, 10, 20, 10, 3);
		console.log(ctx.isPointInPath(p, 2, 5), ctx.isPointInPath(p, 22, 22), ctx.isPointInPath(p, 15, 15), ctx.isPointInPath(p, 5, 25));
		// Arcs in a path string; an error keeps what came before it.
		var arcs = new Path2D("M5 15 A 5 5 0 0 1 15 15 A 5 5 0 0 1 5 15 Z");
		console.log(ctx.isPointInPath(arcs, 10, 15), ctx.isPointInPath(arcs, 10, 5));
		var broken = new Path2D("M0 0 L10 0 L10 10 L0 10 Z X 50 50");
		var empty = new Path2D("bogus");
		console.log(ctx.isPointInPath(broken, 5, 5), ctx.isPointInPath(empty, 5, 5));
		// stroke(path) and use at a scale.
		ctx.clearRect(0, 0, 30, 30);
		ctx.strokeStyle = "#0000ff";
		ctx.lineWidth = 2;
		ctx.stroke(new Path2D("M0 10 H30"));
		console.log(px(ctx, 15, 10), px(ctx, 15, 15));
		ctx.clearRect(0, 0, 30, 30);
		ctx.scale(2, 2);
		ctx.fill(new Path2D("M0 0 H5 V5 H0 Z"));
		console.log(px(ctx, 8, 8), px(ctx, 12, 12));
		// Bad arguments throw.
		try { ctx.fill({}, "nonzero"); } catch (e) { console.log(e.name); }
		try { ctx.fill("bogus"); } catch (e) { console.log(e.name); }
		try { both.addPath({}); } catch (e) { console.log(e.name); }
		try { Path2D(); } catch (e) { console.log(e.name); }
	`)
	expectLog(t, got,
		"log: 255,0,0,255 0,0,0,0",
		"log: true false false",
		"log: true false true",
		"log: true false",
		"log: true false true",
		"log: 255,0,0,255 255,0,0,255 0,0,0,0",
		"log: true true true true",
		"log: true false",
		"log: true false",
		"log: 0,0,255,255 0,0,0,0",
		"log: 255,0,0,255 0,0,0,0",
		"log: TypeError",
		"log: TypeError",
		"log: TypeError",
		"log: TypeError")
}

func TestCanvasRoundRect(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="30" height="30"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.fillStyle = "#ff0000";
		ctx.beginPath();
		ctx.roundRect(2, 2, 20, 20, 8);
		ctx.fill();
		// The corner pixel is outside the rounding, the middle and the straight edges are in.
		console.log(px(ctx, 2, 2), px(ctx, 12, 12), px(ctx, 12, 2), px(ctx, 2, 12));
		ctx.clearRect(0, 0, 30, 30);
		ctx.beginPath();
		ctx.roundRect(2, 2, 20, 20, [8, 0]);   // upper-left and lower-right rounded
		ctx.fill();
		console.log(px(ctx, 2, 2), px(ctx, 21, 2), px(ctx, 21, 21), px(ctx, 2, 21));
		ctx.clearRect(0, 0, 30, 30);
		ctx.beginPath();
		ctx.roundRect(2, 2, 20, 20, { x: 10, y: 2 });
		ctx.fill();
		console.log(px(ctx, 2, 2) === "0,0,0,0", px(ctx, 12, 12));
		ctx.clearRect(0, 0, 30, 30);
		var path = new Path2D();
		path.roundRect(2, 2, 20, 20, 100);   // too big: scaled down to a stadium/circle
		ctx.fill(path);
		console.log(px(ctx, 12, 12), px(ctx, 2, 2));
		ctx.clearRect(0, 0, 30, 30);
		ctx.beginPath();
		ctx.roundRect(22, 22, -20, -20, 0);  // a negative size works backwards
		ctx.fill();
		console.log(px(ctx, 12, 12), px(ctx, 2, 2));
		try { ctx.roundRect(0, 0, 5, 5, -1); } catch (e) { console.log(e.name); }
		try { ctx.roundRect(0, 0, 5, 5, [1, 2, 3, 4, 5]); } catch (e) { console.log(e.name); }
	`)
	expectLog(t, got,
		"log: 0,0,0,0 255,0,0,255 255,0,0,255 255,0,0,255",
		"log: 0,0,0,0 255,0,0,255 0,0,0,0 255,0,0,255",
		"log: true 255,0,0,255",
		"log: 255,0,0,255 0,0,0,0",
		"log: 255,0,0,255 255,0,0,255",
		"log: RangeError",
		"log: RangeError")
}

func TestCanvasTransformObject(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="10" height="10"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		var m = ctx.getTransform();
		console.log(m.a, m.b, m.c, m.d, m.e, m.f, m.isIdentity, m.is2D);
		ctx.translate(3, 4);
		ctx.scale(2, 3);
		m = ctx.getTransform();
		console.log(m.a, m.d, m.e, m.f, m.m11, m.m41, m.isIdentity);
		var p = m.transformPoint({ x: 1, y: 1 });
		console.log(p.x, p.y);
		// setTransform takes the object back, and it is a copy.
		ctx.resetTransform();
		ctx.setTransform(m);
		console.log(ctx.getTransform().e, ctx.getTransform().a);
		ctx.translate(1, 1);
		console.log(m.e);
		ctx.setTransform({ a: 2, d: 2 });
		console.log(ctx.getTransform().a, ctx.getTransform().e);
		ctx.setTransform(1, 0, 0, 1, 5, 5);
		ctx.fillStyle = "#ff0000";
		ctx.fillRect(0, 0, 2, 2);
		console.log(px(ctx, 5, 5), px(ctx, 4, 4));
	`)
	expectLog(t, got,
		"log: 1 0 0 1 0 0 true true",
		"log: 2 3 3 4 2 3 false",
		"log: 5 7",
		"log: 3 2",
		"log: 3",
		"log: 2 0",
		"log: 255,0,0,255 0,0,0,0")
}

func TestCanvasToBlob(t *testing.T) {
	ts := newTestSession(t, `<canvas id="c" width="4" height="4"></canvas><canvas id="z" width="0" height="0"></canvas>`)
	ts.run([]Script{{Name: "inline", Source: `
		var c = document.getElementById("c");
		var ctx = c.getContext("2d");
		ctx.fillStyle = "#ff0000";
		ctx.fillRect(0, 0, 4, 4);
		c.toBlob(function (blob) {
			console.log("blob", blob instanceof Blob, blob.type, blob.size > 0);
		}, "image/png", 0.5);
		document.getElementById("z").toBlob(function (blob) { console.log("zero", blob); });
		try { c.toBlob(); } catch (e) { console.log(e.name); }
		console.log("sync");
	`}})
	ts.waitJob(t)
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t)
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t)
	expectLog(t, ts.logs.String(),
		"log: TypeError",
		"log: sync",
		"log: blob true image/png true",
		"log: zero null")
}

func TestOffscreenCanvas(t *testing.T) {
	ts := newTestSession(t, `<canvas id="c" width="10" height="10"></canvas>`)
	ts.run([]Script{{Name: "inline", Source: `
		var off = new OffscreenCanvas(4, 4);
		var octx = off.getContext("2d");
		console.log(off.width, off.height, octx === off.getContext("2d"), octx.canvas === off, off.getContext("webgl"));
		octx.fillStyle = "#ff0000";
		octx.fillRect(0, 0, 4, 4);
		var ctx = document.getElementById("c").getContext("2d");
		ctx.drawImage(off, 3, 3);
		console.log(Array.prototype.join.call(ctx.getImageData(4, 4, 1, 1).data, ","),
			Array.prototype.join.call(ctx.getImageData(2, 2, 1, 1).data, ","));
		// Setting a size clears the bitmap.
		off.width = 4;
		console.log(Array.prototype.join.call(octx.getImageData(1, 1, 1, 1).data, ","));
		off.width = 6; off.height = 2;
		console.log(off.width, off.height);
		try { OffscreenCanvas(1, 1); } catch (e) { console.log(e.name); }
		try { new OffscreenCanvas(1); } catch (e) { console.log(e.name); }
		octx.fillStyle = "#0000ff";
		octx.fillRect(0, 0, 6, 2);
		off.convertToBlob().then(function (blob) {
			console.log("blob", blob instanceof Blob, blob.type, blob.size > 0);
		});
		new OffscreenCanvas(0, 0).convertToBlob().catch(function (e) { console.log(e.name); });
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	want := strings.Join([]string{
		"log: 4 4 true true null",
		"log: 255,0,0,255 0,0,0,0",
		"log: 0,0,0,0",
		"log: 6 2",
		"log: TypeError",
		"log: TypeError",
		"log: blob true image/png true",
		"log: InvalidStateError",
	}, "|")
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCanvasEvenOddFillAndClip(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="20" height="20"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.fillStyle = "#ff0000";
		// Nested same-direction rectangles: outer [0,0,20,20], inner [5,5,10,10].
		ctx.beginPath();
		ctx.rect(0, 0, 20, 20);
		ctx.rect(5, 5, 10, 10);
		ctx.fill("evenodd");
		console.log(px(ctx, 2, 2), px(ctx, 10, 10));

		// Clip with evenodd.
		ctx.clearRect(0, 0, 20, 20);
		var p = new Path2D();
		p.rect(0, 0, 20, 20);
		p.rect(5, 5, 10, 10);
		ctx.save();
		ctx.clip(p, "evenodd");
		ctx.fillStyle = "#00ff00";
		ctx.fillRect(0, 0, 20, 20);
		ctx.restore();
		console.log(px(ctx, 2, 2), px(ctx, 10, 10));
	`)
	expectLog(t, got,
		"log: 255,0,0,255 0,0,0,0",
		"log: 0,255,0,255 0,0,0,0")
}

func TestCanvasNonSeparableBlendModes(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="4" height="4"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		// Backdrop: mid-gray (128, 128, 128). Source: pure red (255, 0, 0).
		// With "hue" or "saturation", gray backdrop has sat=0 so result stays gray!
		ctx.fillStyle = "rgb(128, 128, 128)";
		ctx.fillRect(0, 0, 4, 4);
		ctx.globalCompositeOperation = "hue";
		ctx.fillStyle = "rgb(255, 0, 0)";
		ctx.fillRect(0, 0, 1, 1);
		var h = ctx.getImageData(0, 0, 1, 1).data;
		console.log(h[0] === h[1] && h[1] === h[2]);

		// With "color", red hue+sat on gray lum (~128) produces reddish color (R > G, R > B).
		ctx.globalCompositeOperation = "color";
		ctx.fillRect(1, 0, 1, 1);
		var col = ctx.getImageData(1, 0, 1, 1).data;
		console.log(col[0] > col[1] && col[0] > col[2]);

		// With "luminosity", red lum (~0.3*255=77) on gray produces darker gray (~77,77,77).
		ctx.globalCompositeOperation = "luminosity";
		ctx.fillRect(2, 0, 1, 1);
		var lum = ctx.getImageData(2, 0, 1, 1).data;
		console.log(lum[0] === lum[1] && lum[1] === lum[2] && lum[0] < 100);
	`)
	expectLog(t, got,
		"log: true",
		"log: true",
		"log: true")
}

func TestCanvasLineDashAndPointInStroke(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="30" height="10"></canvas>`, pixelJS+`
		var ctx = document.getElementById("c").getContext("2d");
		ctx.strokeStyle = "#ff0000";
		ctx.lineWidth = 2;
		ctx.setLineDash([4, 4]);
		var d = ctx.getLineDash();
		d[0] = 99;
		console.log(ctx.getLineDash().join(","));

		ctx.beginPath();
		ctx.moveTo(0, 5);
		ctx.lineTo(20, 5);
		ctx.stroke();
		console.log(px(ctx, 2, 5), px(ctx, 6, 5), px(ctx, 10, 5));
		console.log(ctx.isPointInStroke(2, 5), ctx.isPointInStroke(6, 5), ctx.isPointInStroke(2, 9));

		// Offset shifts the dash pattern.
		ctx.clearRect(0, 0, 30, 10);
		ctx.lineDashOffset = 4;
		ctx.stroke();
		console.log(px(ctx, 2, 5), px(ctx, 6, 5));

		// Negative or NaN dash is ignored; odd length doubles.
		ctx.setLineDash([3]);
		ctx.setLineDash([-1, 2]);
		console.log(ctx.getLineDash().join(","));

		// Path2D with isPointInStroke.
		var p = new Path2D();
		p.moveTo(0, 2);
		p.lineTo(10, 2);
		ctx.setLineDash([]);
		console.log(ctx.isPointInStroke(p, 5, 2), ctx.isPointInStroke(p, 5, 8));
	`)
	expectLog(t, got,
		"log: 4,4",
		"log: 255,0,0,255 0,0,0,0 255,0,0,255",
		"log: true false false",
		"log: 0,0,0,0 255,0,0,255",
		"log: 3,3",
		"log: true false")
}

func TestCanvasPatternSetTransformAndSnapshot(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="src" width="2" height="2"></canvas><canvas id="c" width="10" height="10"></canvas>`, pixelJS+`
		var sctx = document.getElementById("src").getContext("2d");
		sctx.fillStyle = "#ff0000"; sctx.fillRect(0, 0, 1, 2);
		sctx.fillStyle = "#0000ff"; sctx.fillRect(1, 0, 1, 2);

		var ctx = document.getElementById("c").getContext("2d");
		var pat = ctx.createPattern(document.getElementById("src"), "repeat");
		// Mutating source canvas after createPattern does not change pattern (snapshot).
		sctx.fillStyle = "#00ff00"; sctx.fillRect(0, 0, 2, 2);

		pat.setTransform(new DOMMatrix().scale(2, 2));
		ctx.fillStyle = pat;
		ctx.fillRect(0, 0, 10, 10);
		console.log(px(ctx, 0, 0), px(ctx, 1, 0), px(ctx, 2, 0), px(ctx, 3, 0));

		// Reset transform.
		pat.setTransform();
		ctx.fillRect(0, 0, 10, 10);
		console.log(px(ctx, 0, 0), px(ctx, 1, 0));
	`)
	expectLog(t, got,
		"log: 255,0,0,255 255,0,0,255 0,0,255,255 0,0,255,255",
		"log: 255,0,0,255 0,0,255,255")
}

func TestCanvasImageSmoothing(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="src" width="2" height="2"></canvas><canvas id="c" width="10" height="10"></canvas>`, `
		var sctx = document.getElementById("src").getContext("2d");
		sctx.fillStyle = "#ff0000"; sctx.fillRect(0, 0, 1, 2);
		sctx.fillStyle = "#0000ff"; sctx.fillRect(1, 0, 1, 2);

		var ctx = document.getElementById("c").getContext("2d");
		ctx.imageSmoothingEnabled = false;
		ctx.drawImage(document.getElementById("src"), 0, 0, 10, 10);
		var sharp = ctx.getImageData(4, 5, 1, 1).data;
		console.log(sharp[0] === 255 && sharp[2] === 0);

		ctx.clearRect(0, 0, 10, 10);
		ctx.imageSmoothingEnabled = true;
		ctx.imageSmoothingQuality = "high";
		ctx.imageSmoothingQuality = "invalid";
		console.log(ctx.imageSmoothingQuality);
		ctx.drawImage(document.getElementById("src"), 0, 0, 10, 10);
		var smooth = ctx.getImageData(4, 5, 1, 1).data;
		console.log(smooth[0] > 0 && smooth[2] > 0);
	`)
	expectLog(t, got,
		"log: true",
		"log: high",
		"log: true")
}

func TestCanvasDOMMatrix(t *testing.T) {
	_, got := runCanvas(t, `<canvas id="c" width="10" height="10"></canvas>`, `
		var ctx = document.getElementById("c").getContext("2d");
		ctx.translate(10, 20);
		ctx.scale(2, 3);
		var m = ctx.getTransform();
		console.log(m instanceof DOMMatrix, m.a, m.d, m.e, m.f, m.is2D, m.isIdentity);

		var m2 = new DOMMatrix("translate(5px, 10px) scale(2)");
		console.log(m2.a, m2.d, m2.e, m2.f);
		var pt = m2.transformPoint({ x: 3, y: 4 });
		console.log(pt.x, pt.y);

		var inv = m2.inverse();
		var orig = inv.transformPoint(pt);
		console.log(Math.round(orig.x), Math.round(orig.y));

		var rot = new DOMMatrix().rotate(90);
		var rp = rot.transformPoint({ x: 1, y: 0 });
		console.log(Math.round(rp.x), Math.round(rp.y));

		var fromArr = new DOMMatrix([1, 0, 0, 1, 7, 8]);
		ctx.setTransform(fromArr);
		console.log(ctx.getTransform().e, ctx.getTransform().f);
	`)
	expectLog(t, got,
		"log: true 2 3 10 20 true false",
		"log: 2 2 5 10",
		"log: 11 18",
		"log: 3 4",
		"log: 0 1",
		"log: 7 8")
}

func TestCanvasImageBitmapAndTransfer(t *testing.T) {
	ts := newTestSession(t, `<canvas id="c" width="6" height="6"></canvas>`)
	ts.run([]Script{{Name: "inline", Source: pixelJS + `
		var off = new OffscreenCanvas(4, 4);
		var octx = off.getContext("2d");
		octx.fillStyle = "#ff0000";
		octx.fillRect(0, 0, 4, 4);

		var bm = off.transferToImageBitmap();
		console.log(bm instanceof ImageBitmap, bm.width, bm.height);
		// OffscreenCanvas bitmap is cleared, but fillStyle is preserved.
		console.log(px(octx, 1, 1), octx.fillStyle);

		var ctx = document.getElementById("c").getContext("2d");
		ctx.drawImage(bm, 1, 1);
		console.log(px(ctx, 2, 2), px(ctx, 0, 0));

		bm.close();
		console.log(bm.width, bm.height);
		try { ctx.drawImage(bm, 0, 0); } catch (e) { console.log(e.name); }
		try { new OffscreenCanvas(0, 0).transferToImageBitmap(); } catch (e) { console.log(e.name); }

		createImageBitmap(document.getElementById("c")).then(function (bm2) {
			console.log("created", bm2 instanceof ImageBitmap, bm2.width, bm2.height);
		});
	`}})
	ts.waitJob(t)
	expectLog(t, ts.logs.String(),
		"log: true 4 4",
		"log: 0,0,0,0 #ff0000",
		"log: 255,0,0,255 0,0,0,0",
		"log: 0 0",
		"log: InvalidStateError",
		"log: InvalidStateError",
		"log: created true 6 6")
}

func TestCanvasBitmapAndDashLimits(t *testing.T) {
	ts := newTestSession(t, `<canvas id="c" width="6" height="6"></canvas>`)
	ts.run([]Script{{Name: "inline", Source: `
		var canvas = document.getElementById("c");
		var ctx = canvas.getContext("2d");
		createImageBitmap(canvas, 0, 0, 8192, 8192).catch(e => console.log(e.name));
		createImageBitmap({data: new Uint8ClampedArray(4)}).catch(e => console.log(e.name));
		createImageBitmap(canvas, 2, 2, -2, -2).then(bm => console.log(bm.width, bm.height));
		try { ctx.setLineDash({length: 65537}); } catch (e) { console.log(e.name); }
		ctx.setLineDash([1e-12, 1e-12]);
		ctx.moveTo(0, 1);
		ctx.lineTo(5, 1);
		console.log(ctx.isPointInStroke(2, 1));
		console.log(Number.isNaN(new DOMMatrix(Array(6)).a));
	`}})
	ts.waitJob(t)
	expectLog(t, ts.logs.String(), "log: RangeError", "log: false", "log: true", "log: RangeError", "log: TypeError", "log: 2 2")
}
