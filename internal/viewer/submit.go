//go:build browser

package viewer

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// submitClick は送信ボタン（input type=submit / image、button 要素）のクリック対象です。
type submitClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildSubmitClicks は全ページの Controls から、フォームを送信できる部品を集めます。
// disabled な部品と、type=button / reset のボタンは対象にしません。
// reuse は前回の対象の gesture.Click をノード引きで引き継ぐためのものです
// （nil 可。reusedClick 参照）。
func buildSubmitClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*submitClick {
	reuse = clickMemo(reuse)
	var out []*submitClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if form.IsSubmitButton(c.Node) && !form.Disabled(c.Node) {
				out = append(out, &submitClick{click: reusedClick(reuse, c.Node), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// errUnsupportedSubmit は、ビューアがまだ送れない送信（http(s) 以外の URL、
// method=dialog など）です。本体は internal/browser へ共通化され、これは
// その公開エラーの別名です（Issue #287）。
var errUnsupportedSubmit = browser.ErrUnsupportedSubmit

// submitRequest は、ボタン btn のクリックで起きる送信を netload.Request にします。
// click は input type=image のときのクリック位置（部品の左上が原点、pt）です。
// 送れないときは errUnsupportedSubmit を包んだエラーを返します。
// 組み立て本体は internal/browser.SubmitRequest（Issue #287 で共通化）。
func (st *browserState) submitRequest(btn *dom.Node, click image.Point) (netload.Request, error) {
	edits := st.collectEdits()
	// Live checkbox and select state is already stored on the DOM. The
	// widget snapshot can be stale after a click or submit handler runs.
	edits.Checked, edits.Selected = nil, nil
	return browser.SubmitRequest(st.page.doc.DOM, st.page.loc, btn, edits, click)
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
		if sess.InFrame(btn) {
			// A submit button inside a frame: the click was
			// delivered to the frame's session above, but building
			// the submission against the top document could pick
			// up an unrelated form here (a form= attribute naming
			// a top-document form). Frame form submission is not
			// supported yet (Issue #819).
			return netload.Request{}, false
		}
		if f := form.Owner(st.page.doc.DOM, btn); f != nil && sess.DispatchSubmit(f) {
			fmt.Printf("SUBMIT PREVENTED BY JS name=%q\n", btn.Attr["name"])
			return netload.Request{}, false
		}
	}
	return st.buildButtonSubmit(btn, pos)
}

// buildButtonSubmit は送信ボタン btn の送信を、JS のイベントを配送せずに
// 組み立てます。trySubmit の後半で、requestSubmit(submitter) も使います。
func (st *browserState) buildButtonSubmit(btn *dom.Node, pos image.Point) (netload.Request, bool) {
	if form.Owner(st.page.doc.DOM, btn) == nil {
		return netload.Request{}, false
	}
	req, err := st.submitRequest(btn, pos)
	if err != nil {
		fmt.Printf("SUBMIT SKIPPED name=%q: %v\n", btn.Attr["name"], err)
		return netload.Request{}, false
	}
	st.pendingSubmitTarget = st.submitTargetName(btn)
	method := req.Method
	if method == "" {
		method = "GET"
	}
	fmt.Printf("SUBMIT %s %q\n", method, req.URL)
	return req, true
}

// pollImplicitSubmit は pollEdits が記録した Enter を取り出し、暗黙送信を試みます
// (Issue #522)。
func (st *browserState) pollImplicitSubmit() (netload.Request, bool) {
	n := st.pendingImplicitSubmit
	st.pendingImplicitSubmit = nil
	if n == nil {
		return netload.Request{}, false
	}
	return st.tryImplicitSubmit(n)
}

// blocksImplicitSubmit は、フォームに複数あると暗黙送信を止めるフィールドか
// どうかを返します（HTML 標準の implicit submission）。不明な type は text 扱いです。
func blocksImplicitSubmit(n *dom.Node) bool {
	if n.Tag != "input" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
	case "submit", "image", "button", "reset", "checkbox", "radio", "hidden", "file", "range", "color":
		return false
	}
	return true
}

// tryImplicitSubmit は、テキストフィールド n で Enter を押したときの送信です。
// 先に JS へ keydown を配送し、preventDefault されたら送りません。keyup は
// 送信を組み立てた後に配送します（ブラウザの順序: keydown → click/submit →
// keyup）。デフォルトボタン（文書順で最初の送信ボタン）があればそのクリック
// として扱いますが、そのボタンが disabled なら何もしません。デフォルト
// ボタンが無ければ、n のフォームのブロックフィールドが1つだけのときだけ
// submitter 無しで送信します。
func (st *browserState) tryImplicitSubmit(n *dom.Node) (netload.Request, bool) {
	if form.Disabled(n) {
		return netload.Request{}, false
	}
	root := st.page.doc.DOM
	f := form.Owner(root, n)
	if f == nil {
		return netload.Request{}, false
	}
	var sess *scripting.Session
	if st.page.parsed != nil {
		sess = st.page.parsed.Session
	}
	keyData := scripting.KeyData{Key: "Enter", Code: "Enter"}
	if sess != nil {
		if _, prevented := sess.DispatchKey("keydown", n, keyData); prevented {
			sess.DispatchKey("keyup", n, keyData)
			return netload.Request{}, false
		}
	}
	req, ok := st.buildImplicitSubmit(root, f, sess)
	if sess != nil {
		sess.DispatchKey("keyup", n, keyData)
	}
	return req, ok
}

// buildImplicitSubmit は tryImplicitSubmit の送信組み立て部分です。
func (st *browserState) buildImplicitSubmit(root *dom.Document, f *dom.Node, sess *scripting.Session) (netload.Request, bool) {
	var defBtn *dom.Node
	blockers := 0
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if x.IsText() {
			return
		}
		if form.Owner(root, x) == f {
			if defBtn == nil && form.IsSubmitButton(x) {
				defBtn = x
			}
			if blocksImplicitSubmit(x) {
				blockers++
			}
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(root.Body)
	if defBtn != nil {
		if form.Disabled(defBtn) {
			return netload.Request{}, false
		}
		return st.trySubmit(defBtn, image.Point{})
	}
	if blockers != 1 {
		return netload.Request{}, false
	}
	if sess != nil && sess.DispatchSubmit(f) {
		fmt.Printf("SUBMIT PREVENTED BY JS (implicit)\n")
		return netload.Request{}, false
	}
	return st.buildFormSubmit(root, f)
}

// buildFormSubmit は submitter 無しのフォーム送信を、JS のイベントを配送せずに
// 組み立てます。暗黙送信の後半で、form.submit() / requestSubmit() も使います。
func (st *browserState) buildFormSubmit(root *dom.Document, f *dom.Node) (netload.Request, bool) {
	edits := st.collectEdits()
	edits.Checked, edits.Selected = nil, nil
	req, err := browser.SubmitFormEdits(root, st.page.loc, f, edits)
	if err != nil {
		fmt.Printf("SUBMIT SKIPPED (implicit): %v\n", err)
		return netload.Request{}, false
	}
	st.pendingSubmitTarget = st.formTargetName(f)
	fmt.Printf("SUBMIT (implicit) %s %q\n", req.Method, req.URL)
	return req, true
}

// pollScriptSubmit はページのスクリプトが form.submit() / requestSubmit() で
// 要求した送信を取り出して組み立てます。submit イベントは requestSubmit の
// 時点でセッション内に配送済み（submit() は仕様上配送しない）なので、ここでは
// 配送しません。読み込み中は要求を保持します。
func (st *browserState) pollScriptSubmit() (netload.Request, bool) {
	if st.loading || st.page.parsed == nil {
		return netload.Request{}, false
	}
	sreq := st.takeScriptSubmit()
	if sreq == nil {
		return netload.Request{}, false
	}
	// Like a script navigation, a script submission goes through the loop guard.
	if !st.navGuard.allow(time.Now()) {
		fmt.Printf("SUBMIT (script) SUPPRESSED (loop guard)\n")
		return netload.Request{}, false
	}
	var req netload.Request
	var ok bool
	build := func() {
		if sreq.submitter != nil {
			req, ok = st.buildButtonSubmit(sreq.submitter, image.Point{})
		} else {
			req, ok = st.buildFormSubmit(st.page.doc.DOM, sreq.form)
		}
	}
	if sess := st.page.parsed.Session; sess != nil {
		sess.Sync(build)
	} else {
		build()
	}
	return req, ok
}

// layoutSubmits は page 番号のページの送信ボタンにクリック対象を置きます。
// ページ座標系（pt）に拡大をかけた中で呼ぶこと。
func (st *browserState) layoutSubmits(gtx layout.Context, page int) {
	for _, c := range st.submits {
		if c.page != page {
			continue
		}
		ct := st.pinShiftedControl(page, c.ctrl)
		r := image.Rect(round(ct.X), round(ct.Y), round(ct.X+ct.W), round(ct.Y+ct.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
		st.drawButtonFeedback(gtx, ct.Node, clip.Rect(r), c.click.Pressed())
	}
}
