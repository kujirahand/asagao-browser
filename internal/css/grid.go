package css

import "strings"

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

// GridArea is a rectangular region in the explicit grid, with exclusive ends.
type GridArea struct {
	Row, Col, RowEnd, ColEnd int
}

// NamedGrid describes an explicit grid declared with the grid-template shorthand.
type NamedGrid struct {
	Areas   map[string]GridArea
	Columns []GridTrack
	Rows    int
}

type GridTrack struct {
	Size       Length
	MinContent bool
	Flex       bool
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
	var tracks []GridTrack
	for _, token := range splitTokens(strings.ToLower(value)) {
		var track GridTrack
		switch token {
		case "min-content":
			track.MinContent = true
		case "auto":
			track.Auto = true
		case "max-content":
			track.MaxContent = true
		case "1fr":
			track.Flex = true
		default:
			if inner, ok := strings.CutPrefix(token, "minmax("); ok && strings.HasSuffix(inner, ")") {
				lo, hi, ok := strings.Cut(inner[:len(inner)-1], ",")
				if !ok {
					return nil
				}
				token = strings.TrimSpace(lo)
				switch strings.TrimSpace(hi) {
				case "1fr":
					track.Flex = true
				case "auto":
					track.Flex = token == "0"
				case "max-content":
					track.MaxContent = true
					track.ZeroMin = token == "0"
				default:
					return nil
				}
				if !track.Flex && !track.ZeroMin {
					return nil
				}
			}
			size, ok := ParseLength(token)
			if !ok || size.Value < 0 || (size.Unit == UnitNone && size.Value != 0) {
				return nil
			}
			track.Size = size
		}
		tracks = append(tracks, track)
		if len(tracks) > 32 {
			return nil
		}
	}
	return tracks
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
		for _, size := range []string{"min-content", "auto", "1fr"} {
			if strings.HasPrefix(rows, size) {
				rows = strings.TrimSpace(rows[len(size):])
				break
			}
		}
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
