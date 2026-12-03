//go:build browser

package viewer

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// submitClick は送信ボタン（input type=submit / image、button 要素）のクリック対象です。
type submitClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildSubmitClicks は全ページの Controls から、フォームを送信できる部品を集めます。
// disabled な部品と、type=button / reset のボタンは対象にしません。
func buildSubmitClicks(doc *giobackend.Document) []*submitClick {
	var out []*submitClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if form.IsSubmitButton(c.Node) && !form.Disabled(c.Node) {
				out = append(out, &submitClick{click: new(gesture.Click), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// errUnsupportedSubmit は、ビューアがまだ送れない送信（http(s) 以外の URL、
// method=dialog など）です。
var errUnsupportedSubmit = errors.New("unsupported submission")

// submitRequest は、ボタン btn のクリックで起きる送信を netload.Request にします。
// click は input type=image のときのクリック位置（部品の左上が原点、pt）です。
// 送れないときは errUnsupportedSubmit を包んだエラーを返します。
func (st *browserState) submitRequest(btn *dom.Node, click image.Point) (netload.Request, error) {
	if !form.IsSubmitButton(btn) || form.Disabled(btn) {
		return netload.Request{}, fmt.Errorf("%w: not a submit button", errUnsupportedSubmit)
	}
	doc := st.page.doc.DOM
	f := form.Owner(doc, btn)
	if f == nil {
		return netload.Request{}, fmt.Errorf("%w: button has no form", errUnsupportedSubmit)
	}
	edits := st.collectEdits()
	// Live checkbox and select state is already stored on the DOM. The
	// widget snapshot can be stale after a click or submit handler runs.
	edits.Checked, edits.Selected = nil, nil
	if btn.Tag == "input" && strings.EqualFold(strings.TrimSpace(btn.Attr["type"]), "image") {
		edits.Click = map[*dom.Node]form.Point{btn: {X: click.X, Y: click.Y}}
	}
	sub, err := form.Build(doc, st.page.loc, f, btn, edits)
	if err != nil {
		if errors.Is(err, form.ErrDialog) {
			return netload.Request{}, fmt.Errorf("%w: %v", errUnsupportedSubmit, err)
		}
		return netload.Request{}, err
	}
	// The internal bookmarks page may submit its rename form back to
	// itself (Issue #238); every other non-http(s) target is refused.
	// The target must be exactly the bookmarks page (a query is fine);
	// a mere prefix such as asagao:bookmarksX does not qualify.
	internal := false
	if st.page.loc == bookmarksPageLoc {
		if u, err := url.Parse(sub.URL); err == nil {
			internal = giobackend.IsBookmarksPage(u)
		}
	}
	if !internal && !strings.HasPrefix(sub.URL, "http://") && !strings.HasPrefix(sub.URL, "https://") {
		return netload.Request{}, fmt.Errorf("%w: %s", errUnsupportedSubmit, sub.URL)
	}
	if sub.Method == "GET" {
		return netload.Request{URL: sub.URL}, nil
	}
	if internal {
		return netload.Request{}, fmt.Errorf("%w: %s", errUnsupportedSubmit, sub.URL)
	}
	return netload.Request{Method: sub.Method, URL: sub.URL, Body: sub.Body, ContentType: sub.ContentType}, nil
}

// pollSubmits はクリックされた送信ボタンの送信を組み立てます。送れるものが
// あれば、その Request を返します。
func (st *browserState) pollSubmits(gtx layout.Context) (netload.Request, bool) {
	var out netload.Request
	var found bool
	for _, c := range st.submits {
		for {
			ev, ok := c.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind != gesture.KindClick || found {
				continue
			}
			st.buttonFlashNode, st.buttonFlashAt = c.ctrl.Node, gtx.Now
			// ev.Position はページ座標（pt）。部品の左上を原点にそろえる。
			pos := image.Pt(ev.Position.X-round(c.ctrl.X), ev.Position.Y-round(c.ctrl.Y))
			if req, ok := st.trySubmit(c.ctrl.Node, pos); ok {
				out, found = req, true
			}
		}
	}
	return out, found
}

// trySubmit は送信ボタン btn のクリックによる送信を組み立てます。JS の click と
// submit を先に配送し、preventDefault されたときや送れないときは false を返します。
// pos は input type=image のクリック位置（部品の左上が原点、pt）です。
func (st *browserState) trySubmit(btn *dom.Node, pos image.Point) (netload.Request, bool) {
	if st.page.parsed != nil {
		sess := st.page.parsed.Session
		if _, prevented := sess.DispatchClick(btn); prevented {
			fmt.Printf("SUBMIT PREVENTED BY JS (click) name=%q\n", btn.Attr["name"])
			return netload.Request{}, false
		}
		if f := form.Owner(st.page.doc.DOM, btn); f != nil && sess.DispatchSubmit(f) {
			fmt.Printf("SUBMIT PREVENTED BY JS name=%q\n", btn.Attr["name"])
			return netload.Request{}, false
		}
	}
	if form.Owner(st.page.doc.DOM, btn) == nil {
		return netload.Request{}, false
	}
	req, err := st.submitRequest(btn, pos)
	if err != nil {
		fmt.Printf("SUBMIT SKIPPED name=%q: %v\n", btn.Attr["name"], err)
		return netload.Request{}, false
	}
	method := req.Method
	if method == "" {
		method = "GET"
	}
	fmt.Printf("SUBMIT %s %q\n", method, req.URL)
	return req, true
}

// layoutSubmits は page 番号のページの送信ボタンにクリック対象を置きます。
// ページ座標系（pt）に拡大をかけた中で呼ぶこと。
func (st *browserState) layoutSubmits(gtx layout.Context, page int) {
	for _, c := range st.submits {
		if c.page != page {
			continue
		}
		ct := c.ctrl
		r := image.Rect(round(ct.X), round(ct.Y), round(ct.X+ct.W), round(ct.Y+ct.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
		st.drawButtonFeedback(gtx, ct.Node, clip.Rect(r), c.click.Pressed())
	}
}
