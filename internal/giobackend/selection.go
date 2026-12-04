package giobackend

import (
	"cmp"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// TextPosition is a caret between runes in a selectable text run on one page.
type TextPosition struct {
	Run, Offset int
}

// TextRect is a rectangle in page points.
type TextRect struct {
	Left, Top, Right, Bottom float64
}

func (r TextRect) intersect(s TextRect) TextRect {
	return TextRect{max(r.Left, s.Left), max(r.Top, s.Top), min(r.Right, s.Right), min(r.Bottom, s.Bottom)}
}

func (r TextRect) empty() bool {
	return r.Left >= r.Right || r.Top >= r.Bottom
}

type textRun struct {
	item     layout.TextItem
	text     []rune
	carets   []float64
	bounds   TextRect
	baseline float64
	size     float64
	line     int
}

// PageText indexes selectable runs in visual reading order independently of
// the drawing cache. Positions are valid for the lifetime of this layout.
type PageText struct {
	runs []textRun
}

func (p *Page) SelectableText() *PageText {
	if p.selection == nil {
		p.selection = p.buildSelectableText()
	}
	return p.selection
}

func (p *Page) buildSelectableText() *PageText {
	result := &PageText{}
	clips := []TextRect{{Right: p.Width, Bottom: p.Height}}
	for _, item := range p.items {
		bounds := clips[len(clips)-1]
		switch it := item.(type) {
		case layout.ClipItem:
			if it.End {
				clips = clips[:len(clips)-1]
			} else {
				clips = append(clips, bounds.intersect(TextRect{it.X, it.Y, it.X + it.W, it.Y + it.H}))
			}
		case layout.TextItem:
			if it.Unselectable || it.Control != nil || it.Text == "" || !(it.Size > 0) || bounds.empty() || it.Color.Alpha() <= 0 {
				continue
			}
			face := p.builder.textFace(it)
			if face == nil {
				continue
			}
			run := textRun{
				item: it,
				text: []rune(it.Text), carets: []float64{it.X},
				baseline: it.Y, size: it.Size,
			}
			x := it.X
			for _, ch := range run.text {
				if ch >= 0x20 && !text.IsEmojiJoiner(ch) {
					if em := p.builder.fonts.EmojiFor(face, ch); em != nil {
						x += em.Advance(ch, it.Size)
					} else {
						x += face.Advance(ch, it.Size)
					}
				}
				run.carets = append(run.carets, x)
			}
			run.bounds = bounds.intersect(TextRect{
				it.X, it.Y - face.LineAscent(it.Size), x, it.Y + face.LineDescent(it.Size),
			})
			if run.bounds.empty() {
				continue
			}
			// Keep glyphs that at least partly overlap the clip, including
			// zero-width runes attached to the last visible glyph.
			first := sort.Search(len(run.text), func(i int) bool { return run.carets[i+1] > run.bounds.Left })
			last := sort.Search(len(run.text), func(i int) bool { return run.carets[i] >= run.bounds.Right })
			if last > 0 && run.carets[last] == run.carets[len(run.text)] {
				last = len(run.text)
			}
			run.text = run.text[first:last]
			run.carets = run.carets[first : last+1]
			result.runs = append(result.runs, run)
		}
	}
	result.sortRuns()
	return result
}

func (p *PageText) sortRuns() {
	slices.SortStableFunc(p.runs, func(a, b textRun) int { return cmp.Compare(a.baseline, b.baseline) })
	// Group runs into visual lines before sorting each line by X.
	// Runs on one line share a baseline within one point, but a run
	// shifted by vertical-align (super, sub, a length) has its own
	// baseline while its glyph box still overlaps the line's box by
	// most of its height; the overlap rule keeps such runs on the
	// line. Adjacent lines overlap by little or nothing, because
	// their line boxes are a line height apart.
	for start, line := 0, 0; start < len(p.runs); line++ {
		top, bottom := p.runs[start].bounds.Top, p.runs[start].bounds.Bottom
		end := start + 1
		for end < len(p.runs) {
			r := p.runs[end]
			overlap := min(bottom, r.bounds.Bottom) - max(top, r.bounds.Top)
			if r.baseline-p.runs[start].baseline > 1 && overlap <= 0.5*(r.bounds.Bottom-r.bounds.Top) {
				break
			}
			top, bottom = min(top, r.bounds.Top), max(bottom, r.bounds.Bottom)
			end++
		}
		row := p.runs[start:end]
		slices.SortStableFunc(row, func(a, b textRun) int { return cmp.Compare(a.bounds.Left, b.bounds.Left) })
		for i := range row {
			row[i].line = line
		}
		start = end
	}
}

// Hit finds the caret nearest (x, y). A press must hit the bounds of a
// text run. During a drag, the focus can be in the surrounding whitespace.
func (p *PageText) Hit(x, y float64, nearest bool) (TextPosition, bool) {
	best := -1
	bestY, bestX, bestBaseline := math.Inf(1), math.Inf(1), math.Inf(1)
	for i, run := range p.runs {
		r := run.bounds
		dx := max(r.Left-x, x-r.Right, 0)
		dy := max(r.Top-y, y-r.Bottom, 0)
		if !nearest && (dx != 0 || dy != 0) {
			continue
		}
		baseline := math.Abs(y - run.baseline)
		if dy < bestY || dy == bestY && (dx < bestX || dx == bestX && baseline < bestBaseline) {
			best, bestY, bestX, bestBaseline = i, dy, dx, baseline
		}
	}
	if best < 0 {
		return TextPosition{}, false
	}
	carets := p.runs[best].carets
	offset := sort.Search(len(carets)-1, func(i int) bool {
		return x < (carets[i]+carets[i+1])/2
	})
	return TextPosition{Run: best, Offset: offset}, true
}

func (p *PageText) selected(a, b TextPosition, visit func(textRun, int, int)) {
	if a.Run > b.Run || a.Run == b.Run && a.Offset > b.Offset {
		a, b = b, a
	}
	for i := a.Run; i <= b.Run; i++ {
		run := p.runs[i]
		from, to := 0, len(run.text)
		if i == a.Run {
			from = a.Offset
		}
		if i == b.Run {
			to = b.Offset
		}
		if from < to {
			visit(run, from, to)
		}
	}
}

// Copy returns the selected text, with line breaks inferred from baselines.
func (p *PageText) Copy(a, b TextPosition) string {
	var out strings.Builder
	var prev textRun
	var last rune
	p.selected(a, b, func(run textRun, from, to int) {
		if out.Len() > 0 {
			switch {
			case run.line != prev.line:
				out.WriteByte('\n')
			case run.bounds.Left-prev.bounds.Right > min(run.size, prev.size)*0.2 &&
				!unicode.IsSpace(last) && !unicode.IsSpace(run.text[from]):
				out.WriteByte(' ')
			}
		}
		for _, ch := range run.text[from:to] {
			out.WriteRune(ch)
		}
		prev, last = run, run.text[to-1]
	})
	return out.String()
}

// Highlights visits the selected rectangles that intersect the visible band.
func (p *PageText) Highlights(a, b TextPosition, minY, maxY float64, draw func(TextRect)) {
	p.highlights(a, b, minY, maxY, func(rect TextRect, _ textRun, _, _ int) { draw(rect) })
}

func (p *PageText) highlights(a, b TextPosition, minY, maxY float64, draw func(TextRect, textRun, int, int)) {
	p.selected(a, b, func(run textRun, from, to int) {
		rect := run.bounds
		rect.Left = max(rect.Left, run.carets[from])
		rect.Right = min(rect.Right, run.carets[to])
		if !rect.empty() && rect.Top < maxY && rect.Bottom > minY {
			draw(rect, run, from, to)
		}
	})
}

// DrawSelection draws the highlight in the page overlay.
func (p *Page) DrawSelection(ops *op.Ops, a, b TextPosition, minY, maxY float64) {
	p.SelectableText().highlights(a, b, minY, maxY, func(rect TextRect, run textRun, from, to int) {
		left, top := float32(rect.Left), float32(rect.Top)
		right, bottom := float32(rect.Right), float32(rect.Bottom)
		var path clip.Path
		path.Begin(ops)
		path.MoveTo(f32.Pt(left, top))
		path.LineTo(f32.Pt(right, top))
		path.LineTo(f32.Pt(right, bottom))
		path.LineTo(f32.Pt(left, bottom))
		path.Close()
		mask := clip.Outline{Path: path.End()}.Op().Push(ops)

		item := run.item
		bg := color.NRGBA{R: 0x36, G: 0x84, B: 0xff, A: 0x55}
		if item.Selection.Background != nil {
			bg = toNRGBA(*item.Selection.Background)
		}
		paint.Fill(ops, bg)
		if item.Selection.Background != nil || item.Selection.Foreground != nil {
			if item.Selection.Foreground != nil {
				item.Color = *item.Selection.Foreground
			}
			item.Text, item.X = string(run.text[from:to]), run.carets[from]
			p.builder.textItem(ops, item)
		}
		mask.Pop()
	})
}

// Bounds returns the carets before and after all selectable text.
func (p *PageText) Bounds() (TextPosition, TextPosition, bool) {
	if len(p.runs) == 0 {
		return TextPosition{}, TextPosition{}, false
	}
	last := len(p.runs) - 1
	return TextPosition{}, TextPosition{Run: last, Offset: len(p.runs[last].text)}, true
}

// ClickRange selects the word under the pointer, or the entire visual line.
func (p *PageText) ClickRange(pos TextPosition, x float64, line bool) (TextPosition, TextPosition) {
	run := p.runs[pos.Run]
	if line {
		first, last := pos.Run, pos.Run
		for first > 0 && p.runs[first-1].line == run.line {
			first--
		}
		for last+1 < len(p.runs) && p.runs[last+1].line == run.line {
			last++
		}
		return TextPosition{Run: first}, TextPosition{Run: last, Offset: len(p.runs[last].text)}
	}
	i := sort.Search(len(run.text), func(i int) bool { return run.carets[i+1] > x })
	i = min(i, len(run.text)-1)
	ch := run.text[i]
	member := func(r rune) bool {
		if unicode.IsSpace(ch) {
			return unicode.IsSpace(r)
		}
		word := func(c rune) bool {
			return unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsMark(c) || c == '_'
		}
		return word(ch) && word(r)
	}
	from, to := i, i+1
	for from > 0 && member(run.text[from-1]) {
		from--
	}
	for to < len(run.text) && member(run.text[to]) {
		to++
	}
	return TextPosition{pos.Run, from}, TextPosition{pos.Run, to}
}
