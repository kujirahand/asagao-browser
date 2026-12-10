//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"testing"
)

func testConsoleLog() *consoleLog {
	l := new(consoleLog)
	l.add("log", "a")
	l.add("warn", "b")
	l.add("error", "c")
	l.add("[error]", "d")
	l.add("[lint]", "x.html:1: error code msg")
	l.add("[lint]", "x.html:2: warning code msg")
	l.add(">", "e")
	return l
}

func TestSnapshotFiltered(t *testing.T) {
	l := testConsoleLog()
	tests := []struct {
		f    consoleFilter
		want string
	}{
		{filterAll, "log a\nwarn b\nerror c\n[error] d\n[lint] x.html:1: error code msg\n[lint] x.html:2: warning code msg\n> e"},
		{filterErrors, "error c\n[error] d\n[lint] x.html:1: error code msg"},
		{filterWarnings, "warn b\nerror c\n[error] d\n[lint] x.html:1: error code msg\n[lint] x.html:2: warning code msg"},
	}
	for _, tt := range tests {
		got, _, changed := l.snapshotFiltered(^uint64(0), tt.f)
		if !changed || got != tt.want {
			t.Errorf("filter %d = %q (changed %v), want %q", tt.f, got, changed, tt.want)
		}
	}
	if all, _, _ := l.snapshot(^uint64(0)); all != tests[0].want {
		t.Errorf("snapshot = %q", all)
	}
}

func TestConsoleLogCounts(t *testing.T) {
	errs, warns := testConsoleLog().counts()
	if errs != 3 || warns != 2 {
		t.Errorf("counts = %d, %d; want 3, 2", errs, warns)
	}
}

func TestSaveConsoleLogTo(t *testing.T) {
	dir := t.TempDir()
	path, err := saveConsoleLogTo("line1\nline2", filepath.Join(dir, "dl"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "line1\nline2" {
		t.Errorf("content = %q, err %v", data, err)
	}
	if filepath.Base(path) != "console.log.txt" {
		t.Errorf("path = %q", path)
	}
}

func TestNoteResourceIssues(t *testing.T) {
	lp := loadedPage{consoleLogs: new(consoleLog)}
	noteResourceIssues(&lp, []string{"a.png"}, []string{"b.css"})
	got, _, _ := lp.consoleLogs.snapshot(^uint64(0))
	if want := "error resource failed: a.png\nwarn resource skipped: b.css"; got != want {
		t.Errorf("snapshot = %q, want %q", got, want)
	}
	noteResourceIssues(&loadedPage{}, []string{"x"}, nil) // nil-safe
}
