package css

import (
	"strconv"
	"strings"
)

// GridColumns describes a single column or auto-repeated equal columns.
type GridColumns struct {
	Repeat string // auto-fill or auto-fit, empty for a single column
	Min    Length
}

func parseGridColumns(v string) (GridColumns, bool) {
	v = strings.TrimSpace(v)
	if v == "none" || v == "1fr" {
		return GridColumns{}, true
	}
	if !strings.HasPrefix(v, "repeat(") || !strings.HasSuffix(v, ")") {
		return GridColumns{}, false
	}
	mode, track, ok := strings.Cut(v[len("repeat("):len(v)-1], ",")
	mode, track = strings.TrimSpace(mode), strings.TrimSpace(track)
	if !ok || (mode != "auto-fill" && mode != "auto-fit") ||
		!strings.HasPrefix(track, "minmax(") || !strings.HasSuffix(track, ")") {
		return GridColumns{}, false
	}
	minimum, fraction, ok := strings.Cut(track[len("minmax("):len(track)-1], ",")
	// Only 1fr is accepted here: the auto-repeated tracks are laid
	// out as equal columns, which cannot express any other factor.
	if !ok || strings.TrimSpace(fraction) != "1fr" {
		return GridColumns{}, false
	}
	length, ok := ParseLength(strings.TrimSpace(minimum))
	if !ok || length.Value < 0 || (length.Unit == UnitNone && length.Value != 0) ||
		length.Unit == UnitCalc || length.Unit == UnitMath {
		return GridColumns{}, false
	}
	return GridColumns{Repeat: mode, Min: length}, true
}

// parseGridAutoFlow parses grid-auto-flow ([row | column] || dense) and
// returns it normalised to "row", "row dense", "column" or "column dense".
// A missing direction means row, as in the CSS grammar.
func parseGridAutoFlow(v string) (string, bool) {
	fields := strings.Fields(strings.ToLower(v))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}
	dir, dense := "", false
	for _, f := range fields {
		switch f {
		case "row", "column":
			if dir != "" {
				return "", false
			}
			dir = f
		case "dense":
			if dense {
				return "", false
			}
			dense = true
		default:
			return "", false
		}
	}
	if dir == "" {
		dir = "row"
	}
	if dense {
		return dir + " dense", true
	}
	return dir, true
}

// GridLine is a parsed grid-column or grid-row value. Start and End
// are 1-based line numbers (negative counts back from the far edge
// of the explicit grid); 0 means that side is automatic. Span is the
// number of tracks the item covers when the value names one, as in
// "span 3" or "2 / span 3"; 0 means the value does not say, and the
// layout derives it from Start and End or defaults to 1.
type GridLine struct {
	Start int
	End   int
	Span  int
}

// ParseGridLine parses a grid-column or grid-row value: "auto", "3",
// "span 3", "2 / 5", "2 / span 3", "span 3 / 5", "auto / span 12" and
// the like. Named lines (idents) are not supported and make the
// value invalid, so the property is dropped and placement falls back
// to automatic, as it did before grid-column was parsed at all.
func ParseGridLine(value string) (GridLine, bool) {
	var gl GridLine
	parts := strings.Split(value, "/")
	if len(parts) > 2 {
		return gl, false
	}
	side := func(s string) (line, span int, ok bool) {
		s = strings.TrimSpace(s)
		if s == "auto" {
			return 0, 0, true
		}
		if rest, found := strings.CutPrefix(s, "span "); found {
			n, err := strconv.Atoi(strings.TrimSpace(rest))
			if err != nil || n < 1 {
				return 0, 0, false
			}
			return 0, n, true
		}
		n, err := strconv.Atoi(s)
		if err != nil || n == 0 {
			return 0, 0, false
		}
		return n, 0, true
	}
	line, span, ok := side(parts[0])
	if !ok {
		return gl, false
	}
	gl.Start, gl.Span = line, span
	if len(parts) == 2 {
		line, span, ok = side(parts[1])
		if !ok {
			return gl, false
		}
		switch {
		case line != 0:
			gl.End = line
		case span > 0:
			gl.Span = span
		}
	}
	return gl, true
}

