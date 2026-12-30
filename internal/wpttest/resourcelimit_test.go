//go:build wpt

package wpttest

import (
	"os"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// TestExcludedByLimit pins the Issue #888 rule: a file whose
// session recorded a job-limit firing is kept out of the baseline
// comparison, and a file without one is compared as before.
func TestExcludedByLimit(t *testing.T) {
	if excludedByLimit(fileReport{}) {
		t.Error("a report with no limit events must be compared")
	}
	rep := fileReport{LimitEvents: []scripting.JobLimitEvent{
		{Kind: "time", Stage: 1, Job: "other"},
	}}
	if !excludedByLimit(rep) {
		t.Error("a report with a fired limit must be excluded")
	}
}

// TestDescribeLimitEvents pins the one-line summary used in the
// resource-limit log line, so the firing stays identifiable (kind,
// stage, job) from the log alone.
func TestDescribeLimitEvents(t *testing.T) {
	got := describeLimitEvents([]scripting.JobLimitEvent{
		{Kind: "time", Stage: 2, Job: "busy"},
		{Kind: "memory", Job: "alloc"},
	})
	for _, want := range []string{"time", "stage 2", `"busy"`, "memory", `"alloc"`} {
		if !strings.Contains(got, want) {
			t.Errorf("describeLimitEvents = %q, want it to contain %q", got, want)
		}
	}
	if got := describeLimitEvents(nil); got != "" {
		t.Errorf("describeLimitEvents(nil) = %q, want empty", got)
	}
}

// TestCompareBaselineExcludedFiles pins the Issue #951 rule: the
// baseline entries of a file excluded by a job limit are not reported
// as fixed, while the other files are compared as before.
func TestCompareBaselineExcludedFiles(t *testing.T) {
	old := []string{
		"wpt:limited.html#0 fail",
		"wpt:limited.html#3 timeout",
		"wpt:other.html#1 fail",
		"wpt:other.html#2 fail",
	}
	actual := []string{
		"wpt:other.html#1 fail",
		"wpt:other.html#5 fail",
	}
	excluded := map[string]bool{"limited.html": true}
	newFails, fixed := compareBaseline(old, actual, excluded)
	if want := []string{"wpt:other.html#5 fail"}; strings.Join(newFails, "\n") != strings.Join(want, "\n") {
		t.Errorf("newFails = %q, want %q", newFails, want)
	}
	if want := []string{"wpt:other.html#2 fail"}; strings.Join(fixed, "\n") != strings.Join(want, "\n") {
		t.Errorf("fixed = %q, want %q", fixed, want)
	}

	// Without the exclusion the same entries are reported as fixed.
	_, fixed = compareBaseline(old, actual, nil)
	if len(fixed) != 3 {
		t.Errorf("fixed without exclusion = %q, want 3 entries", fixed)
	}
}

// TestMergeBaselineKeepsExcludedFiles pins the UPDATE_BASELINE=1 side
// of Issue #951: an excluded file's old entries survive the rewrite,
// while stale entries of a compared file are dropped.
func TestMergeBaselineKeepsExcludedFiles(t *testing.T) {
	old := []string{
		"wpt:limited.html#0 fail",
		"wpt:other.html#1 fail",
		"wpt:other.html#2 fail",
	}
	actual := []string{
		"wpt:other.html#1 fail",
		"wpt:other.html#5 fail",
	}
	got := mergeBaseline(old, actual, map[string]bool{"limited.html": true})
	want := []string{
		"wpt:limited.html#0 fail",
		"wpt:other.html#1 fail",
		"wpt:other.html#5 fail",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("mergeBaseline = %q, want %q", got, want)
	}
	if got := mergeBaseline(old, actual, nil); strings.Join(got, "\n") != strings.Join(actual, "\n") {
		t.Errorf("mergeBaseline without exclusion = %q, want %q", got, actual)
	}
}

// TestBaselineFileOf pins the file extraction from a baseline line.
func TestBaselineFileOf(t *testing.T) {
	for line, want := range map[string]string{
		"wpt:positional-methods.html#12 fail": "positional-methods.html",
		"wpt:a.html#- no-results":             "a.html",
		"wpt:a.html#0":                        "a.html",
		"wpt:a#b.html#0 fail":                 "a#b.html",
		"a.html#0 fail":                       "",
	} {
		if got := baselineFileOf(line); got != want {
			t.Errorf("baselineFileOf(%q) = %q, want %q", line, got, want)
		}
	}
}

// TestCompareBaselineExcludedActual pins that an excluded file is
// skipped on the actual side too: its lines are not new failures.
func TestCompareBaselineExcludedActual(t *testing.T) {
	old := []string{"wpt:other.html#1 fail"}
	actual := []string{
		"wpt:limited.html#4 fail",
		"wpt:other.html#1 fail",
		"wpt:other.html#2 fail",
	}
	newFails, fixed := compareBaseline(old, actual, map[string]bool{"limited.html": true})
	if want := []string{"wpt:other.html#2 fail"}; strings.Join(newFails, "\n") != strings.Join(want, "\n") {
		t.Errorf("newFails = %q, want %q", newFails, want)
	}
	if len(fixed) != 0 {
		t.Errorf("fixed = %q, want none", fixed)
	}
}

// TestCompareBaselineUnprefixedLine pins that a line without the
// "wpt:" prefix is not treated as belonging to an excluded file, so
// its missing entry still counts as fixed.
func TestCompareBaselineUnprefixedLine(t *testing.T) {
	old := []string{"limited.html#0 fail"}
	_, fixed := compareBaseline(old, nil, map[string]bool{"limited.html": true})
	if want := []string{"limited.html#0 fail"}; strings.Join(fixed, "\n") != strings.Join(want, "\n") {
		t.Errorf("fixed = %q, want %q", fixed, want)
	}
}

// TestMergeBaselineNoDuplicate pins that an excluded file's old line
// already present in actual is written once.
func TestMergeBaselineNoDuplicate(t *testing.T) {
	old := []string{"wpt:limited.html#0 fail"}
	actual := []string{"wpt:limited.html#0 fail", "wpt:other.html#1 fail"}
	got := mergeBaseline(old, actual, map[string]bool{"limited.html": true})
	if strings.Join(got, "\n") != strings.Join(actual, "\n") {
		t.Errorf("mergeBaseline = %q, want %q", got, actual)
	}
}

// TestTamperedFilesSkippedAsResourceLimit pins the reclassification
// of the six NodeList tampered files (Issue #888): their single
// subtest runs a loop that needs ~11s in one job, always past the
// 5s job limit, so the only result the harness ever collected was
// the limit's interrupt (or its side effects), not a DOM verdict.
// Like name-validation they live in skippedFiles with a reason, and
// the nodes baseline no longer records them as failures.
func TestTamperedFilesSkippedAsResourceLimit(t *testing.T) {
	names := []string{
		"NodeList-static-length-getter-tampered-1.html",
		"NodeList-static-length-getter-tampered-2.html",
		"NodeList-static-length-getter-tampered-3.html",
		"NodeList-static-length-getter-tampered-indexOf-1.html",
		"NodeList-static-length-getter-tampered-indexOf-2.html",
		"NodeList-static-length-getter-tampered-indexOf-3.html",
	}
	for _, n := range names {
		reason, ok := skippedFiles["dom/nodes"][n]
		if !ok {
			t.Errorf("%s: not in skippedFiles", n)
			continue
		}
		if reason != "session-resource-limit-always" {
			t.Errorf("%s: skip reason = %q, want %q", n, reason, "session-resource-limit-always")
		}
	}
	b, err := os.ReadFile("baseline-nodes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "tampered") {
		t.Error("baseline-nodes.txt still records a tampered file")
	}
}
