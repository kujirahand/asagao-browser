package giobackend

import (
	"math"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// 帯ごとのアイテム索引（Issue #464 P6）。recordBand が全アイテムを走査する
// 代わりに、その帯で再生されるアイテムだけを元の順序で辿れるようにする。
//
// 旧来の状態機械との等価性: アイテムが帯 b で記録されるのは、
//   - それを囲む全ての ClipItem 開始が帯 b の判定を通る（H > 0、かつ
//     ci.Y <= bandBottom かつ ci.Y+ci.H+0.5 >= bandTop）、かつ
//   - アイテム自身の Y 範囲が帯 b の判定を通る
// とき、そのときに限る。各条件は「区間 [lo, hi] が帯と重なる」という形で、
// 条件ごとに通る帯の範囲（連続した [bLo, bHi]）が決まる。アイテムの帯範囲は
// 全条件の帯範囲の共通部分である。なお、囲むクリップとアイテム自身の範囲が
// 互いに重なる必要はない（クリップは描画時の鋏であり、旧実装も帯との重なり
// だけをそれぞれ判定していた）。

type bandEntryKind uint8

const (
	bandRegular bandEntryKind = iota
	bandClipStart
	bandClipEnd
	bandSkip // ピン留め、または対応する開始のない End。帯には入らない
)

// alwaysBandLimit を超える帯数にまたがるアイテムは bandLists に入れず always に置く。
const alwaysBandLimit = 32

type bandEntry struct {
	kind     bandEntryKind
	bLo, bHi int // 記録される帯の範囲（bLo > bHi なら、どの帯にも入らない）
}

type bandIndex struct {
	entries   []bandEntry
	bandLists [][]int // 帯ごとのアイテム番号（昇順）
	always    []int   // 多数の帯にまたがるアイテム番号（昇順）。帯ごとに範囲で判定する
}

func (p *Page) bandTopBottom(idx int) (top, bottom float64) {
	bh := p.bandHeightPt()
	top = float64(idx) * bh
	return top, min(top+bh, p.Height)
}

// bandRangeOf は区間 [lo, hi] が判定を通る帯の範囲を返す。通る帯が無ければ
// bLo > bHi になる。NaN の区間は旧実装では全ての帯を通る（比較が全て偽になる）
// ため、全帯を返す。
func (p *Page) bandRangeOf(lo, hi float64, maxBand int) (int, int) {
	if math.IsNaN(lo) || math.IsNaN(hi) {
		return 0, maxBand
	}
	passes := func(b int) bool {
		top, bottom := p.bandTopBottom(b)
		return lo <= bottom && hi >= top
	}
	bh := p.bandHeightPt()
	first := clampBand(math.Floor(lo/bh)-1, maxBand)
	last := clampBand(math.Floor(hi/bh)+1, maxBand)
	for first <= last && !passes(first) {
		first++
	}
	for last >= first && !passes(last) {
		last--
	}
	return first, last
}

func clampBand(v float64, maxBand int) int {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > float64(maxBand) {
		return maxBand
	}
	return int(v)
}

// getBandIndex は索引を初回に構築して返す。
func (p *Page) getBandIndex() *bandIndex {
	if p.bandIdx == nil {
		p.bandIdx = p.buildBandIndex()
	}
	return p.bandIdx
}

func (p *Page) buildBandIndex() *bandIndex {
	maxBand := int(math.Ceil(p.Height/p.bandHeightPt())) - 1
	nBands := max(maxBand+1, 0)
	bi := &bandIndex{
		entries:   make([]bandEntry, len(p.items)),
		bandLists: make([][]int, nBands),
	}
	if maxBand < 0 {
		for i := range bi.entries {
			bi.entries[i] = bandEntry{kind: bandSkip}
		}
		return bi
	}
	type frame struct {
		start    int
		accLo    int // このクリップより外側の条件だけの帯範囲
		accHi    int
		entryBLo int // 開始アイテム自身の帯範囲（End が引き継ぐ）
		entryBHi int
	}
	var stack []frame
	accLo, accHi := 0, maxBand // 囲むクリップの条件の共通部分
	for i, it := range p.items {
		if itemPin(it) != nil {
			bi.entries[i] = bandEntry{kind: bandSkip}
			continue
		}
		var e bandEntry
		if ci, ok := it.(layout.ClipItem); ok {
			if ci.End {
				if len(stack) == 0 {
					// 対応する開始のない End。旧実装では、帯のクリップ
					// スタックが空でなければ無関係なクリップを pop する
					// ことがあるが、レイアウトが生成する整った列では
					// 起きないため、索引には入れない。
					bi.entries[i] = bandEntry{kind: bandSkip}
					continue
				}
				f := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				e = bandEntry{kind: bandClipEnd, bLo: f.entryBLo, bHi: f.entryBHi}
				accLo, accHi = f.accLo, f.accHi
			} else {
				var cLo, cHi int
				if ci.H <= 0 {
					cLo, cHi = 1, 0 // どの帯も通らない
				} else {
					cLo, cHi = p.bandRangeOf(ci.Y, ci.Y+ci.H+0.5, maxBand)
				}
				e = bandEntry{kind: bandClipStart, bLo: max(accLo, cLo), bHi: min(accHi, cHi)}
				stack = append(stack, frame{start: i, accLo: accLo, accHi: accHi, entryBLo: e.bLo, entryBHi: e.bHi})
				accLo, accHi = e.bLo, e.bHi
			}
		} else {
			cLo, cHi := 0, maxBand
			if yMin, yMax, ok := itemYRange(it); ok {
				cLo, cHi = p.bandRangeOf(yMin, yMax, maxBand)
			}
			e = bandEntry{kind: bandRegular, bLo: max(accLo, cLo), bHi: min(accHi, cHi)}
		}
		bi.entries[i] = e
		if e.bLo > e.bHi {
			continue
		}
		if e.bHi-e.bLo+1 > alwaysBandLimit {
			bi.always = append(bi.always, i)
			continue
		}
		for b := e.bLo; b <= e.bHi; b++ {
			bi.bandLists[b] = append(bi.bandLists[b], i)
		}
	}
	return bi
}

// bandEmission は帯 idx で再生するアイテム番号を元の順序で返す。
// 開始・終了の区別は索引の entries[i].kind で分かる。
func (p *Page) bandEmission(idx int) []int {
	bi := p.getBandIndex()
	if idx < 0 || idx >= len(bi.bandLists) {
		return nil
	}
	list := bi.bandLists[idx]
	if len(bi.always) == 0 {
		return list
	}
	merged := make([]int, 0, len(list)+len(bi.always))
	a := 0
	next := func() int {
		for a < len(bi.always) {
			i := bi.always[a]
			a++
			if e := bi.entries[i]; e.bLo <= idx && idx <= e.bHi {
				return i
			}
		}
		return -1
	}
	ai := next()
	for _, i := range list {
		for ai >= 0 && ai < i {
			merged = append(merged, ai)
			ai = next()
		}
		merged = append(merged, i)
	}
	for ai >= 0 {
		merged = append(merged, ai)
		ai = next()
	}
	return merged
}
