package css

// TextZoom is the reader's choice of text size and line spacing (Issue
// #997). Both are factors on what the page asks for; zero means 1, so
// the zero value leaves a page as it is.
type TextZoom struct {
	Text float64 // font sizes
	Line float64 // line heights, on top of the text growing
}

func zoomFactor(f float64) float64 {
	if f <= 0 {
		return 1
	}
	return f
}

// applyZoom returns s with the text zoom applied. It works on a copy made
// after the cascade: an inherited font size is then scaled only once, and
// a subtree ResolveContainer re-styles still starts from unscaled values.
// Lengths in em follow the scaled font size; rem, media queries and
// fixed lengths do not change.
func (c *Computed) applyZoom(s *Style) *Style {
	text, line := zoomFactor(c.zoom.Text), zoomFactor(c.zoom.Line)
	if text == 1 && line == 1 {
		return s
	}
	if z, ok := c.zoomed[s]; ok {
		return z
	}
	z := *s
	z.FontSize.Value *= text
	z.LineHeightPt *= text
	z.LineScale = line
	if c.zoomed == nil {
		c.zoomed = map[*Style]*Style{}
	}
	c.zoomed[s] = &z
	return &z
}
