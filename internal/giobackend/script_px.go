package giobackend

import "math"

// scriptPx converts a layout length in points to the CSS pixels scripts
// see. Layout subtracts accumulated page positions, so equal boxes at
// different places come out a few 1e-13 apart; rounding to a millionth of
// a pixel, far below anything drawn, makes them compare equal in scripts,
// as browsers' fixed-point layout units do.
func scriptPx(pt float64) float64 {
	return math.Round(pt/0.75*1e6) / 1e6
}
