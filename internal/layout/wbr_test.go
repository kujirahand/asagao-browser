package layout

import (
	"strings"
	"testing"
)

func TestWbrWrapAndVisibility(t *testing.T) {
	fonts := invoiceFonts(t)
	for _, tc := range []struct {
		name, prefix, width, content string
		wrap                         bool
	}{
		{"wrap", "", "70px", "abcdefgh<wbr>ijklmnop", true},
		{"wide", "", "300px", "abcdefgh<wbr>ijklmnop", false},
		{"hidden", "", "300px", `abcdefgh<wbr style="display:none">ijklmnop`, false},
		{"float", `<div style="float:left;width:710px;height:100px"></div>`, "auto", "abcdefgh<wbr>ijklmnop", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := layoutWithFonts(t, `<body style="margin:0;font-size:16px">`+tc.prefix+`<div style="width:`+tc.width+`">`+tc.content+`</div></body>`, Options{}, fonts)
			var got strings.Builder
			var ys []float64
			for _, item := range pages[0].Items {
				if it, ok := item.(TextItem); ok {
					got.WriteString(it.Text)
					ys = append(ys, it.Y)
				}
			}
			if got.String() != "abcdefghijklmnop" {
				t.Fatalf("text = %q", got.String())
			}
			wrapped := len(ys) > 1 && ys[0] != ys[len(ys)-1]
			if wrapped != tc.wrap {
				t.Errorf("wrapped = %v, positions %v", wrapped, ys)
			}
			if tc.wrap {
				var first strings.Builder
				for _, item := range pages[0].Items {
					if it, ok := item.(TextItem); ok && it.Y == ys[0] {
						first.WriteString(it.Text)
					}
				}
				if first.String() != "abcdefgh" {
					t.Errorf("first line = %q", first.String())
				}
			}
		})
	}
}
