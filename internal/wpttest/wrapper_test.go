//go:build wpt

package wpttest

import (
	"reflect"
	"strings"
	"testing"
)

func TestScriptMetadata(t *testing.T) {
	src := "// META: title=A & B\r\n// META: script=/common/gc.js\n// META: variant=?a=1&b\n'use strict';\n// META: script=late.js\n"
	want := []scriptMeta{{"title", "A & B"}, {"script", "/common/gc.js"}, {"variant", "?a=1&b"}}
	if got := scriptMetadata(src); !reflect.DeepEqual(got, want) {
		t.Errorf("scriptMetadata = %v, want %v", got, want)
	}
}

func TestRunsInWindow(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      bool
	}{
		{"a.any.js", "test();", true},
		{"a.any.js", "// META: global=window,worker\n", true},
		{"a.any.js", "// META: global=dedicatedworker, window\n", true},
		{"a.any.js", "// META: global=worker\n", false},
		{"a.window.js", "// META: global=worker\n", true},
	} {
		if got := runsInWindow(c.name, c.src); got != c.want {
			t.Errorf("runsInWindow(%q, %q) = %v, want %v", c.name, c.src, got, c.want)
		}
	}
}

func TestWindowWrapper(t *testing.T) {
	src := "// META: title=A & B\n// META: script=helper.js\n// META: variant=?a=1&b\ntest();\n"
	got := windowWrapper("x.any.js", src)
	// The order matters: GLOBAL before the harness, helpers after
	// it, the source itself last.
	pos := -1
	for _, part := range []string{
		"<title>A &amp; B</title>", "self.GLOBAL", "/resources/testharness.js",
		"/resources/testharnessreport.js", `src="helper.js"`, `src="x.any.js"`,
	} {
		i := strings.Index(got, part)
		if i <= pos {
			t.Errorf("%q at %d, want after %d in:\n%s", part, i, pos, got)
		}
		pos = i
	}
	if v := queryVariants([]byte(windowWrapper("x.any.js", "// META: variant=?a=1\n"))); !reflect.DeepEqual(v, []string{"?a=1"}) {
		t.Errorf("queryVariants = %v, want [?a=1]", v)
	}
	if strings.Contains(windowWrapper("x.window.js", src), "self.GLOBAL") {
		t.Error("a .window.js wrapper must not define GLOBAL")
	}
	if got := wrapperName("x.any.js"); got != "x.any.html" {
		t.Errorf("wrapperName = %q", got)
	}
}
