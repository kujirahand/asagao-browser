package layout

import "testing"

const sourceFixture = `<!DOCTYPE html>
<html>
<body>
<div id="box" style="background-color:#ccc;padding:4pt">
<p id="x">hello</p>
</div>
<p>plain</p>
</body>
</html>
`

func TestItemSource(t *testing.T) {
	pages := run(t, sourceFixture)
	var gotText, gotRect, gotPlain bool
	for _, it := range pages[0].Items {
		switch it := it.(type) {
		case TextItem:
			if it.Text == "hello" {
				gotText = true
				s := it.Source
				if s.Line != 5 || s.Tag != "p" || s.ID != "x" || s.Path != "/html/body/div[1]/p[1]" {
					t.Errorf("hello Source = %+v", s)
				}
			}
			if it.Text == "plain" {
				gotPlain = true
				s := it.Source
				if s.Line != 7 || s.ID != "" || s.Path != "/html/body/p[1]" {
					t.Errorf("plain Source = %+v", s)
				}
			}
		case RectItem:
			if it.Fill != nil {
				gotRect = true
				s := it.Source
				if s.Line != 4 || s.Tag != "div" || s.ID != "box" || s.Path != "/html/body/div[1]" {
					t.Errorf("background rect Source = %+v", s)
				}
			}
		}
	}
	if !gotText || !gotRect || !gotPlain {
		t.Fatalf("text=%v rect=%v plain=%v; items = %+v", gotText, gotRect, gotPlain, pages[0].Items)
	}
}
