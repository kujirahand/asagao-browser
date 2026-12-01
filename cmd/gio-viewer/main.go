//go:build browser

// gio-viewer は html2pdf-go のレイアウト結果を Gio のベクター描画で表示する
// ブラウザ本体です。ローカルファイルと http/https のページを開けます。
// リンクはクリックでき、外部リンクへは実際に遷移します（履歴は Alt+Left で戻る）。
// 文書内リンク（#id）はその位置へスクロールします。
//
// browser タグ付きでのみビルドします。Gio のプラットフォーム依存コード
// （Vulkan ヘッダー等）を、通常の go test ./... から切り離すためです。
package main

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/html2pdf-go/internal/giobackend"
	hlayout "github.com/kujirahand/html2pdf-go/internal/layout"
	"github.com/kujirahand/html2pdf-go/internal/netload"
)

type linkClick struct {
	click *gesture.Click
	page  int
	link  hlayout.Link
}

// loadedPage is one fully loaded document, ready to display.
type loadedPage struct {
	doc     *giobackend.Document
	clicks  []*linkClick
	base    *url.URL // page URL for web pages, nil for local files
	fileDir string   // directory of the file for local pages
	cleanup func()
	loc     string // canonical location (URL or absolute file path)
	frag    string // fragment to jump to after loading, "" for none
	goIndex int    // history index to adopt on success; -1 pushes a new entry
	err     error
}

// loadLocation loads loc (an http/https URL or a file path) into a
// renderable document. Web pages are localized by netload first.
func loadLocation(loc, frag string, goIndex int) loadedPage {
	lp := loadedPage{loc: loc, frag: frag, goIndex: goIndex}
	if frag == "" && (strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://")) {
		if i := strings.Index(loc, "#"); i >= 0 {
			lp.frag = loc[i+1:]
			loc = loc[:i]
			lp.loc = loc
		}
	}
	var path string
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		nd, err := netload.Load(loc)
		if err != nil {
			lp.err = err
			return lp
		}
		path = nd.Path
		lp.base = nd.Base
		lp.loc = nd.Base.String()
		lp.cleanup = nd.Cleanup
		for _, f := range nd.Failed {
			fmt.Printf("RESOURCE FAILED %s\n", f)
		}
	} else {
		abs, err := filepath.Abs(loc)
		if err != nil {
			lp.err = err
			return lp
		}
		path = abs
		lp.loc = abs
		lp.fileDir = filepath.Dir(abs)
	}
	doc, err := giobackend.LoadHTML(path)
	if err != nil {
		if lp.cleanup != nil {
			lp.cleanup()
		}
		lp.err = err
		return lp
	}
	lp.doc = doc
	for pi, p := range doc.Pages {
		for _, l := range p.Links {
			lp.clicks = append(lp.clicks, &linkClick{click: new(gesture.Click), page: pi, link: l})
		}
	}
	return lp
}

