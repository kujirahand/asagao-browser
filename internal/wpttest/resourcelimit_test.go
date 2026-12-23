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
