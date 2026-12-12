//go:build browser

package viewer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/fontfetch"
)

type fetchHarness struct {
	deps   fallbackFontDeps
	fetchN int
	gotID  string
	gotPkg fontdefaults.Package
	logs   []string
}

// newFetchHarness returns deps whose gates all pass.
func newFetchHarness() *fetchHarness {
	h := &fetchHarness{}
	pkg := fontdefaults.Package{License: "test", Download: &fontdefaults.Download{URL: "https://example.invalid/x.zip"}}
	h.deps = fallbackFontDeps{
		mode:   "auto",
		needs:  func() bool { return true },
		pick:   func() (string, fontdefaults.Package, bool) { return "pkg", pkg, true },
		should: func(string, fontdefaults.Package) bool { return true },
		fetch: func(_ context.Context, id string, p fontdefaults.Package) error {
			h.fetchN++
			h.gotID, h.gotPkg = id, p
			return nil
		},
		logf: func(format string, args ...any) {
			h.logs = append(h.logs, fmt.Sprintf(format, args...))
		},
	}
	return h
}

func TestRunFallbackFontFetchGates(t *testing.T) {
	tests := []struct {
		name string
		edit func(*fallbackFontDeps)
	}{
		{"off", func(d *fallbackFontDeps) { d.mode = "off" }},
		{"no package", func(d *fallbackFontDeps) {
			d.pick = func() (string, fontdefaults.Package, bool) { return "", fontdefaults.Package{}, false }
		}},
		{"not needed", func(d *fallbackFontDeps) { d.needs = func() bool { return false } }},
		{"should not", func(d *fallbackFontDeps) {
			d.should = func(string, fontdefaults.Package) bool { return false }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFetchHarness()
			tt.edit(&h.deps)
			runFallbackFontFetch(context.Background(), h.deps)
			if h.fetchN != 0 {
				t.Errorf("fetch called %d times, want 0", h.fetchN)
			}
			if len(h.logs) != 0 {
				t.Errorf("unexpected log lines: %v", h.logs)
			}
		})
	}
}

func TestRunFallbackFontFetchOffSkipsEverything(t *testing.T) {
	h := newFetchHarness()
	h.deps.mode = "off"
	called := false
	h.deps.pick = func() (string, fontdefaults.Package, bool) { called = true; return "", fontdefaults.Package{}, false }
	h.deps.needs = func() bool { called = true; return true }
	runFallbackFontFetch(context.Background(), h.deps)
	if called {
		t.Error("mode off must not evaluate any other gate")
	}
}

func TestRunFallbackFontFetchSuccess(t *testing.T) {
	h := newFetchHarness()
	runFallbackFontFetch(context.Background(), h.deps)
	if h.fetchN != 1 || h.gotID != "pkg" || h.gotPkg.Download == nil {
		t.Fatalf("fetch called %d times with %q, %+v", h.fetchN, h.gotID, h.gotPkg)
	}
	if len(h.logs) != 1 || !strings.Contains(h.logs[0], "downloaded") || !strings.Contains(h.logs[0], "restart") {
		t.Errorf("logs = %v", h.logs)
	}
	if !strings.HasPrefix(h.logs[0], "font configuration:") {
		t.Errorf("log line lacks the prefix: %q", h.logs[0])
	}
}

func TestRunFallbackFontFetchErrors(t *testing.T) {
	h := newFetchHarness()
	h.deps.fetch = func(context.Context, string, fontdefaults.Package) error { return errors.New("boom") }
	runFallbackFontFetch(context.Background(), h.deps)
	if len(h.logs) != 1 || !strings.Contains(h.logs[0], "could not download") || !strings.Contains(h.logs[0], "boom") {
		t.Errorf("logs = %v", h.logs)
	}

	h = newFetchHarness()
	h.deps.fetch = func(context.Context, string, fontdefaults.Package) error {
		return fmt.Errorf("wrapped: %w", fontfetch.ErrLocked)
	}
	runFallbackFontFetch(context.Background(), h.deps)
	if len(h.logs) != 1 || !strings.Contains(h.logs[0], "skipped") || strings.Contains(h.logs[0], "could not") {
		t.Errorf("ErrLocked must be logged as a skip: %v", h.logs)
	}
}

// recordNotify attaches a notify callback that records the states.
func recordNotify(h *fetchHarness) *[]fontNoticeState {
	var got []fontNoticeState
	h.deps.notify = func(s fontNoticeState) { got = append(got, s) }
	return &got
}

func TestRunFallbackFontFetchNotify(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want []fontNoticeState
	}{
		{"success", nil, []fontNoticeState{fontNoticeDownloading, fontNoticeDownloaded}},
		{"error", errors.New("boom"), []fontNoticeState{fontNoticeDownloading, fontNoticeFailed}},
		{"locked", fmt.Errorf("wrapped: %w", fontfetch.ErrLocked), []fontNoticeState{fontNoticeDownloading, fontNoticeNone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFetchHarness()
			got := recordNotify(h)
			h.deps.fetch = func(context.Context, string, fontdefaults.Package) error { return tt.err }
			runFallbackFontFetch(context.Background(), h.deps)
			if fmt.Sprint(*got) != fmt.Sprint(tt.want) {
				t.Errorf("notify = %v, want %v", *got, tt.want)
			}
		})
	}
}

func TestRunFallbackFontFetchNotifySkippedByGates(t *testing.T) {
	h := newFetchHarness()
	got := recordNotify(h)
	h.deps.needs = func() bool { return false }
	runFallbackFontFetch(context.Background(), h.deps)
	h.deps.mode = "off"
	runFallbackFontFetch(context.Background(), h.deps)
	if len(*got) != 0 {
		t.Errorf("notify called despite failing gates: %v", *got)
	}
}
