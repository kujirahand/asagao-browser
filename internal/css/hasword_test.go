package css

import (
	"strings"
	"testing"
)

// Issue #658: hasWord must agree with a strings.Fields membership test on
// every input, including unicode whitespace and empty strings.
func TestHasWordMatchesFields(t *testing.T) {
	cases := []string{
		"", " ", "a", "a b", " a  b ", "a\tb\nc\rd\fe", "aa ab ba",
		"a\u00a0b", "foo bar-baz qux", "日本語 テスト", "x",
		"a\vb", "a\u2003b", "a\u3000b", "a\xffb", "\u00a0", "a\u0085b",
	}
	wants := []string{"", "a", "b", "aa", "ab", "ba", "bar-baz", "日本語", "テスト", "x", "y", "a b", "a\xffb"}
	for _, s := range cases {
		fields := strings.Fields(s)
		for _, w := range wants {
			want := false
			for _, f := range fields {
				if f == w {
					want = true
				}
			}
			if got := hasWord(s, w); got != want {
				t.Errorf("hasWord(%q, %q) = %v, want %v (fields %q)", s, w, got, want, fields)
			}
		}
	}
}

func TestClassesMatch(t *testing.T) {
	tests := []struct {
		have  string
		wants []string
		want  bool
	}{
		{"a b c", []string{"a"}, true},
		{"a b c", []string{"a", "c"}, true},
		{"a b c", []string{"a", "d"}, false},
		{"a b c", []string{"c", "a"}, true},
		{"", []string{"a"}, false},
		{"aa ab", []string{"a"}, false},
		{"x  y\tz", []string{"x", "y", "z"}, true},
		{"dup dup", []string{"dup"}, true},
	}
	for _, tc := range tests {
		if got := classesMatch(tc.have, tc.wants); got != tc.want {
			t.Errorf("classesMatch(%q, %q) = %v, want %v", tc.have, tc.wants, got, tc.want)
		}
	}
}

// The bitmask path covers up to 64 wanted classes; 65 or more falls back
// to per-class scans. Both must agree.
func TestClassesMatchBoundary(t *testing.T) {
	var wants []string
	var have []string
	for i := 0; i < 65; i++ {
		w := "c" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		wants = append(wants, w)
		have = append(have, w)
	}
	joined := ""
	for _, h := range have {
		joined += h + " "
	}
	if !classesMatch(joined, wants[:64]) {
		t.Errorf("64 wants: got false, want true")
	}
	// 64 wants with the last one missing: the all-ones mask must not match.
	joinedMinusLast := ""
	for _, h := range have[:63] {
		joinedMinusLast += h + " "
	}
	if !classesMatch(joinedMinusLast, wants[:63]) {
		t.Errorf("63 wants all present: got false, want true")
	}
	if classesMatch(joinedMinusLast, wants[:64]) {
		t.Errorf("64 wants, last missing: got true, want false")
	}
	// Unicode whitespace separates words for classesMatch too.
	if !classesMatch("a\u00a0b\u3000c", []string{"a", "b", "c"}) {
		t.Errorf("unicode-separated classes: got false, want true")
	}
	if !classesMatch(joined, wants) {
		t.Errorf("65 wants: got false, want true")
	}
	if classesMatch(joined, append(wants, "missing")) {
		t.Errorf("65 wants + missing: got true, want false")
	}
}
