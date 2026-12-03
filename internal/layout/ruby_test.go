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
	baseCenter := base.X + base.Size     // 漢字: two full-width glyphs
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

// checkRubyPairing checks the Issue #185 segment pairing on a
// two-segment ruby whose annotations are かんじ (over 漢) and じ
// (over 字). The annotations are deliberately asymmetric: with a
// group annotation over the whole 漢字 base, かんじ would sit half a
// segment off 漢, so these checks separate per-segment distribution
// from the old one-group behavior. The font size is raised so that
// separation is larger than the tolerance.
func checkRubyPairing(t *testing.T, src string) {
	t.Helper()
	items := textItems(layoutTable(t, src, Options{}))
	kan := findItemText(t, items, "漢")
	ji := findItemText(t, items, "字")
	kanji := findItemText(t, items, "かんじ")
	jiA := findItemText(t, items, "じ")
	if math.Abs((kan.X+kan.Size/2)-(kanji.X+kanji.Size*1.5)) > 2 {
		t.Errorf("かんじ should be centered over 漢: base center %.1f, anno center %.1f", kan.X+kan.Size/2, kanji.X+kanji.Size*1.5)
	}
	if math.Abs((ji.X+ji.Size/2)-(jiA.X+jiA.Size/2)) > 2 {
		t.Errorf("じ should be centered over 字: base center %.1f, anno center %.1f", ji.X+ji.Size/2, jiA.X+jiA.Size/2)
	}
	if math.Abs(kanji.Y-jiA.Y) > 0.6 {
		t.Errorf("segment annotations should share one baseline: かんじ %.1f, じ %.1f", kanji.Y, jiA.Y)
	}
}

func TestRubySegmentsRbRt(t *testing.T) {
	checkRubyPairing(t, `<p style="font-size: 20pt"><ruby><rb>漢</rb><rb>字</rb><rt>かんじ</rt><rt>じ</rt></ruby></p>`)
}

func TestRubySegmentsInterleaved(t *testing.T) {
	checkRubyPairing(t, `<p style="font-size: 20pt"><ruby>漢<rt>かんじ</rt>字<rt>じ</rt></ruby></p>`)
}

func TestRubySegmentsRbcRtc(t *testing.T) {
	checkRubyPairing(t, `<p style="font-size: 20pt"><ruby><rbc><rb>漢</rb><rb>字</rb></rbc><rtc><rt>かんじ</rt><rt>じ</rt></rtc></ruby></p>`)
}

func TestRubySegmentsFormattedWhitespace(t *testing.T) {
	items := textItems(layoutTable(t, "<p><ruby>\n<rb>漢</rb>\n<rt>かん</rt>\n</ruby></p>", Options{}))
	kan := findItemText(t, items, "漢")
	kanji := findItemText(t, items, "かん")
	if math.Abs((kan.X+kan.Size/2)-(kanji.X+kanji.Size)) > 3 {
		t.Errorf("かん should be centered over 漢 despite formatting whitespace: base center %.1f, anno center %.1f", kan.X+kan.Size/2, kanji.X+kanji.Size)
	}
}

func TestRubyGroupAnnotationSplitRt(t *testing.T) {
	// One base segment with two <rt> elements: the annotations join
	// into one group annotation over the whole base, drawn as two
	// adjacent runs (one per <rt>).
	items := textItems(layoutTable(t, `<p><ruby>漢字<rt>かん</rt><rt>じ</rt></ruby></p>`, Options{}))
	base := findItemText(t, items, "漢字")
	first := findItemText(t, items, "かん")
	second := findItemText(t, items, "じ")
	if !(second.X > first.X) || math.Abs(first.Y-second.Y) > 0.6 {
		t.Errorf("joined annotation runs should sit side by side on one baseline: かん (%.1f, %.1f), じ (%.1f, %.1f)", first.X, first.Y, second.X, second.Y)
	}
	annoCenter := (first.X + second.X + second.Size) / 2
	if math.Abs((base.X+base.Size)-annoCenter) > 3 {
		t.Errorf("joined annotation should be centered over the whole base: base center %.1f, anno center %.1f", base.X+base.Size, annoCenter)
	}
}

