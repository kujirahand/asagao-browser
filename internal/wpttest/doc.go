//go:build wpt

// Package wpttest runs a vendored subset of the web-platform-tests
// (WPT) testharness tests against asagao's scripting session and
// reports a quantitative pass rate for the covered Web API surface.
//
// Scope: dom/traversal (pilot, Issue #858), dom/nodes and
// dom/events (Issue #864). Everything lives behind the "wpt" build
// tag and runs only through `just test-wpt` (which adds the
// asagao_js tag), so `go test ./...` and `just check` never pay
// for it.
//
// Each vendored .html test file is parsed with internal/dom, its
// scripts are collected with scripting.Collect, and the external
// scripts it references (/resources/testharness.js, ../common.js,
// support files, ...) are resolved from the vendored copies under
// testdata/wpt. The one exception is testharnessreport.js: the
// harness substitutes a small shim that registers
// add_result_callback / add_completion_callback with testharness.js
// and records every subtest result on globalThis.__wpt, which the
// harness reads back with Session.Eval after the run.
//
// Known failures are recorded per area in baseline.txt
// (dom/traversal), baseline-nodes.txt and baseline-events.txt, one
// `wpt:<file>#<subtest-index> <class>` per line. A run passes only
// when the actual failure set equals the area's baseline.
// Regenerate with UPDATE_BASELINE=1.
package wpttest