func main() {
	loc := "sample/sample.html"
	if len(os.Args) > 1 {
		loc = os.Args[1]
	}
	first := loadLocation(loc, "", -1)
	if first.err != nil {
		fmt.Fprintln(os.Stderr, "load:", first.err)
		os.Exit(1)
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title(first.loc), app.Size(unit.Dp(900), unit.Dp(700)))
		if err := run(w, first); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

// browserState is the mutable display state: the current page plus
// navigation history.
type browserState struct {
	page    loadedPage
	byPage  map[int][]*linkClick
	history []string
	hIndex  int
	loading bool
}

func (st *browserState) apply(lp loadedPage) {
	if st.page.cleanup != nil {
		st.page.cleanup()
	}
	st.page = lp
	st.byPage = map[int][]*linkClick{}
	for _, c := range lp.clicks {
		st.byPage[c.page] = append(st.byPage[c.page], c)
	}
	if lp.goIndex >= 0 {
		// 履歴内の移動は、読み込みが成功したここで初めて確定する。
		// 失敗したら表示中のページとインデックスはそのまま残る。
		st.hIndex = lp.goIndex
	} else {
		st.history = append(st.history[:st.hIndex+1], lp.loc)
		st.hIndex = len(st.history) - 1
	}
	fmt.Printf("LOADED %q pages=%d\n", lp.loc, len(lp.doc.Pages))
}

func run(w *app.Window, first loadedPage) error {
	st := &browserState{hIndex: -1}
	st.apply(first)
	navCh := make(chan loadedPage, 1)
	defer func() {
		// 終了時に一時フォルダを残さない（表示中＋読み込み完了済みの分）。
		if st.page.cleanup != nil {
			st.page.cleanup()
		}
		select {
		case lp := <-navCh:
			if lp.cleanup != nil {
				lp.cleanup()
			}
		default:
		}
	}()
	navigate := func(loc, frag string, goIndex int) {
		if st.loading {
			fmt.Printf("NAVIGATE IGNORED (loading) %q\n", loc)
			return
		}
		st.loading = true
		fmt.Printf("NAVIGATE %q\n", loc)
		go func() {
			navCh <- loadLocation(loc, frag, goIndex)
			// 静止したウィンドウでは FrameEvent が来ないため、
			// 読み込み完了をフレーム側へ知らせる。
			w.Invalidate()
		}()
	}
	var list widget.List
	list.Axis = layout.Vertical
	var ops op.Ops
	var pending *giobackend.Target
	lastK := float32(1)
	var keyTag int
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			// 届いた遷移結果を反映する
			select {
			case lp := <-navCh:
				st.loading = false
				if lp.err != nil {
					fmt.Printf("LOAD ERROR %v\n", lp.err)
				} else {
					st.apply(lp)
					list.Position.First = 0
					list.Position.Offset = 0
					pending = nil
					w.Option(app.Title(lp.loc))
					if lp.frag != "" {
						id := lp.frag
						if u, err := url.PathUnescape(id); err == nil {
							id = u
						}
						if t, ok := lp.doc.Targets[id]; ok {
							tt := t
							pending = &tt
						}
					}
				}
			default:
			}
			// Alt+Left で履歴を戻る
			event.Op(gtx.Ops, &keyTag)
			for {
				ev, ok := gtx.Event(key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press && !st.loading && st.hIndex > 0 {
					navigate(st.history[st.hIndex-1], "", st.hIndex-1)
				}
			}
			// リンククリック処理
			for _, c := range st.page.clicks {
				for {
					ev, ok := c.click.Update(gtx.Source)
					if !ok {
						break
					}
					if ev.Kind != gesture.KindClick {
						continue
					}
					href := strings.TrimSpace(c.link.Href)
					fmt.Printf("CLICKED %q\n", href)
					if f, err := os.OpenFile("clicked.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
						fmt.Fprintln(f, href)
						f.Close()
					}
					if strings.HasPrefix(href, "#") {
						if id, err := url.PathUnescape(href[1:]); err == nil {
							if t, ok := st.page.doc.Targets[id]; ok {
								tt := t
								pending = &tt
							}
						}
						continue
					}
					if loc, frag, ok := resolveLink(st, href); ok {
						navigate(loc, frag, -1)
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
			doc := st.page.doc
			list.Layout(gtx, len(doc.Pages), func(gtx layout.Context, i int) layout.Dimensions {
				page := doc.Pages[i]
				winW := gtx.Constraints.Max.X
				k := float32(winW) / float32(page.Width)
				lastK = k
				pageH := int(page.Height * float64(k))
				const gap = 16
				gtx.Constraints = layout.Exact(image.Pt(winW, pageH+gap))
				s := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(k, k))).Push(gtx.Ops)
				page.Call.Add(gtx.Ops)
				for _, c := range st.byPage[i] {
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
				s.Pop()
				return layout.Dimensions{Size: image.Pt(winW, pageH+gap)}
			})
			e.Frame(gtx.Ops)
		}
	}
}

// resolveLink turns a clicked href into a location to navigate to.
// Web pages resolve against their URL; local pages resolve http(s)
// URLs directly and relative paths against the current file.
func resolveLink(st *browserState, href string) (loc, frag string, ok bool) {
	if st.page.base != nil {
		u, err := st.page.base.Parse(href)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", "", false
		}
		frag = u.Fragment
		u.Fragment = ""
		return u.String(), frag, true
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href, "", true
	}
	if u, err := url.Parse(href); err == nil && u.Scheme != "" {
		return "", "", false // mailto: など、ファイルでも Web でもないリンクは対象外
	}
	pathPart := href
	if i := strings.Index(href, "#"); i >= 0 {
		pathPart, frag = href[:i], href[i+1:]
	}
	p := filepath.Join(st.page.fileDir, pathPart)
	if _, err := os.Stat(p); err != nil {
		return "", "", false
	}
	return p, frag, true
}