func TestRubySegmentAnnoWiderThanBase(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby><rb>漢</rb><rt>かんじ</rt><rb>字</rb><rt>じ</rt></ruby></p>`, Options{}))
	kan := findItemText(t, items, "漢")
	anno := findItemText(t, items, "かんじ")
	// The first segment is as wide as its annotation (three
	// half-size glyphs); both are centered on the segment.
	if math.Abs((kan.X+kan.Size/2)-(anno.X+anno.Size*1.5)) > 3 {
		t.Errorf("wide annotation and its base should share the segment center: base center %.1f, anno center %.1f", kan.X+kan.Size/2, anno.X+anno.Size*1.5)
	}
	ji := findItemText(t, items, "字")
	if ji.X < anno.X+anno.Size*2 {
		t.Errorf("second segment should start after the wide first segment: 字 X %.1f, anno left %.1f", ji.X, anno.X)
	}
}

func TestRubySegmentBaseWithoutAnno(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby><rb>漢</rb><rt>かん</rt><rb>字</rb></ruby></p>`, Options{}))
	findItemText(t, items, "字")
	kanji := findItemText(t, items, "かん")
	kan := findItemText(t, items, "漢")
	if math.Abs((kan.X+kan.Size/2)-(kanji.X+kanji.Size)) > 3 {
		t.Errorf("かん should stay over 漢 when a later segment has no annotation")
	}
}

func TestRubyEmptyRtConsumesSlot(t *testing.T) {
	// An empty <rt> still pairs with its base segment, so じ belongs
	// to 字, not to 漢.
	items := textItems(layoutTable(t, `<p style="font-size: 20pt"><ruby><rb>漢</rb><rb>字</rb><rt></rt><rt>じ</rt></ruby></p>`, Options{}))
	ji := findItemText(t, items, "字")
	jiA := findItemText(t, items, "じ")
	if math.Abs((ji.X+ji.Size/2)-(jiA.X+jiA.Size/2)) > 2 {
		t.Errorf("じ should be centered over 字 when the first rt is empty: base center %.1f, anno center %.1f", ji.X+ji.Size/2, jiA.X+jiA.Size/2)
	}
}

func TestRubyEmptyRbConsumesSlot(t *testing.T) {
	// An empty <rb> still forms a segment, so the second annotation
	// じ pairs with the empty segment and 字 gets none: じ sits
	// entirely before 字.
	items := textItems(layoutTable(t, `<p style="font-size: 20pt"><ruby><rb>漢</rb><rb></rb><rb>字</rb><rt>かん</rt><rt>じ</rt></ruby></p>`, Options{}))
	ji := findItemText(t, items, "字")
	jiA := findItemText(t, items, "じ")
	if jiA.X+jiA.Size/2 >= ji.X {
		t.Errorf("じ should be centered before 字 starts when it pairs with the empty rb segment: じ center %.1f, 字 X %.1f", jiA.X+jiA.Size/2, ji.X)
	}
}

func TestRubyExtraAnnotationOwnSegment(t *testing.T) {
	// More annotations than base segments (with several segments):
	// the extra annotation forms its own segment after the last base.
	items := textItems(layoutTable(t, `<p style="font-size: 20pt"><ruby><rb>漢</rb><rb>字</rb><rt>かん</rt><rt>じ</rt><rt>おまけ</rt></ruby></p>`, Options{}))
	ji := findItemText(t, items, "字")
	extra := findItemText(t, items, "おまけ")
	if extra.X < ji.X {
		t.Errorf("extra annotation should start after the last base segment: おまけ X %.1f, 字 X %.1f", extra.X, ji.X)
	}
}

