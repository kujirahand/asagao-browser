//go:build browser

package viewer

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// topModalDialog は root 以下で最前面の、モーダルとして開いている
// dialog を返します。ない場合は nil です。前後関係は文書順ではなく
// showModal() で開かれた順（DialogModalSeq の大きい方）で決まります。
// 同値（未設定を含む）の場合は文書順で後ろにあるものを優先します。
func topModalDialog(root *dom.Node) *dom.Node {
	if root == nil {
		return nil
	}
	var top *dom.Node
	var topSeq int64
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "dialog" && n.DialogModal {
			if _, open := n.Attr["open"]; open {
				if top == nil || n.DialogModalSeq >= topSeq {
					top, topSeq = n, n.DialogModalSeq
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return top
}

// closeTopModalDialog は Esc に応じて、最前面のモーダル dialog に閉じる要求
// （cancel イベント → close）を出します。閉じた場合は再レイアウトして true
// を返します。スクリプトが無効、または閉じる対象がなければ何もしません。
func (st *browserState) closeTopModalDialog() bool {
	if st.page.parsed == nil || st.page.parsed.Session == nil || st.page.doc == nil || st.page.doc.DOM == nil {
		return false
	}
	d := topModalDialog(st.page.doc.DOM.Body)
	if d == nil {
		return false
	}
	if !st.page.parsed.Session.RequestCloseDialog(d) {
		return false
	}
	st.relayout()
	return true
}
