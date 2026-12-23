//go:build wpt

package wpttest

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// readBaseline returns the baseline file's "<key> <class>" lines.
func readBaseline(baselineFile string) ([]string, error) {
	b, err := os.ReadFile(baselineFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			key, _, _ := strings.Cut(l, " ")
			if seen[key] {
				return nil, fmt.Errorf("%s: duplicate key %q", baselineFile, key)
			}
			seen[key] = true
			out = append(out, l)
		}
	}
	return out, nil
}

// finish logs the summary for one area (kind is the area label,
// e.g. "wpt-traversal") and checks the actual failures
// (key "wpt:<file>#<index>" -> class) against the area's baseline
// file. resLimited counts the files excluded from the comparison
// because a job limit fired while they ran (Issue #888); like
// skipped files they are outside the run the pass-rate describes.
// With UPDATE_BASELINE=1 it instead rewrites that file.
func finish(t *testing.T, kind, baselineFile string, total, skipped, resLimited int, fails map[string]string) {
	t.Helper()
	actual := make([]string, 0, len(fails))
	for k, c := range fails {
		actual = append(actual, k+" "+c)
	}
	sort.Strings(actual)

	run := total - skipped - resLimited
	pass := run - len(fails)
	rate := 0.0
	if run > 0 {
		rate = 100 * float64(pass) / float64(run)
	}
	t.Logf("%s: total=%d skipped=%d resource-limit=%d pass=%d known-fail=%d pass-rate=%.1f%%",
		kind, total, skipped, resLimited, pass, len(fails), rate)

	old, err := readBaseline(baselineFile)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_BASELINE") == "1" {
		sort.Strings(actual)
		if err := os.WriteFile(baselineFile, []byte(strings.Join(actual, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("baseline updated: %d entries", len(actual))
		return
	}

	want := map[string]bool{}
	for _, l := range old {
		want[l] = true
	}
	got := map[string]bool{}
	var newFails, fixed []string
	for _, l := range actual {
		got[l] = true
		if !want[l] {
			newFails = append(newFails, l)
		}
	}
	for l := range want {
		if !got[l] {
			fixed = append(fixed, l)
		}
	}
	sort.Strings(fixed)
	if len(newFails) > 0 {
		t.Errorf("%s: %d failure(s) not in baseline:\n%s", kind, len(newFails), strings.Join(newFails, "\n"))
	}
	if len(fixed) > 0 {
		t.Errorf("%s: %d baseline entr(ies) now fixed or changed (remove or update):\n%s", kind, len(fixed), strings.Join(fixed, "\n"))
	}
	if len(newFails) > 0 || len(fixed) > 0 {
		t.Log("run with UPDATE_BASELINE=1 to regenerate " + baselineFile)
	}
}
