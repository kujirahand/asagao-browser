// gio-viewer は html2pdf-go のレイアウト結果を Gio のベクター描画で表示する
// 実験用ビューアです。リンクはクリックでき、外部リンクは clicked.log に記録し、
// 文書内リンク（#id）はその位置へスクロールします。
package main

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"os"
	"strings"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/html2pdf-go/internal/giobackend"
	hlayout "github.com/kujirahand/html2pdf-go/internal/layout"
)

type linkClick struct {
	click *gesture.Click
	page  int
	link  hlayout.Link
}

func main() {
	path := "sample/sample.html"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	doc, err := giobackend.LoadHTML(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
	var clicks []*linkClick
	for pi, p := range doc.Pages {
		for _, l := range p.Links {
			clicks = append(clicks, &linkClick{click: new(gesture.Click), page: pi, link: l})
			fmt.Printf("LINK p=%d href=%q rect=%.1f,%.1f,%.1f,%.1f\n", pi, l.Href, l.X, l.Y, l.W, l.H)
		}
	}
	fmt.Printf("PAGES %d\n", len(doc.Pages))
	for id, t := range doc.Targets {
		fmt.Printf("TARGET id=%q page=%d x=%.1f y=%.1f\n", id, t.Page, t.X, t.Y)
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Gio Browser Spike"), app.Size(unit.Dp(900), unit.Dp(700)))
		if err := run(w, doc, clicks); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(w *app.Window, doc *giobackend.Document, clicks []*linkClick) error {
	var list widget.List
	list.Axis = layout.Vertical
	var ops op.Ops
	var pending *giobackend.Target
	lastK := float32(1)
	byPage := map[int][]*linkClick{}
	for _, c := range clicks {
		byPage[c.page] = append(byPage[c.page], c)
	}
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			// リンククリック処理
			for _, c := range clicks {
				for {
					ev, ok := c.click.Update(gtx.Source)
					if !ok {
						break
					}
					if ev.Kind == gesture.KindClick {
						href := strings.TrimSpace(c.link.Href)
						fmt.Printf("CLICKED %q\n", href)
						if f, err := os.OpenFile("clicked.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
							fmt.Fprintln(f, href)
							f.Close()
						}
						if strings.HasPrefix(href, "#") {
							if id, err := url.PathUnescape(href[1:]); err == nil {
								if t, ok := doc.Targets[id]; ok {
									tt := t
									pending = &tt
								}
							}
						}
					}
				}
			}
			// 背景（ページの外側）はグレー
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff},
				clip.Rect{Max: gtx.Constraints.Max}.Op())
			if pending != nil {
				list.Position.First = pending.Page
				list.Position.Offset = max(int(pending.Y*float64(lastK))-10, 0)
				pending = nil
			}
			list.Layout(gtx, len(doc.Pages), func(gtx layout.Context, i int) layout.Dimensions {
				page := doc.Pages[i]
				winW := gtx.Constraints.Max.X
				k := float32(winW) / float32(page.Width)
				lastK = k
				pageH := int(page.Height * float64(k))
				const gap = 16
				gtx.Constraints = layout.Exact(image.Pt(winW, pageH+gap))
				st := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(k, k))).Push(gtx.Ops)
				page.Call.Add(gtx.Ops)
				for _, c := range byPage[i] {
					l := c.link
					r := clip.Rect{
						Min: image.Pt(int(l.X), int(l.Y)),
						Max: image.Pt(int(l.X+l.W+0.5), int(l.Y+l.H+0.5)),
					}
					cs := r.Push(gtx.Ops)
					c.click.Add(gtx.Ops)
					pointer.CursorPointer.Add(gtx.Ops)
					cs.Pop()
				}
				st.Pop()
				return layout.Dimensions{Size: image.Pt(winW, pageH+gap)}
			})
			e.Frame(gtx.Ops)
		}
	}
}