// GridArea is a rectangular region in the explicit grid, with exclusive ends.
type GridArea struct {
	Row, Col, RowEnd, ColEnd int
}

// NamedGrid describes an explicit grid declared with the grid-template shorthand.
type NamedGrid struct {
	Areas   map[string]GridArea
	Columns []GridTrack
	// RowTracks holds one track per explicit row: the row sizes of a
	// grid-template shorthand, replaced by grid-template-rows when
	// that longhand is set. A row without a size is an Auto track.
	RowTracks []GridTrack
	Rows      int
}

type GridTrack struct {
	Size       Length
	MinContent bool
	Flex       bool
	// FlexFactor is the <number> of an fr track when Flex is set; the
	// parser always sets it (1fr gives 1, an explicit 0fr gives 0).
	FlexFactor float64
	Auto       bool
	MaxContent bool
	ZeroMin    bool
}

func parseNamedGrid(value string) (*NamedGrid, bool) {
	if strings.EqualFold(strings.TrimSpace(value), "none") {
		return nil, true
	}
	parts := splitTop(value, '/')
	if len(parts) != 2 {
		return nil, false
	}
	grid, ok := parseGridAreas(parts[0])
	tracks := parseGridTracks(parts[1])
	if !ok || grid == nil || len(grid.Columns) != len(tracks) {
		return nil, false
	}
	grid.Columns = tracks
	return grid, true
}

func parseGridTracks(value string) []GridTrack {
	return parseGridTrackList(value, true)
}

// parseGridTrackList parses a track list. allowRepeat is false for the
// body of a repeat(), where a nested repeat() is invalid.
func parseGridTrackList(value string, allowRepeat bool) []GridTrack {
	var tracks []GridTrack
	for _, token := range splitTokens(strings.ToLower(value)) {
		if strings.HasPrefix(token, "repeat(") {
			if !allowRepeat || !strings.HasSuffix(token, ")") {
				return nil
			}
			n, inner, ok := parseRepeatArgs(token)
			if !ok {
				return nil
			}
			sub := parseGridTrackList(inner, false)
			if len(sub) == 0 {
				return nil
			}
			for i := 0; i < n; i++ {
				tracks = append(tracks, sub...)
				if len(tracks) > 32 {
					return nil
				}
			}
			continue
		}
		track, ok := parseGridTrack(token)
		if !ok {
			return nil
		}
		tracks = append(tracks, track)
		if len(tracks) > 32 {
			return nil
		}
	}
	return tracks
}

// parseRepeatArgs splits a repeat() token into its count and its inner
// track list. The count must be a positive integer, so the auto-fill
// and auto-fit forms are rejected here (parseGridColumns handles the
// one supported auto form before this parser runs).
func parseRepeatArgs(token string) (int, string, bool) {
	inside := token[len("repeat(") : len(token)-1]
	depth, comma := 0, -1
	for i := 0; i < len(inside); i++ {
		switch inside[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return 0, "", false
			}
		case ',':
			if depth == 0 {
				if comma >= 0 {
					// A second top-level comma: tracks are
					// space-separated, so this is malformed.
					return 0, "", false
				}
				comma = i
			}
		}
	}
	if depth != 0 || comma < 0 {
		return 0, "", false
	}
	inner := strings.TrimSpace(inside[comma+1:])
	if inner == "" {
		return 0, "", false
	}
	n, err := strconv.Atoi(strings.TrimSpace(inside[:comma]))
	if err != nil || n <= 0 {
		return 0, "", false
	}
	return n, inner, true
}

