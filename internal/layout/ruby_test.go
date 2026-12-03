package layout

import (
	"math"
	"strings"
	"testing"
)

func findItemText(t *testing.T, items []TextItem, s string) TextItem {
	t.Helper()
	for _, it := range items {
		if it.Text == s {
			return it
		}
	}
	t.Fatalf("text %q not found in %v", s, items)
	return TextItem{}
}

func TestRubyAnnotationAboveBase(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby>漢字<rt>かんじ</rt></ruby></p>`, Options{}))
	base := findItemText(t, items, "漢字")
	anno := findItemText(t, items, "かんじ")
	if math.Abs(anno.Size-base.Size*0.5) > 0.6 {
		t.Errorf("annotation size %.1f, want about half of %.1f", anno.Size, base.Size)
	}
	if !(anno.Y < base.Y) {
		t.Errorf("annotation baseline %.1f should be above base baseline %.1f", anno.Y, base.Y)
	}
	baseCenter := base.X + base.Size   // 漢字: two full-width glyphs
	annoCenter := anno.X + anno.Size*1.5 // かんじ: three glyphs
	if math.Abs(baseCenter-annoCenter) > 3 {
		t.Errorf("annotation not centered: base center %.1f, anno center %.1f", baseCenter, annoCenter)
	}
}

func TestRubyGrowsLineHeight(t *testing.T) {
	plain := layoutTable(t, `<p>漢字<br>次の行</p>`, Options{})
	ruby := layoutTable(t, `<p><ruby>漢字<rt>かんじ</rt></ruby><br>次の行</p>`, Options{})
	p2 := findItemText(t, textItems(plain), "次の行")
	r2 := findItemText(t, textItems(ruby), "次の行")
	if !(r2.Y > p2.Y+3) {
		t.Errorf("second line should move down with ruby: plain %.1f, ruby %.1f", p2.Y, r2.Y)
	}
}

func TestRubyRpHidden(t *testing.T) {
	pages := layoutTable(t, `<p><ruby>漢字<rp>(</rp><rt>かんじ</rt><rp>)</rp></ruby></p>`, Options{})
	for _, it := range textItems(pages) {
		if strings.ContainsAny(it.Text, "()") {
			t.Errorf("rp fallback leaked into output: %q", it.Text)
		}
	}
	findItemText(t, textItems(pages), "かんじ")
}

func TestRubyRtc(t *testing.T) {
	pages := layoutTable(t, `<p><ruby>漢字<rtc><rt>かんじ</rt></rtc></ruby></p>`, Options{})
	findItemText(t, textItems(pages), "かんじ")
}

func TestSubSupShiftAndSize(t *testing.T) {
	items := textItems(layoutTable(t, `<p>通常<sub>下</sub>間<sup>上</sup></p>`, Options{}))
	normal := findItemText(t, items, "通常")
	sub := findItemText(t, items, "下")
	sup := findItemText(t, items, "上")
	if !(sub.Size < normal.Size) || !(sup.Size < normal.Size) {
		t.Errorf("sub/sup should be smaller: sub %.1f sup %.1f normal %.1f", sub.Size, sup.Size, normal.Size)
	}
	if !(sub.Y > normal.Y) {
		t.Errorf("sub baseline %.1f should be below normal %.1f", sub.Y, normal.Y)
	}
	if !(sup.Y < normal.Y) {
		t.Errorf("sup baseline %.1f should be above normal %.1f", sup.Y, normal.Y)
	}
}

func TestDelLineThrough(t *testing.T) {
	items := textItems(layoutTable(t, `<p><del>削除</del>と<s>取消</s></p>`, Options{}))
	if it := findItemText(t, items, "削除"); !it.LineThrough {
		t.Errorf("del should be line-through: %+v", it)
	}
	if it := findItemText(t, items, "取消"); !it.LineThrough {
		t.Errorf("s should be line-through: %+v", it)
	}
}

func TestTextDecorationCombined(t *testing.T) {
	it := findItemText(t, textItems(layoutTable(t, `<p><span style="text-decoration: underline line-through">両方</span></p>`, Options{})), "両方")
	if !it.Underline || !it.LineThrough {
		t.Errorf("want underline and line-through: %+v", it)
	}
}

func TestRubyOwnBackground(t *testing.T) {
	p := layoutTable(t, `<p><ruby style="background-color: #00ff00">漢字<rt>かんじ</rt></ruby></p>`, Options{})[0]
	found := false
	for _, it := range p.Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && r.Fill.R == 0 && r.Fill.G == 1 && r.Fill.B == 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("ruby's own background should be painted; items: %v", p.Items)
	}
}

func TestRubyBrBecomesSpace(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby>漢<br>字<rt>かんじ</rt></ruby></p>`, Options{}))
	kan := findItemText(t, items, "漢")
	ji := findItemText(t, items, "字")
	// The <br> degrades to a space: 字 starts after 漢 with a gap
	// (without the space the two would be glued at gap 0). The gap is
	// whatever a space measures in this engine's fonts.
	gap := ji.X - (kan.X + kan.Size)
	if gap <= 0 || gap > kan.Size {
		t.Errorf("br should leave a space-sized gap, got %.2f", gap)
	}
}

func TestMarkHighlight(t *testing.T) {
	p := layoutTable(t, `<p><mark>強調</mark></p>`, Options{})[0]
	found := false
	for _, it := range p.Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && r.Fill.R == 1 && r.Fill.G == 1 && r.Fill.B == 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("mark should paint a yellow background; items: %v", p.Items)
	}
}