func TestRubyEmptyRuby(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby></ruby>通常</p>`, Options{}))
	findItemText(t, items, "通常")
}

func TestRubyRtcIgnoresNonRt(t *testing.T) {
	pages := layoutTable(t, `<p><ruby>漢字<rtc>無視<rt>かんじ</rt></rtc></ruby></p>`, Options{})
	for _, it := range textItems(pages) {
		if strings.Contains(it.Text, "無視") {
			t.Errorf("non-rt content inside rtc should be ignored: %q", it.Text)
		}
	}
	findItemText(t, textItems(pages), "かんじ")
}

func TestRubyNested(t *testing.T) {
	items := textItems(layoutTable(t, `<p><ruby><ruby>漢字<rt>かんじ</rt></ruby><rt>グループ</rt></ruby></p>`, Options{}))
	base := findItemText(t, items, "漢字")
	inner := findItemText(t, items, "かんじ")
	outer := findItemText(t, items, "グループ")
	if !(inner.Y < base.Y) {
		t.Errorf("inner annotation baseline %.1f should be above the base baseline %.1f", inner.Y, base.Y)
	}
	if !(outer.Y < inner.Y) {
		t.Errorf("outer annotation baseline %.1f should be above the inner annotation baseline %.1f", outer.Y, inner.Y)
	}
	if math.Abs((base.X+base.Size)-(inner.X+inner.Size*1.5)) > 3 {
		t.Errorf("inner annotation should be centered over the inner base: base center %.1f, anno center %.1f", base.X+base.Size, inner.X+inner.Size*1.5)
	}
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

func TestRubyInnerLink(t *testing.T) {
	pages := layoutTable(t, `<p><ruby><a href="https://example.com">漢字</a><rt>かんじ</rt></ruby></p>`, Options{})
	found := false
	for _, lk := range pages[0].Links {
		if lk.Href == "https://example.com" && lk.W > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("link inside ruby should be emitted; links: %v", pages[0].Links)
	}
}

func TestRubyInnerMarkBackground(t *testing.T) {
	p := layoutTable(t, `<p><ruby><mark>漢字</mark><rt>かんじ</rt></ruby></p>`, Options{})[0]
	found := false
	for _, it := range p.Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && r.Fill.R == 1 && r.Fill.G == 1 && r.Fill.B == 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("mark inside ruby should paint its background; items: %v", p.Items)
	}
}

func TestSupBackgroundFollowsGlyph(t *testing.T) {
	p := layoutTable(t, `<p><sup style="background-color: #ff0000">x</sup></p>`, Options{})[0]
	var fill *RectItem
	var txt *TextItem
	for _, it := range p.Items {
		switch v := it.(type) {
		case RectItem:
			if v.Fill != nil && v.Fill.R == 1 && v.Fill.G == 0 && v.Fill.B == 0 {
				r := v
				fill = &r
			}
		case TextItem:
			if v.Text == "x" {
				tx := v
				txt = &tx
			}
		}
	}
	if fill == nil || txt == nil {
		t.Fatalf("sup background or text missing: %v", p.Items)
	}
	// The fill must cover the raised glyph: its top sits above the
	// glyph's ascent top and its bottom at or below the baseline.
	if fill.Y > txt.Y-0.75*txt.Size {
		t.Errorf("sup background top %.1f does not cover the raised glyph (baseline %.1f, size %.1f)", fill.Y, txt.Y, txt.Size)
	}
	if fill.Y+fill.H < txt.Y {
		t.Errorf("sup background bottom %.1f is above the baseline %.1f", fill.Y+fill.H, txt.Y)
	}
}

func TestRubySupImageShift(t *testing.T) {
	gap := func(src string) float64 {
		pages := layoutTable(t, src, Options{})
		var textY, imgBot float64
		ok := false
		for _, it := range pages[0].Items {
			switch v := it.(type) {
			case TextItem:
				if v.Text == "字" {
					textY = v.Y
				}
			case ImageItem:
				imgBot = v.Y + v.H
				ok = true
			}
		}
		if !ok {
			return -999
		}
		return textY - imgBot
	}
	plain := gap(`<p><ruby>字<img src="stamp.png"><rt>かん</rt></ruby></p>`)
	sup := gap(`<p><ruby>字<sup><img src="stamp.png"></sup><rt>かん</rt></ruby></p>`)
	if plain < -100 || sup < -100 {
		t.Fatalf("images not laid out: plain %.1f sup %.1f", plain, sup)
	}
	// Without sup the image bottom sits on the base baseline; inside
	// sup it is raised by the shift.
	if plain < -0.5 || plain > 0.5 {
		t.Errorf("plain image bottom should sit on the baseline, gap %.2f", plain)
	}
	if sup < 1 {
		t.Errorf("image inside sup in ruby should be raised, gap %.2f", sup)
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
