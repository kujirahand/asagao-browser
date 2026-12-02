//go:build asagao_js

package giobackend

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDisplayToggle is the end-to-end check for Issue #66: CSS
// display:none works statically, and scripts can hide and show
// elements through el.style and el.classList. Page height is the
// observable: a hidden block adds nothing.
func TestDisplayToggle(t *testing.T) {
	height := func(html string) float64 {
		dir := t.TempDir()
		p := filepath.Join(dir, "p.html")
		os.WriteFile(p, []byte(html), 0o644)
		doc, err := LoadHTML(p)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Pages[0].Height
	}
	base := height(`<p>SHOW</p>`)
	hidden := map[string]string{
		"style attribute":    `<div style="display:none">HIDE</div><p>SHOW</p>`,
		"stylesheet class":   `<style>.h{display:none}</style><div class="h">HIDE</div><p>SHOW</p>`,
		"js style":           `<div id="m">HIDE</div><p>SHOW</p><script>document.getElementById('m').style.display = 'none';</script>`,
		"js setAttribute":    `<div id="m">HIDE</div><p>SHOW</p><script>document.getElementById('m').setAttribute('style', 'display:none');</script>`,
		"js classList":       `<style>.h{display:none}</style><div id="m">HIDE</div><p>SHOW</p><script>document.getElementById('m').classList.add('h');</script>`,
		"js classList style": `<div id="m">HIDE</div><p>SHOW</p><script>document.getElementById('m').style.display = 'none';</script>`,
	}
	for name, html := range hidden {
		if h := height(html); h > base+1 {
			t.Errorf("%s: height %.1f, want hidden (base %.1f)", name, h, base)
		}
	}
	shown := map[string]string{
		"js style shows":     `<div id="m" style="display:none">HIDE</div><p>SHOW</p><script>document.getElementById('m').style.display = 'block';</script>`,
		"js classList shows": `<style>.h{display:none}</style><div id="m" class="h">HIDE</div><p>SHOW</p><script>document.getElementById('m').classList.remove('h');</script>`,
	}
	for name, html := range shown {
		if h := height(html); h <= base+1 {
			t.Errorf("%s: height %.1f, want visible (base %.1f)", name, h, base)
		}
	}
}
