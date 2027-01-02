//go:build wpt

package wpttest

import (
	"html"
	"regexp"
	"strings"
)

// A WPT server does not serve .any.js / .window.js sources as
// documents: it generates an HTML wrapper for each (wptserve's
// AnyHtmlHandler / WindowHandler in tools/serve/serve.py). The
// functions here produce the same wrappers, so such a source runs
// through the harness like any vendored .html file (Issue #908).
//
// Only the window wrapper of an .any.js source is generated. By
// default WPT also runs the source in a dedicated worker
// (.any.worker.html), which this harness does not measure.

// isScriptTest reports whether name is a source that needs a
// generated wrapper.
func isScriptTest(name string) bool {
	return strings.HasSuffix(name, ".any.js") || strings.HasSuffix(name, ".window.js")
}

// metaLineRe matches one "// META: key=value" line.
var metaLineRe = regexp.MustCompile(`^//\s*META:\s*(\w*)=(.*)$`)

type scriptMeta struct{ key, value string }

// scriptMetadata returns the META lines of a source in order. As in
// WPT, only the unbroken run at the top of the file counts.
func scriptMetadata(src string) []scriptMeta {
	var out []scriptMeta
	for _, line := range strings.Split(src, "\n") {
		m := metaLineRe.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			break
		}
		out = append(out, scriptMeta{m[1], strings.TrimSpace(m[2])})
	}
	return out
}

// runsInWindow reports whether a source has a window variant. An
// .any.js source that lists its globals must name window; without a
// list the default (window and dedicatedworker) applies.
func runsInWindow(name, src string) bool {
	if !strings.HasSuffix(name, ".any.js") {
		return true
	}
	for _, m := range scriptMetadata(src) {
		if m.key != "global" {
			continue
		}
		for _, g := range strings.Split(m.value, ",") {
			if strings.TrimSpace(g) == "window" {
				return true
			}
		}
		return false
	}
	return true
}

// windowWrapper returns the HTML document that runs the source name
// in a window. Script references stay relative to the source's
// directory, which is also the wrapper's.
func windowWrapper(name, src string) string {
	var meta, scripts strings.Builder
	for _, m := range scriptMetadata(src) {
		v := html.EscapeString(m.value)
		switch m.key {
		case "title":
			meta.WriteString("<title>" + v + "</title>\n")
		case "timeout":
			if m.value == "long" {
				meta.WriteString("<meta name=\"timeout\" content=\"long\">\n")
			}
		case "variant":
			// queryVariants reads the declaration back from here.
			meta.WriteString("<meta name=\"variant\" content=\"" + v + "\">\n")
		case "script":
			scripts.WriteString("<script src=\"" + v + "\"></script>\n")
		}
	}
	global := ""
	if strings.HasSuffix(name, ".any.js") {
		global = `<script>
self.GLOBAL = {
  isWindow: function() { return true; },
  isWorker: function() { return false; },
  isShadowRealm: function() { return false; },
};
</script>
`
	}
	return "<!doctype html>\n<meta charset=utf-8>\n" + meta.String() + global +
		"<script src=\"/resources/testharness.js\"></script>\n" +
		"<script src=\"/resources/testharnessreport.js\"></script>\n" +
		scripts.String() +
		"<div id=log></div>\n" +
		"<script src=\"" + html.EscapeString(name) + "\"></script>\n"
}

// wrapperName returns the file name a WPT server serves the window
// wrapper of a source under ("x.any.js" -> "x.any.html").
func wrapperName(name string) string {
	return strings.TrimSuffix(name, ".js") + ".html"
}
