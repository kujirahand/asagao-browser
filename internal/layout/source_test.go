package layout

import (
	"strings"
	"testing"
)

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

const sourceCSSFixture = `<!DOCTYPE html>
<html>
<head>
<style>
.card { background-color: #eeeeee; padding: 4pt }
.card p.msg { color: #112233 }
</style>
</head>
<body>
<div class="card">
<p class="msg">colored</p>
</div>
</body>
</html>
`

func TestItemSourceCSS(t *testing.T) {
	pages := run(t, sourceCSSFixture)
	var gotText, gotRect bool
	for _, it := range pages[0].Items {
		switch it := it.(type) {
		case TextItem:
			if it.Text == "colored" {
				gotText = true
				css := it.Source.CSS
				if !strings.Contains(css, "color") || !strings.Contains(css, ".card p.msg") {
					t.Errorf("colored TextItem Source.CSS = %q, want color from .card p.msg", css)
				}
			}
		case RectItem:
			if it.Fill != nil {
				gotRect = true
				css := it.Source.CSS
				if !strings.Contains(css, "background-color") || !strings.Contains(css, ".card") {
					t.Errorf("card RectItem Source.CSS = %q, want background-color from .card", css)
				}
			}
		}
	}
	if !gotText || !gotRect {
		t.Fatalf("text=%v rect=%v; items = %+v", gotText, gotRect, pages[0].Items)
	}
}
