package text

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

const (
	// Characters that must not start a line.
	noStartChars = "、。，．・：；？！ー〜）〕］｝」』】〉》”’ゃゅょぁぃぅぇぉっャュョァィゥェォッゝゞ々" + ",.:;?!)]}"
	// Characters that must not end a line.
	noEndChars = "（〔［｛「『【〈《“‘" + "([{"
)

// maxHang is how many line-start-prohibited characters may overflow a line.
const maxHang = 2

// ZeroWidthBreak marks a zero-width line-break opportunity.
const ZeroWidthBreak = '\u200b'

func noStart(r rune) bool { return strings.ContainsRune(noStartChars, r) }

func noEnd(r rune) bool { return strings.ContainsRune(noEndChars, r) }

// isWide reports whether r is a CJK-like character that may break on either side.
func isWide(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x9FFF,
		r >= 0xAC00 && r <= 0xD7AF,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFFEF,
		r >= 0x20000 && r <= 0x3FFFF:
		return true
	}
	return false
}

// canBreak reports whether a line may break between rs[i-1] and rs[i].
func canBreak(rs []rune, i int) bool {
	prev, next := rs[i-1], rs[i]
	if next == ZeroWidthBreak {
		return false
	}
	if prev == ZeroWidthBreak {
		return true
	}
	if next == ' ' {
		return false
	}
	if prev == ' ' {
		return true
	}
	if !isWide(prev) && !isWide(next) {
		return false
	}
	return !noStart(next) && !noEnd(prev)
}

// BreakLines splits s into lines no wider than maxWidth points. It breaks at
// spaces and between CJK characters, applying kinsoku rules: characters that
// cannot start a line hang at the end of the previous line, and characters
// that cannot end a line move to the next line.
func BreakLines(f *Face, s string, size float64, maxWidth float64) []string {
	if s == "" {
		return []string{}
	}
	if maxWidth <= 0 {
		return []string{s}
	}
	rs := []rune(s)
	adv := make([]float64, len(rs))
	endText := loadprofile.EnterTextTiming()
	for i, r := range rs {
		adv[i] = f.Advance(r, size)
	}
	endText()
	spans := BreakSpans(rs, adv, maxWidth)
	lines := make([]string, len(spans))
	for i, sp := range spans {
		lines[i] = string(rs[sp[0]:sp[1]])
	}
	return lines
}

// BreakNext breaks a single line from the front of rs against maxWidth.
// It returns end (the exclusive index of the line's visible content, with
// trailing spaces trimmed), next (the index where the following line starts,
// past any break spaces), and fit (whether at least one break opportunity fit
// within maxWidth without splitting inside an unbreakable unit).
func BreakNext(rs []rune, adv []float64, maxWidth float64) (end, next int, fit bool) {
	n := len(rs)
	if n == 0 {
		return 0, 0, true
	}
	if maxWidth <= 0 {
		return n, n, false
	}
	const eps = 1e-6
	sum := 0.0
	best, over := -1, -1
	for j := 1; j <= n; j++ {
		sum += adv[j-1]
		// Compute visible width of rs[0:j] without trailing spaces or hanging punctuation.
		vis := sum
		k := j
		for k > 0 && rs[k-1] == ' ' {
			k--
			vis -= adv[k]
		}
		for hang := 0; hang < maxHang && k > 1 && noStart(rs[k-1]); hang++ {
			k--
			vis -= adv[k]
		}
		if vis > maxWidth+eps {
			over = j
			break
		}
		if j == n || canBreak(rs, j) {
			best = j
		}
	}
	fit = best >= 0
	if !fit {
		// No break opportunity fits: split inside the unit.
		best = over - 1
		if best <= 0 {
			best = 1
		}
		for best > 1 && best < n && (noStart(rs[best]) || noEnd(rs[best-1])) {
			best--
		}
	}
	end = best
	for end > 0 && rs[end-1] == ' ' {
		end--
	}
	next = best
	for next < n && rs[next] == ' ' {
		next++
	}
	return end, next, fit
}

// BreakSpans is the core of BreakLines. It takes the runes and their advance
// widths and returns each line as a half-open [start, end) range of rs.
// Trailing spaces are excluded from a span; spaces at a break are skipped.
func BreakSpans(rs []rune, adv []float64, maxWidth float64) [][2]int {
	n := len(rs)
	if n == 0 {
		return nil
	}
	if maxWidth <= 0 {
		return [][2]int{{0, n}}
	}
	pw := make([]float64, n+1) // prefix widths
	for i := range rs {
		pw[i+1] = pw[i] + adv[i]
	}
	const eps = 1e-6

	// visibleEnd trims trailing spaces and hanging punctuation from rs[a:b].
	visibleEnd := func(a, b int) int {
		for b > a && rs[b-1] == ' ' {
			b--
		}
		for hang := 0; hang < maxHang && b > a+1 && noStart(rs[b-1]); hang++ {
			b--
		}
		return b
	}

	var spans [][2]int
	start := 0
	for start < n {
		best, over := -1, -1
		for j := start + 1; j <= n; j++ {
			if pw[visibleEnd(start, j)]-pw[start] > maxWidth+eps {
				over = j
				break
			}
			if j == n || canBreak(rs, j) {
				best = j
			}
		}
		if best < 0 {
			// No break opportunity fits: split inside the unit.
			best = over - 1
			if best <= start {
				best = start + 1
			}
			for best > start+1 && best < n && (noStart(rs[best]) || noEnd(rs[best-1])) {
				best--
			}
		}
		t := best
		for t > start && rs[t-1] == ' ' {
			t--
		}
		spans = append(spans, [2]int{start, t})
		start = best
		for start < n && rs[start] == ' ' {
			start++
		}
	}
	return spans
}
