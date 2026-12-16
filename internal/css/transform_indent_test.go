package css

import "testing"

// Issue #832: text-indent and transform participate in the CSS-wide
// keyword machinery (inherit / initial / unset / all) like every other
// longhand, and a malformed transform value is an invalid declaration
// that leaves an earlier valid one in place, while a well-formed but
// unsupported value replaces it.

func TestTransformKeywordRegistration832(t *testing.T) {
	// all: initial clears both new properties.
	s := varStyle(t, `<style>p { transform: translate(10px, 0); text-indent: 5px; all: initial }</style><p>x</p>`)
	if s.TransformOK {
		t.Error("all: initial left TransformOK set")
	}
	if s.TextIndent != nil {
		t.Errorf("all: initial left TextIndent = %+v", s.TextIndent)
	}
	// unset on the inherited text-indent takes the parent's value.
	s = varStyle(t, `<style>div { text-indent: 20px } p { text-indent: 5px; all: unset }</style><div><p>x</p></div>`)
	if s.TextIndent == nil || s.TextIndent.Value != 20 {
		t.Errorf("all: unset text-indent = %+v, want parent's 20px", s.TextIndent)
	}
	// The inherit keyword works for both.
	s = varStyle(t, `<style>div { text-indent: 20px; transform: translate(3px, 0) } p { text-indent: inherit; transform: inherit }</style><div><p>x</p></div>`)
	if s.TextIndent == nil || s.TextIndent.Value != 20 {
		t.Errorf("text-indent: inherit = %+v, want 20px", s.TextIndent)
	}
	if !s.TransformOK || s.TransformTX == nil || s.TransformTX.Value != 3 {
		t.Errorf("transform: inherit = ok=%v tx=%+v, want translate(3px, 0)", s.TransformOK, s.TransformTX)
	}
}

func TestTransformCascadeValidity832(t *testing.T) {
	// A well-formed but unsupported later value replaces the earlier
	// translation (the computed value is the rotate, which the engine
	// simply does not apply).
	s := varStyle(t, `<style>p { transform: translate(10px, 0) } p { transform: rotate(45deg) }</style><p>x</p>`)
	if s.TransformOK {
		t.Error("rotate() after translate(): TransformOK still set")
	}
	// A malformed later value is an invalid declaration: the earlier
	// translation stands.
	s = varStyle(t, `<style>p { transform: translate(10px, 0) } p { transform: translate(99px } </style><p>x</p>`)
	if !s.TransformOK || s.TransformTX == nil || s.TransformTX.Value != 10 {
		t.Errorf("malformed later transform: ok=%v tx=%+v, want translate(10px, 0) kept", s.TransformOK, s.TransformTX)
	}
	// none is well-formed and clears.
	s = varStyle(t, `<style>p { transform: translate(10px, 0) } p { transform: none }</style><p>x</p>`)
	if s.TransformOK {
		t.Error("transform: none left TransformOK set")
	}
}

func TestTextIndentParseStrict832(t *testing.T) {
	for _, bad := range []string{"10px garbage", "10px 20px", "garbage", ""} {
		if _, ok := parseTextIndent(bad); ok {
			t.Errorf("parseTextIndent(%q) accepted, want invalid", bad)
		}
	}
	for _, good := range []string{"10px", "-99em", "50%", "hanging 10px", "10px each-line"} {
		if _, ok := parseTextIndent(good); !ok {
			t.Errorf("parseTextIndent(%q) rejected, want valid", good)
		}
	}
}
