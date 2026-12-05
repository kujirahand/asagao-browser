package dom

import (
	"strings"
	"testing"
)

func TestSerializeElementsAttributesText(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><body><div id="a" class="x&amp;y"><p>1 &lt; 2 &amp; 3</p><span title='say "hi"'>t</span></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	got := Serialize(doc.Body)
	want := `<body><div class="x&amp;y" id="a"><p>1 &lt; 2 &amp; 3</p><span title="say &quot;hi&quot;">t</span></div></body>`
	if got != want {
		t.Errorf("Serialize =\n%s\nwant\n%s", got, want)
	}
}

func TestSerializeVoidElements(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<body><p>a<br>b<img src="x.png" alt="i"></p><hr><input type="text" name="q"></body>`))
	if err != nil {
		t.Fatal(err)
	}
	got := Serialize(doc.Body)
	for _, bad := range []string{"</br>", "</img>", "</hr>", "</input>"} {
		if strings.Contains(got, bad) {
			t.Errorf("void element has an end tag %s: %s", bad, got)
		}
	}
	for _, want := range []string{`<br>`, `<img alt="i" src="x.png">`, `<hr>`, `<input name="q" type="text">`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestSerializeDeterministicAndNested(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<body><ul><li data-b="2" data-a="1">one<ul><li>two</li></ul></li></ul></body>`))
	if err != nil {
		t.Fatal(err)
	}
	first := Serialize(doc.Body)
	for i := 0; i < 20; i++ {
		if again := Serialize(doc.Body); again != first {
			t.Fatalf("output changed between calls:\n%s\n%s", first, again)
		}
	}
	want := `<body><ul><li data-a="1" data-b="2">one<ul><li>two</li></ul></li></ul></body>`
	if first != want {
		t.Errorf("Serialize =\n%s\nwant\n%s", first, want)
	}
}

func TestRootOf(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><body><p>x</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	root := RootOf(doc.Body)
	if root == nil || root.Tag != "html" {
		t.Fatalf("RootOf(body) = %+v, want the html element", root)
	}
	if got := Serialize(root); !strings.HasPrefix(got, "<html>") || !strings.Contains(got, "<body><p>x</p></body>") {
		t.Errorf("unexpected root serialization: %s", got)
	}
	if RootOf(nil) != nil {
		t.Error("RootOf(nil) should be nil")
	}
}

func TestSerializeRawTextAndNil(t *testing.T) {
	if Serialize(nil) != "" {
		t.Error("Serialize(nil) should be empty")
	}
	n := &Node{Tag: "style", Attr: map[string]string{}}
	n.Children = []*Node{{Text: "a>b{}", Parent: n}}
	if got := Serialize(n); got != "<style>a>b{}</style>" {
		t.Errorf("style = %q", got)
	}
}

// Issue #421: comment nodes serialize as <!--data-->.
func TestSerializeComment421(t *testing.T) {
	n := &Node{Tag: "div", Attr: map[string]string{}}
	c := &Node{Tag: "#comment", Text: "note", Parent: n}
	n.Children = []*Node{c}
	if got := Serialize(n); got != "<div><!--note--></div>" {
		t.Errorf("got %q", got)
	}
}
