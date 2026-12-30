//go:build wpt

package wpttest

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"
)

// dummyFails returns n failures keyed like real ones.
func dummyFails(n int) map[string]string {
	fails := make(map[string]string, n)
	for i := 0; i < n; i++ {
		fails[fmt.Sprintf("wpt:x.html#%d", i)] = "fail"
	}
	return fails
}

// TestFinishSummaryAccounting checks that the summary counts only
// collected subtests: skipped and resource-limited files are not
// subtracted from the subtest total (Issue #945).
func TestFinishSummaryAccounting(t *testing.T) {
	// The baseline file does not exist; UPDATE_BASELINE=1 makes finish
	// write it into the temp dir instead of reporting the dummy
	// failures as new ones.
	t.Setenv("UPDATE_BASELINE", "1")

	cases := []struct {
		name     string
		total    int
		skipped  int
		limited  map[string]bool
		fails    int
		wantPass int
		wantRate float64
	}{
		{"hr-time", 9, 8, map[string]bool{}, 7, 2, 22.22},
		{"all-pass", 1599, 3, map[string]bool{}, 0, 1599, 100},
		{"resource-limited", 100, 0, map[string]bool{"a.html": true, "b.html": true}, 10, 90, 90},
		{"zero-total", 0, 5, map[string]bool{}, 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			baselineFile := filepath.Join(t.TempDir(), "baseline.txt")
			pass, rate := finish(t, c.name, baselineFile, c.total, c.skipped, c.limited, dummyFails(c.fails))
			if pass != c.wantPass {
				t.Errorf("pass = %d, want %d", pass, c.wantPass)
			}
			if !(math.Abs(rate-c.wantRate) <= 0.01) {
				t.Errorf("rate = %.4f, want %.2f", rate, c.wantRate)
			}
		})
	}
}
