package css

import "strings"

// Mask support (Issue #352) covers the single-layer url() form used
// by icon systems such as Wikimedia Codex: an element whose only
// paint is a background-color gets that color clipped by the mask
// image's alpha channel. Full element masking, multiple layers,
// gradient masks and mask-mode are not supported; a mask-image
// value in an unsupported form leaves the mask fields unchanged, so
// the element keeps its ordinary painting.

// resetMask restores the mask longhands to their initial values.
func (s *Style) resetMask() {
	s.MaskImage = ""
	s.MaskRepeatX = true
	s.MaskRepeatY = true
	s.MaskPosX = Length{Value: 0, Unit: UnitPercent}
	s.MaskPosY = Length{Value: 0, Unit: UnitPercent}
	s.MaskSize = BgSizeAuto
	s.MaskSizeW = Length{}
	s.MaskSizeH = Length{}
	s.MaskSizeWAuto = true
	s.MaskSizeHAuto = true
}

// setMaskImage applies mask-image: none or a single url(). Multiple
// layers and gradients leave the value unchanged (unsupported).
func (s *Style) setMaskImage(val string) {
	if hasBgComma(val) {
		return
	}
	tokens := splitTokens(val)
	if len(tokens) != 1 {
		return
	}
	if strings.EqualFold(tokens[0], "none") {
		s.MaskImage = ""
		return
	}
	if u, ok := parseCSSURL(tokens[0]); ok {
		s.MaskImage = u
	}
}

// setMaskRepeat applies mask-repeat, reusing the background-repeat
// grammar through a scratch style.
func (s *Style) setMaskRepeat(val string) bool {
	var t Style
	if !t.setBackgroundRepeat(val) {
		return false
	}
	s.MaskRepeatX, s.MaskRepeatY = t.BackgroundRepeatX, t.BackgroundRepeatY
	return true
}

// setMaskPosition applies mask-position (see setMaskRepeat).
func (s *Style) setMaskPosition(val string) bool {
	var t Style
	if !t.setBackgroundPosition(val) {
		return false
	}
	s.MaskPosX, s.MaskPosY = t.BackgroundPosX, t.BackgroundPosY
	return true
}

// setMaskSize applies mask-size (see setMaskRepeat).
func (s *Style) setMaskSize(val string) bool {
	var t Style
	if !t.setBackgroundSize(val) {
		return false
	}
	s.MaskSize = t.BackgroundSize
	s.MaskSizeW, s.MaskSizeH = t.BackgroundSizeW, t.BackgroundSizeH
	s.MaskSizeWAuto, s.MaskSizeHAuto = t.BackgroundSizeWAuto, t.BackgroundSizeHAuto
	return true
}

// applyMask applies the mask shorthand. Like the background
// shorthand, an invalid value is dropped whole, leaving earlier
// longhands alone: the value is first parsed strictly into a
// scratch style and copied over only when every token is understood.
func (s *Style) applyMask(val string) {
	if hasBgComma(val) {
		return
	}
	var t Style
	t.resetMask()
	if !t.takeMaskShorthand(val) {
		return
	}
	s.MaskImage = t.MaskImage
	s.MaskRepeatX, s.MaskRepeatY = t.MaskRepeatX, t.MaskRepeatY
	s.MaskPosX, s.MaskPosY = t.MaskPosX, t.MaskPosY
	s.MaskSize, s.MaskSizeW, s.MaskSizeH = t.MaskSize, t.MaskSizeW, t.MaskSizeH
	s.MaskSizeWAuto, s.MaskSizeHAuto = t.MaskSizeWAuto, t.MaskSizeHAuto
}

// takeMaskShorthand parses one mask shorthand layer into s (whose
// mask fields the caller has reset): one url() or none, repeat,
// position, and a size after a slash. Any unknown token, a second
// image, a stray slash or an unparsable component fails the whole
// value.
func (s *Style) takeMaskShorthand(val string) bool {
	tokens := splitTokens(spaceSlash(val))
	if len(tokens) == 0 {
		return false
	}
	slashes := 0
	for _, t := range tokens {
		if t == "/" {
			slashes++
		}
	}
	if slashes > 1 {
		return false
	}
	pre, size := splitBgSize(tokens)
	if len(size) > 2 || (slashes == 1 && len(size) == 0) {
		return false
	}
	if len(size) > 0 && !s.setMaskSize(strings.Join(size, " ")) {
		return false
	}
	var pos, rep []string
	seenImage := false
	for _, t := range pre {
		lt := strings.ToLower(t)
		switch {
		case lt == "none":
			if seenImage {
				return false
			}
			seenImage = true
			s.MaskImage = ""
		case isRepeatToken(lt):
			rep = append(rep, lt)
		case isPosKeyword(lt) || isBgLength(t):
			pos = append(pos, t)
		default:
			u, ok := parseCSSURL(t)
			if !ok || seenImage {
				return false
			}
			seenImage = true
			s.MaskImage = u
		}
	}
	if len(rep) > 2 || len(pos) > 2 {
		return false
	}
	if len(rep) > 0 && !s.setMaskRepeat(strings.Join(rep, " ")) {
		return false
	}
	if len(pos) > 0 && !s.setMaskPosition(strings.Join(pos, " ")) {
		return false
	}
	return true
}

// maskImageValue validates a mask-image value for the supported
// checker: none or a single url(), in one layer.
func maskImageValue(v string) bool {
	if hasBgComma(v) {
		return false
	}
	ts := splitTokens(v)
	if len(ts) != 1 {
		return false
	}
	if ts[0] == "none" {
		return true
	}
	_, ok := parseCSSURL(ts[0])
	return ok
}

func maskRepeatValue(v string) bool {
	s := &Style{}
	return s.setMaskRepeat(v)
}

func maskPositionValue(v string) bool {
	s := &Style{}
	return s.setMaskPosition(v)
}

func maskSizeValue(v string) bool {
	s := &Style{}
	return s.setMaskSize(v)
}

func maskValue(v string) bool {
	if hasBgComma(v) {
		return false
	}
	var t Style
	t.resetMask()
	return t.takeMaskShorthand(v)
}
