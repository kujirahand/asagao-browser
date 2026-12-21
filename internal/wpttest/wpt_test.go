//go:build wpt

package wpttest

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// testdataRoot is the vendored WPT tree (relative to this package).
var testdataRoot = filepath.Join("..", "..", "testdata", "wpt")

// skippedFiles are vendored but not run by the pilot: their form
// cannot be collected synchronously by this harness. They still count
// as skipped in the summary so the coverage gap stays visible.
var skippedFiles = map[string]string{
	// Requires a separate browsing context for the iframe's
	// contentWindow / contentDocument realms and a window load event
	// delivered to that frame; the harness drives a single session
	// and collects results synchronously after Run.
	"TreeWalker-acceptNode-filter-cross-realm.html":                       "cross-realm-iframe",
	"TreeWalker-acceptNode-filter-cross-realm-null-browsing-context.html": "cross-realm-iframe",
	"TreeWalker-realm.html":                                               "cross-realm-iframe",
	// Generated from a .window.js source in real WPT runs; the
	// vendored tree contains only the .html files of dom/traversal.
	"TreeWalker-nextNode-detached-currentNode.window.js": "window-js-not-vendored",
}

// reportShim replaces /resources/testharnessreport.js. It registers
// result/completion callbacks with testharness.js and records every
// subtest on globalThis.__wpt for the harness to read back.
const reportShim = `
// Disable testharness.js's own HTML result rendering, as a vendor
// harness is expected to do (Output.setup honours an "output"
// property set from testharnessreport.js). Without this, completion
// rendering reaches for DOM APIs outside the traversal surface
// (e.g. insertAdjacentText) and can abort the completion callbacks
// registered after it.
setup({ output: false });
globalThis.__wpt = { results: [], done: false, harnessStatus: -1, harnessMessage: "" };
add_result_callback(function (test) {
  globalThis.__wpt.results.push({
    name: String(test.name),
    status: test.status,
    message: test.message ? String(test.message) : ""
  });
});
add_completion_callback(function (tests, harness) {
  globalThis.__wpt.done = true;
  globalThis.__wpt.harnessStatus = harness.status;
  globalThis.__wpt.harnessMessage = harness.message ? String(harness.message) : "";
});
`

type subtestResult struct {
	Name    string `json:"name"`
	Status  int    `json:"status"`
	Message string `json:"message"`
}

type fileReport struct {
	Results        []subtestResult `json:"results"`
	Done           bool            `json:"done"`
	HarnessStatus  int             `json:"harnessStatus"`
	HarnessMessage string          `json:"harnessMessage"`
}

// statusClass maps a testharness status code to a baseline class.
func statusClass(status int) string {
	switch status {
	case 1:
		return "fail"
	case 2:
		return "timeout"
	case 3:
		return "notrun"
	default:
		return "precondition-failed"
	}
}

// resolveScript maps a script src from a vendored test file to code.
// testDir is the vendored directory of the test file, slash-separated
// and relative to testdataRoot (e.g. "dom/traversal").
func resolveScript(testDir, src string) (string, bool) {
	if strings.HasSuffix(src, "testharnessreport.js") {
		return reportShim, true
	}
	var rel string
	switch {
	case strings.HasPrefix(src, "/"):
		rel = strings.TrimPrefix(src, "/")
	default:
		rel = path.Join(testDir, src)
	}
	rel = path.Clean(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(testdataRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func runFile(t *testing.T, name string) fileReport {
	t.Helper()
	rel := filepath.Join("dom", "traversal", name)
	raw, err := os.ReadFile(filepath.Join(testdataRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("%s: dom.Parse: %v", name, err)
	}
	scripts := scripting.Collect(doc, func(src string) (string, bool) {
		return resolveScript("dom/traversal", src)
	})
	var logs []string
	s := scripting.NewSession(doc, nil, nil, func(level, text string) {
		logs = append(logs, level+": "+text)
	})
	defer s.Close()
	s.Run(scripts)

	// Synchronous tests are done when Run returns. Async tests driven
	// by the window load event may need a short grace period; poll
	// the completion flag briefly before giving up.
	deadline := time.Now().Add(3 * time.Second)
	for {
		done, err := s.EvalBool(`!!(globalThis.__wpt && globalThis.__wpt.done)`, "wpt-done-check")
		if err == nil && done {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	out, has, err := s.Eval(`JSON.stringify(globalThis.__wpt || {results:[],done:false,harnessStatus:-1,harnessMessage:"no __wpt"})`, "wpt-collect")
	if err != nil {
		t.Logf("%s: collect eval: %v (logs: %s)", name, err, strings.Join(logs, " | "))
		return fileReport{HarnessStatus: -1, HarnessMessage: "collect-eval-error"}
	}
	if !has {
		return fileReport{HarnessStatus: -1, HarnessMessage: "collect-no-value"}
	}
	var rep fileReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Logf("%s: unmarshal report: %v (raw %q)", name, err, out)
		return fileReport{HarnessStatus: -1, HarnessMessage: "collect-bad-json"}
	}
	if len(logs) > 0 {
		t.Logf("%s: session logs: %s", name, strings.Join(logs, " | "))
	}
	return rep
}

func TestWPTTraversal(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(testdataRoot, "dom", "traversal"))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".html") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no vendored traversal tests found")
	}

	fails := map[string]string{}
	total, skipped := 0, 0
	for _, name := range files {
		if reason, ok := skippedFiles[name]; ok {
			skipped++
			t.Logf("skip %s: %s", name, reason)
			continue
		}
		rep := runFile(t, name)
		if len(rep.Results) == 0 {
			total++
			fails["wpt:"+name+"#-"] = "no-results"
			t.Logf("%s: no subtest results (done=%v harness=%d %q)", name, rep.Done, rep.HarnessStatus, rep.HarnessMessage)
			continue
		}
		for i, r := range rep.Results {
			total++
			if r.Status != 0 {
				fails["wpt:"+name+"#"+itoa(i)] = statusClass(r.Status)
				t.Logf("FAIL %s#%d %q: %s", name, i, r.Name, r.Message)
			}
		}
		if !rep.Done {
			t.Logf("%s: completion callback did not fire; %d result(s) collected", name, len(rep.Results))
		}
	}
	finish(t, total, skipped, fails)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [8]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
