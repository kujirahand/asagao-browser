package layout

import "testing"

// ImageItem.Node must be the <img> element the item was laid out for, so
// the viewer can find the items of a lazily loaded image.
func TestImageItemCarriesNode(t *testing.T) {
	uri := testPNGDataURI(t, 40, 20)
	items := imageItems(run(t, `<body><p><img id="pic" src="`+uri+`" style="width:30pt;height:15pt"></p></body>`))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	n := items[0].Node
	if n == nil {
		t.Fatal("ImageItem.Node is nil")
	}
	if n.Tag != "img" || n.Attr["id"] != "pic" {
		t.Errorf("Node = <%s id=%q>, want <img id=\"pic\">", n.Tag, n.Attr["id"])
	}
}