// parseGridTrack parses one track sizing token.
func parseGridTrack(token string) (GridTrack, bool) {
	var track GridTrack
	switch token {
	case "min-content":
		track.MinContent = true
	case "auto":
		track.Auto = true
	case "max-content":
		track.MaxContent = true
	default:
		if factor, ok := parseFlexValue(token); ok {
			track.Flex = true
			track.FlexFactor = factor
			break
		}
		if inner, ok := strings.CutPrefix(token, "minmax("); ok && strings.HasSuffix(inner, ")") {
			lo, hi, ok := strings.Cut(inner[:len(inner)-1], ",")
			if !ok {
				return GridTrack{}, false
			}
			token = strings.TrimSpace(lo)
			hi = strings.TrimSpace(hi)
			switch hi {
			case "auto":
				// minmax(0, auto) grows like a 1fr track when the
				// free space is shared out.
				if token == "0" {
					track.Flex = true
					track.FlexFactor = 1
				}
			case "max-content":
				track.MaxContent = true
				track.ZeroMin = token == "0"
			default:
				factor, ok := parseFlexValue(hi)
				if !ok {
					return GridTrack{}, false
				}
				track.Flex = true
				track.FlexFactor = factor
			}
			if !track.Flex && !track.ZeroMin {
				return GridTrack{}, false
			}
		}
		size, ok := ParseLength(token)
		if !ok || size.Value < 0 || (size.Unit == UnitNone && size.Value != 0) {
			return GridTrack{}, false
		}
		track.Size = size
	}
	return track, true
}

// parseFlexValue parses a <flex> value such as "2fr" or "0.5fr" and
// returns its factor. The number is a CSS <number> (exponents are
// allowed) and must be nonnegative; "0fr" is valid.
func parseFlexValue(token string) (float64, bool) {
	num, ok := strings.CutSuffix(token, "fr")
	// Keep ParseFloat away from "inf", "nan" and hex floats, which
	// are not CSS numbers.
	if !ok || num == "" || strings.Trim(num, "0123456789.eE+-") != "" {
		return 0, false
	}
	factor, err := strconv.ParseFloat(num, 64)
	if err != nil || factor < 0 {
		return 0, false
	}
	return factor, true
}

func parseGridAreas(value string) (*NamedGrid, bool) {
	rows := strings.TrimSpace(value)
	if strings.EqualFold(rows, "none") {
		return nil, true
	}
	grid := &NamedGrid{Areas: map[string]GridArea{}}
	cells := map[string]int{}
	for rows != "" {
		quote := rows[0]
		if (quote != '"' && quote != 39) || grid.Rows == 32 {
			return nil, false
		}
		end := strings.IndexByte(rows[1:], quote)
		if end < 0 {
			return nil, false
		}
		row := strings.Fields(rows[1 : end+1])
		if grid.Rows == 0 && len(row) > 0 && len(row) <= 32 {
			grid.Columns = make([]GridTrack, len(row))
			for i := range grid.Columns {
				grid.Columns[i].Auto = true
			}
		}
		if len(row) == 0 || len(row) != len(grid.Columns) {
			return nil, false
		}
		for col, name := range row {
			if strings.Trim(name, ".") == "" {
				continue
			}
			area, exists := grid.Areas[name]
			if !exists {
				area = GridArea{Row: grid.Rows, Col: col}
			}
			area.Col = min(area.Col, col)
			area.ColEnd = max(area.ColEnd, col+1)
			area.RowEnd = grid.Rows + 1
			grid.Areas[name] = area
			cells[name]++
		}
		rows = strings.TrimSpace(rows[end+2:])
		// A row size may follow the row string in the grid-template
		// shorthand ("a" 80px "b" 1fr / ...). Record it as the row's
		// track; a row without one is auto. (The grid-template-areas
		// longhand grammar has no row sizes, but this parser is shared;
		// the cascade only adopts RowTracks from the shorthand and
		// from grid-template-rows, never from the areas longhand.)
		track := GridTrack{Auto: true}
		if tokens := splitTokens(rows); len(tokens) > 0 && tokens[0][0] != '"' && tokens[0][0] != 39 {
			if parsed, ok := parseGridTrack(strings.ToLower(tokens[0])); ok {
				track = parsed
				rows = strings.TrimSpace(rows[len(tokens[0]):])
			}
		}
		grid.RowTracks = append(grid.RowTracks, track)
		grid.Rows++
	}
	for name, area := range grid.Areas {
		if (area.RowEnd-area.Row)*(area.ColEnd-area.Col) != cells[name] {
			return nil, false
		}
	}
	return grid, grid.Rows > 0
}

func validGridArea(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for i, r := range value {
		if r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}
