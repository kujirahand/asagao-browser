// Issue #662 stage 3 PR-2: block-axis containment for container-type: size.

package layout

import (
	"fmt"
	"strings"
	"testing"
)

func TestBlockContainAutoHeightCollapses(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="container-type:size;padding:10px;background:#f00"><div style="height:30px;background:#00f"></div></div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "container height", got[0].H, 20*0.75)
	posNear(t, "child height", got[1].H, 30*0.75)
}

func TestBlockContainMinHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="container-type:size;min-height:200px;background:#f00"><div style="height:30px"></div></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "container height", got[0].H, 200*0.75)
}

func TestBlockContainSpecifiedHeightQueries(t *testing.T) {
	tests := []struct {
		threshold string
		want      float64
	}{
		{"150px", 200 * 0.75},
		{"250px", 50 * 0.75},
	}
	for _, tt := range tests {
		t.Run(tt.threshold, func(t *testing.T) {
			got := cq2Width(t, `<style>
.c { container-type:size; height:200px }
.b { width:50px; background:#f00 }
@container (min-height: `+tt.threshold+`) { .b { width:200px } }
</style><div class="c"><div class="b">A</div></div>`)
			posNear(t, "box width", got, tt.want)
		})
	}
}

func TestBlockContainHeightZeroQueries(t *testing.T) {
	tests := []struct {
		condition string
		want      float64
	}{
		{"(max-height: 100px)", 200 * 0.75},
		{"(min-height: 1px)", 50 * 0.75},
	}
	for _, tt := range tests {
		t.Run(tt.condition, func(t *testing.T) {
			got := cq2Width(t, `<style>
.c { container-type:size }
.b { width:50px; background:#f00 }
@container `+tt.condition+` { .b { width:200px } }
</style><div class="c"><div class="b">A</div></div>`)
			posNear(t, "box width", got, tt.want)
		})
	}
}

func TestBlockContainInlineSizeInheritsOuterHeight(t *testing.T) {
	tests := []struct {
		name      string
		outer     string
		condition string
	}{
		{"specified outer height", "height:200px", "(min-height: 150px)"},
		{"auto outer height", "", "(max-height: 100px)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cq2Width(t, `<style>
.o { container-type:size; `+tt.outer+` }
.i { container-type:inline-size }
.b { width:50px; background:#f00 }
@container `+tt.condition+` { .b { width:200px } }
</style><div class="o"><div class="i"><div class="b">A</div></div></div>`)
			posNear(t, "box width", got, 200*0.75)
		})
	}
}

func TestBlockContainRangeSyntax(t *testing.T) {
	tests := []struct {
		condition string
		want      float64
	}{
		{"(height < 300px)", 200 * 0.75},
		{"(height < 100px)", 50 * 0.75},
		{"(block-size >= 250px)", 50 * 0.75},
		{"(100px <= block-size <= 200px)", 200 * 0.75},
	}
	for _, tt := range tests {
		t.Run(tt.condition, func(t *testing.T) {
			got := cq2Width(t, `<style>
.c { container-type:size; height:200px }
.b { width:50px; background:#f00 }
@container `+tt.condition+` { .b { width:200px } }
</style><div class="c"><div class="b">A</div></div>`)
			posNear(t, "box width", got, tt.want)
		})
	}
}

func TestBlockContainFlexItemMeasuredHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex"><div style="container-type:size;padding:5px;background:#f00"><div style="height:90px"></div></div></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "size item height", got[0].H, 10*0.75)
}

func TestBlockContainPagination(t *testing.T) {
	var src strings.Builder
	src.WriteString(`<body style="margin:0"><div style="container-type:size">`)
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&src, `<div style="height:100px">LINE%02d</div>`, i)
	}
	src.WriteString(`</div></body>`)

	pages := run(t, src.String())
	if len(pages) < 3 {
		t.Fatalf("pages = %d, want at least 3", len(pages))
	}
	if !strings.Contains(blockContainPageText(pages[0]), "LINE00") {
		t.Error("first page does not contain LINE00")
	}
	if !strings.Contains(blockContainPageText(pages[len(pages)-1]), "LINE39") {
		t.Error("last page does not contain LINE39")
	}
}

func TestBlockContainFlexStretchHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex"><div style="container-type:size;width:30px;background:#f00"><div style="height:90px"></div></div><div style="height:50px;width:10px;background:#00f"></div></div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "stretched item height", got[0].H, 50*0.75)
	posNear(t, "sibling height", got[1].H, 50*0.75)
}

func TestBlockContainFlexStretchQuery(t *testing.T) {
	got := cq2Fills(t, `<style>
.f { display:flex }
.c { container-type:size; width:100px; background:#f00 }
.b { width:50px; background:#00f }
@container (min-height: 40px) { .b { width:200px } }
</style><div class="f"><div class="c"><div style="height:90px"></div><div class="b">A</div></div><div style="height:50px;width:10px"></div></div>`)
	if len(got) != 2 {
		t.Fatalf("fills = %v, want 2", got)
	}
	posNear(t, "container width", got[0], 100*0.75)
	posNear(t, "queried box width", got[1], 200*0.75)
}

func blockContainPageText(page *Page) string {
	var b strings.Builder
	for _, item := range page.Items {
		if text, ok := item.(TextItem); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}
