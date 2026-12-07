package clog

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestLevelColors(t *testing.T) {
	cases := []struct {
		name string
		emit func(*Logger)
		want string
	}{
		{"error", func(l *Logger) { l.Errorf("boom %d\n", 1) }, "\x1b[31mboom 1\x1b[0m\n"},
		{"warn", func(l *Logger) { l.Warnf("careful\n") }, "\x1b[33mcareful\x1b[0m\n"},
		{"info", func(l *Logger) { l.Infof("plain\n") }, "plain\n"},
		{"debug", func(l *Logger) { l.Debugf("trace\n") }, "\x1b[90mtrace\x1b[0m\n"},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		c.emit(New(&buf, true))
		if buf.String() != c.want {
			t.Errorf("%s: got %q, want %q", c.name, buf.String(), c.want)
		}
	}
}

func TestColorOffIsPlain(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.Errorf("e %s\n", "x")
	l.Warnf("w\n")
	l.Infof("i\n")
	l.Debugf("d\n")
	if got := buf.String(); got != "e x\nw\ni\nd\n" {
		t.Errorf("got %q", got)
	}
	if strings.Contains(buf.String(), "\x1b") {
		t.Error("ANSI code in uncolored output")
	}
}

func TestNoNewlineAndEmpty(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, true)
	l.Errorf("no newline")
	l.Errorf("\n")
	if got := buf.String(); got != "\x1b[31mno newline\x1b[0m\n" {
		t.Errorf("got %q", got)
	}
}

func TestColorEnabledNonTerminal(t *testing.T) {
	t.Setenv("TERM", "xterm")
	if ColorEnabled(&bytes.Buffer{}) {
		t.Error("a buffer must not get color")
	}
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if ColorEnabled(f) {
		t.Error("a regular file must not get color")
	}
	if NewAuto(&bytes.Buffer{}).Color() {
		t.Error("NewAuto on a buffer must be uncolored")
	}
}

func TestColorEnabledTerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/null", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no character device available")
	}
	defer tty.Close()
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "") // registers the restore; then really unset it
	os.Unsetenv("NO_COLOR")
	if !ColorEnabled(tty) {
		t.Error("a character device should get color")
	}
	t.Setenv("TERM", "dumb")
	if ColorEnabled(tty) {
		t.Error("TERM=dumb must disable color")
	}
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	if ColorEnabled(tty) {
		t.Error("an empty NO_COLOR must still disable color")
	}
	t.Setenv("NO_COLOR", "1")
	if ColorEnabled(tty) {
		t.Error("NO_COLOR must disable color")
	}
}

func TestPaintMultipleTrailingNewlines(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, true).Errorf("msg\n\n")
	if got := buf.String(); got != "\x1b[31mmsg\x1b[0m\n\n" {
		t.Errorf("got %q", got)
	}
}

func TestColorEnabledOSSupport(t *testing.T) {
	tty, err := os.OpenFile("/dev/null", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no character device available")
	}
	defer tty.Close()
	orig := terminalSupportsANSI
	defer func() { terminalSupportsANSI = orig }()
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	os.Unsetenv("NO_COLOR")

	terminalSupportsANSI = func(*os.File) bool { return false }
	if ColorEnabled(tty) {
		t.Error("a console without ANSI support must not get color")
	}
	terminalSupportsANSI = func(*os.File) bool { return true }
	if !ColorEnabled(tty) {
		t.Error("a console with ANSI support should get color")
	}
	t.Setenv("NO_COLOR", "1")
	if ColorEnabled(tty) {
		t.Error("NO_COLOR must win over OS support")
	}
}

func TestJSConsoleHandler(t *testing.T) {
	var quiet, loud bytes.Buffer
	q := JSConsoleHandler(New(&quiet, false), false)
	l := JSConsoleHandler(New(&loud, false), true)
	for _, lv := range []string{"log", "warn", "error"} {
		q(lv, "m-"+lv)
		l(lv, "m-"+lv)
	}
	if quiet.String() != "console.error: m-error\n" {
		t.Errorf("quiet: %q", quiet.String())
	}
	if loud.String() != "console.log: m-log\nconsole.warn: m-warn\nconsole.error: m-error\n" {
		t.Errorf("loud: %q", loud.String())
	}
}
