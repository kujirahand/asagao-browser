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

// baselineFileOf returns the file name of a "wpt:<file>#<index> <class>"
// baseline line. The file is cut at the last '#' (the index after it
// is digits or "-"), so a '#' inside the file name still parses. A
// line without the "wpt:" prefix yields "", which never names an
// excluded file.
func baselineFileOf(line string) string {
	key, _, _ := strings.Cut(line, " ")
	rest, ok := strings.CutPrefix(key, "wpt:")
	if !ok {
		return ""
	}
	if i := strings.LastIndex(rest, "#"); i >= 0 {
		return rest[:i]
	}
	return rest
}

// compareBaseline returns the actual lines missing from old (newFails)
// and the old lines missing from actual (fixed, sorted). A file in
// excluded is skipped for the whole comparison: it produced no
// results this run, so its old entries are unverified, not fixed, and
// its actual lines are not new failures (Issue #951).
func compareBaseline(old, actual []string, excluded map[string]bool) (newFails, fixed []string) {
	want := map[string]bool{}
	for _, l := range old {
		want[l] = true
	}
	got := map[string]bool{}
	for _, l := range actual {
		got[l] = true
		if !want[l] && !excluded[baselineFileOf(l)] {
			newFails = append(newFails, l)
		}
	}
	for l := range want {
		if !got[l] && !excluded[baselineFileOf(l)] {
			fixed = append(fixed, l)
		}
	}
	sort.Strings(fixed)
	return newFails, fixed
}

// mergeBaseline returns the lines UPDATE_BASELINE=1 writes: actual
// plus the old lines of the files in excluded, sorted, so a
// regeneration under load does not drop those files' entries (Issue
// #951). An old line already in actual is not added twice.
func mergeBaseline(old, actual []string, excluded map[string]bool) []string {
	out := append([]string(nil), actual...)
	inActual := map[string]bool{}
	for _, l := range actual {
		inActual[l] = true
	}
	for _, l := range old {
		if excluded[baselineFileOf(l)] && !inActual[l] {
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

// finish logs the summary for one area (kind is the area label,
// e.g. "wpt-traversal") and checks the actual failures
// (key "wpt:<file>#<index>" -> class) against the area's baseline
// file. limited holds the files excluded from the comparison
// because a job limit fired while they ran (Issue #888); like
// skipped files they are outside the run the pass-rate describes,
// and their baseline entries are neither reported as fixed nor
// dropped by UPDATE_BASELINE=1, which keeps them as they were
// (Issue #951). With UPDATE_BASELINE=1 it instead rewrites that file.
//
// total counts only the subtests of files that ran: skipped and
// resource-limited files contribute neither subtests nor failures, so
// their counts are not subtracted again. They count files, not
// subtests; subtracting them mixes units and can drive pass negative
// in an area where most files are skipped (hr-time, Issue #945).
// finish returns the pass count and pass-rate it logged.
func finish(t *testing.T, kind, baselineFile string, total, skipped int, limited map[string]bool, fails map[string]string) (pass int, rate float64) {
	t.Helper()
	resLimited := len(limited)
	actual := make([]string, 0, len(fails))
	for k, c := range fails {
		actual = append(actual, k+" "+c)
	}
	sort.Strings(actual)

	run := total
	pass = run - len(fails)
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
		merged := mergeBaseline(old, actual, limited)
		if err := os.WriteFile(baselineFile, []byte(strings.Join(merged, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("baseline updated: %d entries", len(merged))
		return pass, rate
	}

	newFails, fixed := compareBaseline(old, actual, limited)
	if len(newFails) > 0 {
		t.Errorf("%s: %d failure(s) not in baseline:\n%s", kind, len(newFails), strings.Join(newFails, "\n"))
	}
	if len(fixed) > 0 {
		t.Errorf("%s: %d baseline entr(ies) now fixed or changed (remove or update):\n%s", kind, len(fixed), strings.Join(fixed, "\n"))
	}
	if len(newFails) > 0 || len(fixed) > 0 {
		t.Log("run with UPDATE_BASELINE=1 to regenerate " + baselineFile)
	}
	return pass, rate
}
