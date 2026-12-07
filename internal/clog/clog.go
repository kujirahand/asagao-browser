// Package clog writes console messages with an optional ANSI color per
// level: errors in red, warnings in yellow, information as is and debug
// output in gray (Issue #456).
//
// Color is only for people: it is on when the destination is a terminal
// (an *os.File that is a character device) and neither NO_COLOR is set
// nor TERM is "dumb". Written to a pipe, a file or a buffer, the output is
// byte-for-byte what fmt.Fprintf would have written.
package clog

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// ANSI escape sequences used by the levels.
const (
	Red    = "\x1b[31m"
	Yellow = "\x1b[33m"
	Gray   = "\x1b[90m"
	Reset  = "\x1b[0m"
)

// ColorEnabled reports whether w should receive colored output: w must be
// a terminal, NO_COLOR must be unset (an empty value still counts as set)
// and TERM must not be "dumb".
func ColorEnabled(w io.Writer) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok || f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// Logger writes leveled messages to one destination. Each message goes out
// in a single Write call, and calls from several goroutines are serialized.
type Logger struct {
	w     io.Writer
	color bool
	mu    *sync.Mutex
}

// New returns a Logger that colors its output exactly when color is true.
func New(w io.Writer, color bool) *Logger {
	return &Logger{w: w, color: color, mu: &sync.Mutex{}}
}

// NewAuto returns a Logger whose color is decided by ColorEnabled(w).
func NewAuto(w io.Writer) *Logger {
	return New(w, ColorEnabled(w))
}

// Color reports whether the Logger colors its output.
func (l *Logger) Color() bool { return l.color }

// Errorf writes the message in red. Like fmt.Fprintf it adds no newline.
func (l *Logger) Errorf(format string, args ...any) { l.write(Red, format, args) }

// Warnf writes the message in yellow.
func (l *Logger) Warnf(format string, args ...any) { l.write(Yellow, format, args) }

// Infof writes the message without color.
func (l *Logger) Infof(format string, args ...any) { l.write("", format, args) }

// Debugf writes the message in gray.
func (l *Logger) Debugf(format string, args ...any) { l.write(Gray, format, args) }

func (l *Logger) write(code, format string, args []any) {
	s := fmt.Sprintf(format, args...)
	if l.color && code != "" {
		s = paint(code, s)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	io.WriteString(l.w, s)
}

// paint wraps s in code and Reset. A trailing newline stays outside the
// colored span so the terminal does not paint the line break.
func paint(code, s string) string {
	body, nl := s, ""
	if n := len(body); n > 0 && body[n-1] == '\n' {
		body, nl = body[:n-1], "\n"
	}
	if body == "" {
		return s
	}
	return code + body + Reset + nl
}

// Errorf, Warnf, Infof and Debugf write to w with the color decided
// automatically (see NewAuto), for one-off messages.
func Errorf(w io.Writer, format string, args ...any) { NewAuto(w).Errorf(format, args...) }
func Warnf(w io.Writer, format string, args ...any)  { NewAuto(w).Warnf(format, args...) }
func Infof(w io.Writer, format string, args ...any)  { NewAuto(w).Infof(format, args...) }
func Debugf(w io.Writer, format string, args ...any) { NewAuto(w).Debugf(format, args...) }
