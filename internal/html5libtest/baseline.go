//go:build html5lib

package html5libtest

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

const baselineFile = "baseline.txt"

// readBaseline returns the baseline's "<key> <class>" lines.
func readBaseline() ([]string, error) {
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

// finish logs the summary for one suite and checks the actual failures
// (key "<kind>:<file>#<n>" -> class) against the baseline. With
// UPDATE_BASELINE=1 it instead rewrites the suite's part of baseline.txt.
func finish(t *testing.T, kind string, total, skipped int, fails map[string]string) {
	t.Helper()
	actual := make([]string, 0, len(fails))
	for k, c := range fails {
		actual = append(actual, k+" "+c)
	}
	sort.Strings(actual)

	run := total - skipped
	pass := run - len(fails)
	rate := 0.0
	if run > 0 {
		rate = 100 * float64(pass) / float64(run)
	}
	t.Logf("%s: total=%d skipped=%d pass=%d known-fail=%d match=%.1f%%",
		kind, total, skipped, pass, len(fails), rate)

	old, err := readBaseline()
	if err != nil {
		t.Fatal(err)
	}
	prefix := kind + ":"
	if os.Getenv("UPDATE_BASELINE") == "1" {
		merged := append([]string(nil), actual...)
		for _, l := range old {
			if !strings.HasPrefix(l, prefix) {
				merged = append(merged, l)
			}
		}
		sort.Strings(merged)
		if err := os.WriteFile(baselineFile, []byte(strings.Join(merged, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("baseline updated: %d %s entries", len(actual), kind)
		return
	}

	want := map[string]bool{}
	for _, l := range old {
		if strings.HasPrefix(l, prefix) {
			want[l] = true
		}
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
		t.Log("run with UPDATE_BASELINE=1 to regenerate baseline.txt")
	}
}
