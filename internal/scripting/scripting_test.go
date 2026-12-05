package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestCollect(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head>
<script>one()</script>
<script type="text/javascript">two()</script>
<script type="module">moduleCode()</script>
<script type="application/json">{}</script>
<script src="a.js"></script>
<script src="missing.js"></script>
</head><body><script type="">three()</script></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(src string) (string, bool) {
		if src == "a.js" {
			return "fromA()", true
		}
		return "", false
	}
	got := Collect(doc, resolve)
	want := []Script{
		{Source: "one()", Name: "inline"}, {Source: "two()", Name: "inline"}, {Source: "fromA()", Name: "a.js"}, {Source: "three()", Name: "inline"}, {Source: "moduleCode()", Name: "inline", module: true},
	}
	if len(got) != len(want) {
		t.Fatalf("Collect = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Source != want[i].Source || got[i].Name != want[i].Name || got[i].ref == 0 || got[i].module != want[i].module {
			t.Errorf("Collect[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}
