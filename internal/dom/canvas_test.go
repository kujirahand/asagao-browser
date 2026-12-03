package dom

import (
	"strings"
	"testing"
)

func TestCanvasSize(t *testing.T) {
	cases := []struct {
		attrs        map[string]string
		wantW, wantH int
	}{
		{nil, 300, 150},
		{map[string]string{"width": "20", "height": "10"}, 20, 10},
		{map[string]string{"width": " 20 "}, 20, 150},
		{map[string]string{"width": "-1", "height": "x"}, 300, 150},
		{map[string]string{"width": "0"}, 0, 150},
		// The HTML non-negative-integer rules: trailing junk is
		// ignored and a leading '+' is allowed.
		{map[string]string{"width": "300px", "height": "100.5"}, 300, 100},
		{map[string]string{"width": "+42", "height": "7em"}, 42, 7},
		{map[string]string{"width": "99999999999999999999"}, 9999999999, 150},
	}
	for _, c := range cases {
		w, h := CanvasSize(&Node{Tag: "canvas", Attr: c.attrs})
		if w != c.wantW || h != c.wantH {
			t.Errorf("CanvasSize(%v) = %d, %d, want %d, %d", c.attrs, w, h, c.wantW, c.wantH)
		}
	}
}

func TestSerializeOmitsCanvasBitmap(t *testing.T) {
	n := &Node{Tag: "canvas", Attr: map[string]string{"width": "5", CanvasBitmapAttr: "data:image/png;base64,AAAA"}}
	got := Serialize(n)
	if strings.Contains(got, CanvasBitmapAttr) || !strings.Contains(got, `width="5"`) {
		t.Errorf("Serialize = %q", got)
	}
}
