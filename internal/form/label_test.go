package form

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func findTag(n *dom.Node, tag string) *dom.Node {
	for _, c := range n.Children {
		if c.IsText() {
			continue
		}
		if c.Tag == tag {
			return c
		}
		if r := findTag(c, tag); r != nil {
			return r
		}
	}
	return nil
}

func TestLabeledControlDescendant(t *testing.T) {
	doc := parse(t, `<body><label><span>x</span><input type=checkbox id=a></label></body>`)
	got := LabeledControl(doc.Body, findTag(doc.Body, "label"))
	if got == nil || got.Attr["id"] != "a" {
		t.Fatalf("got %v", got)
	}
}

func TestLabeledControlFor(t *testing.T) {
	doc := parse(t, `<body><label for=b><input type=checkbox id=a></label><input type=checkbox id=b></body>`)
	got := LabeledControl(doc.Body, findTag(doc.Body, "label"))
	if got == nil || got.Attr["id"] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestLabeledControlForMissingOrNotLabelable(t *testing.T) {
	doc := parse(t, `<body><label for=zz><input id=a></label><label for=d>y</label><div id=d></div></body>`)
	label := findTag(doc.Body, "label")
	if got := LabeledControl(doc.Body, label); got != nil {
		t.Errorf("missing id: got %v", got)
	}
	var second *dom.Node
	for _, c := range doc.Body.Children {
		if !c.IsText() && c.Tag == "label" && c != label {
			second = c
		}
	}
	if got := LabeledControl(doc.Body, second); got != nil {
		t.Errorf("non-labelable: got %v", got)
	}
}

func TestLabeledControlSkipsHidden(t *testing.T) {
	doc := parse(t, `<body><label><input type=hidden id=h><input id=t></label></body>`)
	got := LabeledControl(doc.Body, findTag(doc.Body, "label"))
	if got == nil || got.Attr["id"] != "t" {
		t.Fatalf("got %v", got)
	}
	doc = parse(t, `<body><label><input type=hidden></label></body>`)
	if got := LabeledControl(doc.Body, findTag(doc.Body, "label")); got != nil {
		t.Errorf("hidden only: got %v", got)
	}
}
