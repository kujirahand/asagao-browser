package css

import "testing"

func TestDetailsDisplay(t *testing.T) {
	doc, cs := compute(t, `<body>
		<details id="closed"><summary id="sum">Title <b id="inb">bold</b></summary><div id="body1">hidden</div></details>
		<details id="opened" open><summary>S</summary><div id="body2">shown</div></details>
		<details open><summary>Outer</summary>
			<details id="inner"><summary id="isum">I</summary><div id="body3">nested hidden</div></details>
		</details>
	</body>`)
	byID := map[string]string{}
	for _, tag := range []string{"div", "summary", "b", "details"} {
		for _, n := range findAll(doc.Body, tag) {
			byID[n.Attr["id"]] = cs.Style(n).Display
		}
	}
	want := map[string]string{
		"body1": "none",  // inside a closed details
		"sum":   "block", // the first summary stays visible
		"inb":   "inline",
		"body2": "block", // open details shows its content
		"body3": "none",  // closed details nested in an open one
		"isum":  "block",
		"inner": "block",
	}
	for id, w := range want {
		if got := byID[id]; got != w {
			t.Errorf("#%s display = %q, want %q", id, got, w)
		}
	}
}

// A details without a summary child renders its contents expanded: there
// is no summary to disclose them with, and no default label is synthesized.
func TestDetailsWithoutSummaryRendersContents(t *testing.T) {
	doc, cs := compute(t, `<body><details id="bare"><div id="barebody">shown</div></details></body>`)
	for _, n := range findAll(doc.Body, "div") {
		if n.Attr["id"] == "barebody" && cs.Style(n).Display == "none" {
			t.Errorf("contents of a summary-less details are hidden; want them rendered")
		}
	}
}
