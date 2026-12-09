package css

import (
	"math"
	"reflect"
	"testing"
)

func fontStyleOf(t *testing.T, html, tag string) *Style {
	t.Helper()
	doc, cs := compute(t, html)
	return cs.Style(find(doc.Body, tag))
}

func fnear(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestFontShorthandFull(t *testing.T) {
	s := fontStyleOf(t, `<p style='font: italic bold 14px/1.5 "Helvetica Neue", sans-serif'>x</p>`, "p")
	if s.FontStyle != "italic" || s.FontWeight != 700 {
		t.Errorf("style/weight = %q/%d", s.FontStyle, s.FontWeight)
	}
	if !fnear(s.FontSize.Value, 10.5) {
		t.Errorf("size = %v pt, want 10.5", s.FontSize.Value)
	}
	if !fnear(s.LineHeight, 1.5) {
		t.Errorf("line-height = %v, want 1.5", s.LineHeight)
	}
	if want := []string{"Helvetica Neue", "sans-serif"}; !reflect.DeepEqual(s.FontFamily, want) {
		t.Errorf("family = %v, want %v", s.FontFamily, want)
	}
}

func TestFontShorthandMinimalAndReset(t *testing.T) {
	s := fontStyleOf(t, `<p style="font: 12px serif">x</p>`, "p")
	if !fnear(s.FontSize.Value, 9) || s.FontWeight != 400 || s.FontStyle != "normal" ||
		!reflect.DeepEqual(s.FontFamily, []string{"serif"}) {
		t.Errorf("minimal: %+v", s)
	}
	// font resets an earlier weight, style and line-height.
	s = fontStyleOf(t, `<p style="font-weight: bold; font-style: italic; line-height: 2; font: 12px serif">x</p>`, "p")
	if s.FontWeight != 400 || s.FontStyle != "normal" || s.LineHeight != 0 {
		t.Errorf("reset: weight %d style %q lh %v", s.FontWeight, s.FontStyle, s.LineHeight)
	}
	// A later longhand wins over the shorthand.
	s = fontStyleOf(t, `<p style="font: 12px serif; font-weight: bold">x</p>`, "p")
	if s.FontWeight != 700 {
		t.Errorf("later font-weight: %d", s.FontWeight)
	}
	// The shorthand does not reset an unrelated inherited value from the parent
	// when it is itself valid, but it overrides inherited weight.
	s = fontStyleOf(t, `<div style="font-weight: bold"><p style="font: 12px serif">x</p></div>`, "p")
	if s.FontWeight != 400 {
		t.Errorf("inherited weight not reset: %d", s.FontWeight)
	}
}

func TestFontShorthandRelativeSize(t *testing.T) {
	s := fontStyleOf(t, `<div style="font-size: 20px"><p style="font: 0.5em monospace">x</p></div>`, "p")
	if !fnear(s.FontSize.Value, 7.5) {
		t.Errorf("size = %v pt, want 7.5 (10px)", s.FontSize.Value)
	}
}

func TestFontSizeUnitlessZero(t *testing.T) {
	// A unitless 0 is a valid length: it overrides the inherited size.
	s := fontStyleOf(t, `<div style="font-size: 20px"><p style="font-size: 0">x</p></div>`, "p")
	if s.FontSize.Value != 0 {
		t.Errorf("font-size: 0 -> %v pt, want 0", s.FontSize.Value)
	}
	// A unitless non-zero number is invalid and leaves the inherited size.
	s = fontStyleOf(t, `<div style="font-size: 20px"><p style="font-size: 12">x</p></div>`, "p")
	if !fnear(s.FontSize.Value, 15) {
		t.Errorf("font-size: 12 -> %v pt, want inherited 15", s.FontSize.Value)
	}
}

func TestFontShorthandKeywordSize(t *testing.T) {
	s := fontStyleOf(t, `<p style="font: small-caps medium/1.2 serif">x</p>`, "p")
	if !fnear(s.FontSize.Value, 12) || !fnear(s.LineHeight, 1.2) {
		t.Errorf("size %v lh %v", s.FontSize.Value, s.LineHeight)
	}
}

func TestFontShorthandNumericWeight(t *testing.T) {
	s := fontStyleOf(t, `<p style="font: 300 16px sans-serif">x</p>`, "p")
	if s.FontWeight != 300 || !fnear(s.FontSize.Value, 12) {
		t.Errorf("weight %d size %v", s.FontWeight, s.FontSize.Value)
	}
}

func TestFontShorthandSpacedLineHeight(t *testing.T) {
	s := fontStyleOf(t, `<p style="font: 12px / 1.5 serif">x</p>`, "p")
	if !fnear(s.LineHeight, 1.5) || !reflect.DeepEqual(s.FontFamily, []string{"serif"}) {
		t.Errorf("lh %v family %v", s.LineHeight, s.FontFamily)
	}
}

func TestFontShorthandLengthLineHeight(t *testing.T) {
	s := fontStyleOf(t, `<p style="font: 12px/18px serif">x</p>`, "p")
	if s.LineHeight != 0 || !fnear(s.LineHeightPt, 13.5) {
		t.Errorf("lh %v pt %v, want 0 / 13.5", s.LineHeight, s.LineHeightPt)
	}
}

func TestFontShorthandInvalid(t *testing.T) {
	base := fontStyleOf(t, `<p style="font-weight: bold; font-size: 20px; font-family: Foo">x</p>`, "p")
	for _, v := range []string{"serif", "12px", "menu", "caption", "bogus 12px serif", "12px/ serif",
		"italic italic 12px serif", "bold 700 12px serif", "300 700 12px serif"} {
		s := fontStyleOf(t, `<p style="font-weight: bold; font-size: 20px; font-family: Foo; font: `+v+`">x</p>`, "p")
		if s.FontWeight != base.FontWeight || s.FontSize != base.FontSize ||
			!reflect.DeepEqual(s.FontFamily, base.FontFamily) || s.FontStyle != base.FontStyle {
			t.Errorf("font: %s changed the style: %+v", v, s)
		}
	}
}

func TestFontShorthandCalcSize(t *testing.T) {
	// A slash inside calc() is division, not the line-height separator.
	s := fontStyleOf(t, `<p style="font: calc(32px / 2) serif">x</p>`, "p")
	if !fnear(s.FontSize.Value, 12) || len(s.FontFamily) != 1 || s.FontFamily[0] != "serif" {
		t.Errorf("calc size = %v family = %v, want 12pt [serif]", s.FontSize.Value, s.FontFamily)
	}
	s = fontStyleOf(t, `<p style="font: calc(32px / 2)/1.5 serif">x</p>`, "p")
	if !fnear(s.FontSize.Value, 12) || !fnear(s.LineHeight, 1.5) {
		t.Errorf("calc size/lh = %v/%v, want 12pt/1.5", s.FontSize.Value, s.LineHeight)
	}
}

func TestFontShorthandQuotedCommaFamily(t *testing.T) {
	s := fontStyleOf(t, `<p style='font: 12px "A,B", serif'>x</p>`, "p")
	if want := []string{"A,B", "serif"}; !reflect.DeepEqual(s.FontFamily, want) {
		t.Errorf("family = %q, want %q", s.FontFamily, want)
	}
	// The longhand shares parseFontFamily, so it is fixed with it.
	s = fontStyleOf(t, `<p style='font-family: "A,B", serif'>x</p>`, "p")
	if want := []string{"A,B", "serif"}; !reflect.DeepEqual(s.FontFamily, want) {
		t.Errorf("longhand family = %q, want %q", s.FontFamily, want)
	}
}

func TestFontShorthandEscapedQuoteFamily(t *testing.T) {
	s := fontStyleOf(t, `<p style='font: 12px "A\"B", serif'>x</p>`, "p")
	if want := []string{`A"B`, "serif"}; !reflect.DeepEqual(s.FontFamily, want) {
		t.Errorf("family = %q, want %q", s.FontFamily, want)
	}
}

func TestFontShorthandMalformedFamilyTail(t *testing.T) {
	for _, v := range []string{"12px serif / bogus", "12px serif,", "12px , serif", "12px serif,, sans-serif"} {
		if _, ok := parseFont(v); ok {
			t.Errorf("font: %s accepted, want invalid", v)
		}
	}
	// A slash inside a quoted family name is part of the name.
	if _, ok := parseFont(`12px "A/B"`); !ok {
		t.Error(`font: 12px "A/B" rejected, want valid`)
	}
}

func TestFontShorthandUnterminatedFamily(t *testing.T) {
	s := fontStyleOf(t, `<p style="font-weight: bold; font: 12px 'Helvetica Neue">x</p>`, "p")
	if len(s.FontFamily) != 0 || s.FontWeight != 700 {
		t.Errorf("unterminated string was applied: family=%q weight=%d", s.FontFamily, s.FontWeight)
	}
}

func TestFontValueCheck(t *testing.T) {
	for v, want := range map[string]bool{
		`12px serif`: true, `italic bold 14px/1.5 "A B", serif`: true,
		`serif`: false, `12px`: false, `menu`: false,
	} {
		if got := supported["font"](v); got != want {
			t.Errorf("supported font(%q) = %v, want %v", v, got, want)
		}
	}
}
