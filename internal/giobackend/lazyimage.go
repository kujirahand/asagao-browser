package giobackend

import (
	"math"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// ApplyLoadedImage は、node の画像が newSrc に到着したことを、再レイアウトなしで
// 反映します（Issue #495 段階A）。node に対応する全ての ImageItem の Src を
// 差し替え、その Y 範囲に重なる帯だけを bands から捨てます（次回の Draw で
// 再記録されます）。反映できたら true を返します。
//
// 差し替えだけで正しいのは、画像の到着でレイアウトが変わらない場合に限ります。
// 次のどれかなら何も変更せず false を返すので、呼び出し側は全体を再レイアウト
// してください。
//   - node の ImageItem が無い。
//   - ピン留め（Pin != nil）や object-fit のクリップ（ClipW > 0）が付いた項目がある。
//   - style の width と height が両方とも固定値（% 以外）でない。片方でも自動だと、
//     箱の大きさが画像の固有サイズに依存する。
//   - object-fit が fill 以外。contain / cover などは描画矩形を実画像の
//     サイズから決めるため、プレースホルダーのサイズで求めた矩形は使えない。
//
// width / height が両方固定で object-fit が fill（既定）なら、箱の大きさは固有
// サイズに依存せず、描画矩形も箱そのものなので、Src の差し替えだけで正しい。
//
// bandIdx（帯ごとのアイテム索引）は作り直しません。索引はアイテムの並び・種別・
// 位置だけで決まり、Src を差し替えても変わらないからです。
//
// Document の items と bands は描画側（Draw を呼ぶゴルーチン）の所有です。
// 呼び出し側は Draw と同じゴルーチンから呼んでください。
func (d *Document) ApplyLoadedImage(node *dom.Node, newSrc string) bool {
	if d == nil || node == nil || d.styles == nil {
		return false
	}
	style := d.styles.Style(node)
	if style == nil || style.Width == nil || style.Width.HasPercent() ||
		style.Height == nil || style.Height.HasPercent() ||
		(style.ObjectFit != "" && style.ObjectFit != "fill") {
		return false
	}

	type target struct {
		page, index int
	}
	var targets []target
	for pi, page := range d.Pages {
		for i, it := range page.items {
			img, ok := it.(layout.ImageItem)
			if !ok || img.Node != node {
				continue
			}
			if img.Pin != nil || img.ClipW > 0 {
				return false
			}
			targets = append(targets, target{pi, i})
		}
	}
	if len(targets) == 0 {
		return false
	}

	for _, t := range targets {
		page := d.Pages[t.page]
		img := page.items[t.index].(layout.ImageItem)
		img.Src = newSrc
		page.items[t.index] = img

		minY, maxY, ok := itemYRange(img)
		if !ok {
			continue
		}
		bh := page.bandHeightPt()
		maxBand := int(math.Ceil(page.Height/bh)) - 1
		first := max(int(math.Floor(minY/bh)), 0)
		if first > maxBand {
			continue // 存在する帯の範囲外（末尾境界上など）なので帯は消さない
		}
		last := min(int(math.Ceil(maxY/bh))-1, maxBand)
		last = max(last, first) // 帯の範囲内にある高さ 0 の画像でも先頭の帯は捨てる
		for idx := first; idx <= last; idx++ {
			delete(page.bands, idx)
		}
	}
	return true
}
