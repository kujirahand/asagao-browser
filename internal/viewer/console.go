//go:build browser

package viewer

import (
	"image"
	"strings"
	"sync"
	"unicode/utf8"

	"gioui.org/app"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	consoleLogLimit     = 300
	consoleMessageLimit = 4096
)

// consoleLog belongs to a single document and is populated even when the
// console is closed. The script loop and UI can both append messages.
type consoleLog struct {
	mu       sync.Mutex
	lines    []string
	revision uint64
}

func (l *consoleLog) add(level, message string) {
	if len(message) > consoleMessageLimit {
		end := consoleMessageLimit
		for !utf8.RuneStart(message[end]) {
			end--
		}
		message = strings.Clone(message[:end]) + "…"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.lines) == consoleLogLimit {
		copy(l.lines, l.lines[1:])
		l.lines = l.lines[:consoleLogLimit-1]
	}
	l.lines = append(l.lines, level+" "+message)
	l.revision++
}

func (l *consoleLog) snapshot(since uint64) (string, uint64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if since == l.revision {
		return "", since, false
	}
	return strings.Join(l.lines, "\n"), l.revision, true
}

type consoleState struct {
	open, focus   bool
	input, output widget.Editor
	run, close    widget.Clickable
	pending       <-chan struct{}
	revision      uint64
	theme         *material.Theme
}

func newConsole() *consoleState {
	return &consoleState{
		input:  widget.Editor{SingleLine: true, Submit: true},
		output: widget.Editor{ReadOnly: true},
		theme:  material.NewTheme(),
	}
}

func (c *consoleState) resetPage() {
	c.input.SetText("")
	c.output.SetText("")
	c.revision = 0
	c.focus = c.open
}

func (c *consoleState) pollResult() {
	select {
	case <-c.pending:
		c.pending = nil
		c.focus = true
	default:
	}
}

func (c *consoleState) execute(st *browserState, w *app.Window) {
	source := strings.TrimSpace(c.input.Text())
	if source == "" {
		return
	}
	session := st.page.parsed.Session
	logs := st.page.consoleLogs
	logs.add(">", source)
	c.input.SetText("")
	done := make(chan struct{})
	c.pending = done
	go func() {
		value, has, err := session.Eval(source, "console")
		switch {
		case err != nil:
			logs.add("[error]", err.Error())
		case has:
			logs.add("<", value)
		default:
			logs.add("<", "undefined")
		}
		close(done)
		w.Invalidate()
	}()
}

func (c *consoleState) layout(gtx layout.Context, sh *text.Shaper, st *browserState, w *app.Window) {
	c.theme.Shaper = sh
	dialog := st.currentDialog() != nil
	st.clipboard.poll(gtx, st.loading)
	modal := dialog || st.clipboard.read != nil
	ready := st.page.consoleLogs != nil && !st.loading && c.pending == nil && !modal
	if !dialog && c.pending == nil {
		event, _ := gtx.Event(key.Filter{Name: key.NameEscape})
		ke, isKey := event.(key.Event)
		escape := isKey && ke.State == key.Press
		if modal && escape {
			st.clipboard.cancelRead()
			c.focus = true
		} else if !modal && (c.close.Clicked(gtx) || escape) {
			c.open = false
			w.Invalidate()
		}
	}
	submit := c.run.Clicked(gtx)
	for {
		event, ok := c.input.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	if ready && c.open && submit {
		c.execute(st, w)
		ready = c.pending == nil
	}
	if ready && c.focus {
		gtx.Execute(key.FocusCmd{Tag: &c.input})
		c.focus = false
	}
	if logs := st.page.consoleLogs; logs != nil {
		if output, revision, changed := logs.snapshot(c.revision); changed {
			c.revision = revision
			c.output.SetText(output)
			c.output.SetCaret(c.output.Len(), c.output.Len())
		}
	}
	paint.FillShape(gtx.Ops, c.theme.Bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	body := gtx
	if modal {
		body.Source = input.Source{}
	}
	layout.UniformInset(unit.Dp(16)).Layout(body, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, material.H6(c.theme, uiText.Console).Layout),
					layout.Rigid(material.Button(c.theme, &c.close, uiText.Close).Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Flexed(1, material.Editor(c.theme, &c.output, "").Layout),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case st.page.consoleLogs == nil:
					return material.Body1(c.theme, uiText.ConsoleDisabled).Layout(gtx)
				case c.pending != nil || st.loading:
					return material.Body1(c.theme, uiText.ConsoleBusy).Layout(gtx)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, material.Editor(c.theme, &c.input, uiText.ConsoleInput).Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(material.Button(c.theme, &c.run, uiText.Run).Layout),
				)
			}),
		)
	})
	st.clipboard.layout(gtx, gtx.Constraints.Max, sh, st.page.clipboardOrigin())
}
