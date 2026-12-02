package giobackend

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// TestCanvasColor checks that Document.Background follows the CSS
// canvas propagation rule: html background wins, then body's, then
// white.
func TestCanvasColor(t *testing.T) {
	load := func(html string) color.NRGBA {
		dir := t.TempDir()
		p := filepath.Join(dir, "p.html")
		os.WriteFile(p, []byte(html), 0o644)
		doc, err := LoadHTML(p)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Background
	}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	cases := map[string]struct {
		html string
		want color.NRGBA
	}{
		"no background": {`<p>x</p>`, white},
		"body style": {
			`<body style="background-color: #336699"><p>x</p>`,
			color.NRGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xff},
		},
		"body stylesheet": {
			`<style>body { background: #228b22 }</style><p>x</p>`,
			color.NRGBA{R: 0x22, G: 0x8b, B: 0x22, A: 0xff},
		},
		// The engine's cascade starts at body, so html rules never
		// apply anywhere (not just here); the body color is used.
		"html background not styled by the engine": {
			`<style>html { background-color: #111111 } body { background-color: #eeeeee }</style><p>x</p>`,
			color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff},
		},
		"transparent html falls through to body": {
			`<style>html { background-color: transparent } body { background-color: #123456 }</style><p>x</p>`,
			color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff},
		},
		"translucent body blends over white": {
			`<body style="background-color: rgba(0, 0, 0, 0.5)"><p>x</p>`,
			color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff},
		},
	}
	for name, c := range cases {
		if got := load(c.html); got != c.want {
			t.Errorf("%s: Background = %v, want %v", name, got, c.want)
		}
	}
}
