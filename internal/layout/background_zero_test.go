package layout

import "testing"

func TestBackgroundSizeZeroPaintsNothing(t *testing.T) {
	uri := solidDataURI(t, 40, 20, "png")
	for _, size := range []string{"0 auto", "auto 0", "0% auto", "0 10pt", "20pt 0"} {
		pages := run(t, `<body style="margin:0"><div style="width:100pt;padding-top:40pt;background-image:url(`+uri+`);background-size:`+size+`"></div></body>`)
		if got := bgItems(pages); len(got) != 0 {
			t.Errorf("background-size:%s emitted %d images, want 0", size, len(got))
		}
	}
}
