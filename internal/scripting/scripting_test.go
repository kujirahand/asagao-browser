package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #837: deferred external scripts join the post-classic queue in
// document order, together with module scripts — the two interleave by
// document position, they are not two separate queues. A defer
// attribute on an inline script has no effect, defer is a boolean
// attribute (defer="false" still defers), a nomodule script is skipped
// even with defer, and a deferred script whose src cannot be resolved
// is skipped without disturbing the rest.
func TestCollectDeferOrder837(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head>
<script type="module">mod1()</script>
<script src="defer1.js" defer></script>
<script>one()</script>
<script src="defer2.js" defer=""></script>
<script type="module">mod2()</script>
<script src="plain.js"></script>
<script src="gone.js" defer></script>
<script src="nomod.js" defer nomodule></script>
<script defer>inlineDefer()</script>
<script src="defer3.js" defer="false"></script>
</head><body><script>two()</script></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(src string) (string, bool) {
		switch src {
		case "defer1.js":
			return "defer1()", true
		case "defer2.js":
			return "defer2()", true
		case "defer3.js":
			return "defer3()", true
		case "plain.js":
			return "plain()", true
		case "nomod.js":
			return "nomod()", true
		}
		return "", false
	}
	got := Collect(doc, resolve)
	want := []Script{
		{Source: "one()", Name: "inline"},
		{Source: "plain()", Name: "plain.js"},
		{Source: "inlineDefer()", Name: "inline"},
		{Source: "two()", Name: "inline"},
		{Source: "mod1()", Name: "inline", module: true},
		{Source: "defer1()", Name: "defer1.js"},
		{Source: "defer2()", Name: "defer2.js"},
		{Source: "mod2()", Name: "inline", module: true},
		{Source: "defer3()", Name: "defer3.js"},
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
