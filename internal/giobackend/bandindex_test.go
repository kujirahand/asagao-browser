package giobackend

import (
	"math/rand"
	"reflect"
	"testing"

	"gioui.org/op"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// referenceEmission は旧 recordBand の状態機械をそのまま模擬し、
// 再生されるアイテム番号（クリップの開始・終了を含む）を返す。
func referenceEmission(items []layout.Item, bandTop, bandBottom float64) []int {
	var out []int
	skip := 0
	for i, it := range items {
		if itemPin(it) != nil {
			continue
		}
		if ci, ok := it.(layout.ClipItem); ok {
			if ci.End {
				if skip > 0 {
					skip--
				} else {
					out = append(out, i)
				}
				continue
			}
			if skip > 0 || ci.H <= 0 || ci.Y+ci.H+0.5 < bandTop || ci.Y > bandBottom {
				skip++
				continue
			}
			out = append(out, i)
			continue
		}
		if skip > 0 {
			continue
		}
		if yMin, yMax, ok := itemYRange(it); ok && (yMax < bandTop || yMin > bandBottom) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// genItems は整った入れ子のクリップを含む、多様なアイテム列を作る。
// Pin はレイアウトの実際の付け方に合わせ、クリップの部分木では開始・中身・
// 終了がすべて同じ値になるようにする（個別にランダムに付けると、レイアウトが
// 生成しない不整合な列になり、旧状態機械の偶然の振る舞いと食い違う）。
func genItems(r *rand.Rand, height float64, n int) []layout.Item {
	var items []layout.Item
	pin := &layout.Pin{}
	// pinStack はクリップの各段までの累積ピン状態（true なら部分木全体がピン留め）。
	var pinStack []bool
	curPin := func() *layout.Pin {
		if len(pinStack) > 0 && pinStack[len(pinStack)-1] {
			return pin
		}
		return nil
	}
	randY := func() float64 { return r.Float64()*height*1.2 - height*0.1 }
	for len(items) < n {
		pp := curPin()
		if pp == nil && len(pinStack) == 0 && r.Intn(25) == 0 {
			pp = pin // クリップ外の単独ピン留めアイテム
		}
		switch k := r.Intn(12); {
		case k < 3:
			items = append(items, layout.RectItem{X: 1, Y: randY(), W: 10, H: r.Float64() * 40, Pin: pp})
		case k == 3:
			// 多数の帯にまたがる背の高い矩形
			items = append(items, layout.RectItem{Y: randY() / 4, H: height * r.Float64(), W: 10, Pin: pp})
		case k == 4:
			items = append(items, layout.TextItem{Y: randY(), Size: 12, Pin: pp})
		case k == 5:
			y := randY()
			items = append(items, layout.LineItem{Y1: y, Y2: y + r.Float64()*600, LineWidth: 1, Pin: pp})
		case k == 6:
			items = append(items, layout.GradientItem{Y: randY(), H: r.Float64() * 300, W: 10, Pin: pp})
		case k == 7 && len(pinStack) < 4:
			h := r.Float64() * 900
			if r.Intn(6) == 0 {
				h = float64(r.Intn(3) - 1) // 0 以下を含む
			}
			subtreePin := pp != nil || r.Intn(25) == 0
			var cp *layout.Pin
			if subtreePin {
				cp = pin
			}
			items = append(items, layout.ClipItem{X: 0, Y: randY(), W: 100, H: h, Pin: cp})
			pinStack = append(pinStack, subtreePin)
		case k == 8 && len(pinStack) > 0:
			items = append(items, layout.ClipItem{End: true, Pin: curPin()})
			pinStack = pinStack[:len(pinStack)-1]
		case k == 9:
			items = append(items, layout.ImageItem{Y: randY(), H: r.Float64() * 300, W: 5, Pin: pp})
		}
	}
	for len(pinStack) > 0 {
		items = append(items, layout.ClipItem{End: true, Pin: curPin()})
		pinStack = pinStack[:len(pinStack)-1]
	}
	return items
}

func TestBandEmissionMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(464))
	heights := []float64{bandHeight / 2, bandHeight, bandHeight*3 + 17, bandHeight * 40, bandHeight*90 + 5}
	for trial := 0; trial < 300; trial++ {
		h := heights[trial%len(heights)]
		items := genItems(r, h, 20+r.Intn(200))
		p := &Page{Width: 600, Height: h, items: items}
		maxBand := int(h/bandHeight+0.999999) - 1
		for b := 0; b <= maxBand; b++ {
			top, bottom := p.bandTopBottom(b)
			want := referenceEmission(items, top, bottom)
			got := p.bandEmission(b)
			if len(want) == 0 && len(got) == 0 {
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("trial %d band %d: got %v, want %v", trial, b, got, want)
			}
		}
	}
}

func TestBandEmissionAlwaysList(t *testing.T) {
	h := bandHeight * 100
	items := []layout.Item{
		layout.RectItem{Y: 0, H: h, W: 10}, // 100 帯 → always
		layout.ClipItem{Y: 10, W: 10, H: bandHeight * 50},
		layout.RectItem{Y: 0, H: h, W: 10},
		layout.ClipItem{End: true},
		layout.ImageItem{Y: 0, H: h, W: 10}, // 100 帯 → always
	}
	p := &Page{Width: 600, Height: h, items: items}
	if len(p.getBandIndex().always) == 0 {
		t.Fatal("expected items in always list")
	}
	for b := 0; b < 100; b++ {
		top, bottom := p.bandTopBottom(b)
		want := referenceEmission(items, top, bottom)
		if got := p.bandEmission(b); !reflect.DeepEqual(got, want) {
			t.Fatalf("band %d: got %v, want %v", b, got, want)
		}
	}
}

func BenchmarkRecordAllBands464P6(b *testing.B) {
	const nItems = 100000
	const nBands = 200
	items := make([]layout.Item, 0, nItems)
	for i := 0; i < nItems; i++ {
		y := float64(i%(nBands*int(bandHeight))) + 0
		items = append(items, layout.RectItem{X: 10, Y: y, W: 100, H: 10})
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		page := &Page{
			Width:   600,
			Height:  nBands * bandHeight,
			builder: &builder{glyphs: map[glyphKey][]text.Segment{}},
			bands:   map[int]*pageBand{},
			items:   items,
		}
		var ops op.Ops
		page.Draw(&ops, 0, page.Height)
	}
}

// 帯境界ぎりぎりのクリップ: 旧実装の +0.5 の余裕で次帯にも載るケース。
func TestBandEmissionClipBoundary(t *testing.T) {
	h := bandHeight * 3
	items := []layout.Item{
		// Y+H = bandHeight-0.4: +0.5 の余裕がなければ次帯に載らない。
		layout.ClipItem{X: 0, Y: 100, W: 100, H: bandHeight - 100.4},
		layout.RectItem{X: 1, Y: bandHeight + 10, W: 10, H: 20},
		layout.ClipItem{End: true},
	}
	p := &Page{Width: 600, Height: h, items: items}
	for b := 0; b < 3; b++ {
		top, bottom := p.bandTopBottom(b)
		want := referenceEmission(items, top, bottom)
		if got := p.bandEmission(b); !reflect.DeepEqual(got, want) {
			t.Fatalf("band %d: got %v, want %v", b, got, want)
		}
	}
	if got := p.bandEmission(1); len(got) != 3 {
		t.Fatalf("band 1 emission = %v, want clip start, item and end", got)
	}
}
