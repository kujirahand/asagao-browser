package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
)

func TestGeneratedContentRendersInBoxOrder(t *testing.T) {
	pages := layoutCanvas(t, `<style>
		p { color: blue }
		#subject::before { content:"[before] "; color: red }
		#subject::after { content:" [" attr(data-value) "]" }
		#decorated::before { display:block; content:""; height:16px; background-color:red }
		#flex { display:flex }
		#flex::before { content:"first" }
		#flex::after { content:"last" }
		#subject span:empty::before { content:"nested" }
	</style><p id="subject" data-value="after"><span></span> original</p>
	<div id="decorated">decoration</div>
	<div id="flex"><span>middle</span></div>`, "")
	var got []string
	foundRedBox := false
	red, _ := css.ParseColor("red")
	for _, page := range pages {
		for _, item := range page.Items {
			switch it := item.(type) {
			case TextItem:
				if word := strings.TrimSpace(it.Text); word != "" {
					got = append(got, word)
					if word == "[before]" && (it.Color != red || it.Source.ID != "subject" || it.Source.Tag != "p") {
						t.Errorf("incorrect style or source for generated text: %+v", it)
					}
				}
			case RectItem:
				if it.Fill != nil && *it.Fill == red && it.H == 12 && it.Source.ID == "decorated" {
					foundRedBox = true
				}
			}
		}
	}
	if all := strings.Join(got, " "); all != "[before] nested original [after] decoration first middle last" {
		t.Errorf("rendered text = %q", all)
	}
	if !foundRedBox {
		t.Error("empty generated block with a height and background was not painted")
	}
}
