//go:build browser && !darwin

package viewer

import "gioui.org/app"

// topSafeInsetDp は macOS 以外では常に 0（上端のセーフエリアを考慮しない）。
func topSafeInsetDp(app.ViewEvent) float32 { return 0 }
