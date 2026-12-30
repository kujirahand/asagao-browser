//go:build wpt

package wpttest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// testdataRoot is the vendored WPT tree (relative to this package).
var testdataRoot = filepath.Join("..", "..", "testdata", "wpt")

// skippedFiles are vendored but not run, per area directory: their
// form cannot be collected synchronously by this harness. They still
// count as skipped in the summary so the coverage gap stays visible.
var skippedFiles = map[string]map[string]string{
	"dom/traversal": {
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
	},
	"dom/nodes": {
		// Requires testdriver (trusted input synthesis), which the
		// single-session harness cannot provide.
		"insertBefore-iframe-crash.html": "testdriver-trusted-input",
		// WPT serves these only over HTTPS (secure context).
		"Document-createEvent.https.html":                         "secure-context-required",
		"Document-insertion-mutated-in-unload.https.html":         "secure-context-required",
		"ParentNode-replaceChildren-mutated-in-unload.https.html": "secure-context-required",
		// Needs the WPT server's {{...}} template substitution.
		"Node-cloneNode-external-stylesheet-no-bc.sub.html": "wpt-server-substitution",
		// Needs a wptserve Python handler to synthesise the frame
		// response. Document-URL drives /common/redirect.py (a 302
		// to /common/blank.html) and asserts the frame document's
		// URL equals location.origin + "/common/blank.html"; this
		// harness's page URL is file: (origin "null"), so that URL
		// cannot occur here at all. The characterSet pair drives
		// ./encoding.py?label=... and asserts the served label
		// comes back as document.characterSet, which asagao
		// currently always reports as "UTF-8". Neither the
		// redirect/origin model nor the handler has a hook in the
		// file-based loader (Issue #866).
		"Document-URL.html":                          "wpt-server-handler",
		"Document-characterSet-normalization-1.html": "wpt-server-handler",
		"Document-characterSet-normalization-2.html": "wpt-server-handler",
		// Not tests in WPT's own manifest: with no testharness and
		// no match/mismatch link they classify as support files.
		// Node-parentNode-iframe is the iframe document of
		// Node-parentNode.html, ParentNode-querySelector-All-content
		// is the content document of ParentNode-querySelector-All,
		// and the .part file says in its own header that it is used
		// by query-target-in-load-event.html (Issue #866).
		"Node-parentNode-iframe.html":               "wpt-support-file",
		"ParentNode-querySelector-All-content.html": "wpt-support-file",
		"query-target-in-load-event.part.html":      "wpt-support-file",
		// A reftest and its reference page: the test is a visual
		// comparison (link rel=match, reftest-wait, takeScreenshot)
		// that this testharness harness cannot judge, and WPT
		// treats the "-ref" page as a reference, not a test.
		"remove-from-shadow-host-and-adopt-into-iframe.html":     "wpt-reftest",
		"remove-from-shadow-host-and-adopt-into-iframe-ref.html": "wpt-reftest-reference",
		// Its brute-force loop over code points x name combinations
		// runs until a session resource limit kills it, and which
		// limit trips first is load-dependent: unloaded, the memory
		// limit kills the script before any subtest registers
		// (0 results); under CPU load, the catchable time-limit
		// interrupt lands first and 5 failing subtests register.
		// The collected set is therefore non-deterministic in this
		// harness (this was the one file that flaked after PR #865).
		"name-validation.html": "session-resource-limit-race",
		// Each of these tampers with a static NodeList's length
		// getter so that every length read re-runs an expensive
		// check, and its single subtest loops over the list in one
		// job: measured at ~222ms per pass x 50 passes, the job
		// needs ~11s against the session's 5s job limit, even
		// unloaded. The only result ever collected is therefore
		// the limit's own interrupt (or the distorted values the
		// interrupted loop leaves behind), never a DOM verdict —
		// the baseline used to record exactly that artifact as a
		// failure (Issue #888). Like name-validation above, the
		// files sit in their own category instead.
		"NodeList-static-length-getter-tampered-1.html":         "session-resource-limit-always",
		"NodeList-static-length-getter-tampered-2.html":         "session-resource-limit-always",
		"NodeList-static-length-getter-tampered-3.html":         "session-resource-limit-always",
		"NodeList-static-length-getter-tampered-indexOf-1.html": "session-resource-limit-always",
		"NodeList-static-length-getter-tampered-indexOf-2.html": "session-resource-limit-always",
		"NodeList-static-length-getter-tampered-indexOf-3.html": "session-resource-limit-always",
	},
	"dom/ranges": {
		// Each of these runs its suite until the session's memory
		// limit kills the job, deterministically (measured on two
		// consecutive runs: the same seven files, always the
		// memory limit, in the test's own "inline" job or in
		// "framenav"). The only result ever collected is therefore
		// the limit's own interrupt, never a DOM verdict — the
		// same situation as the NodeList tampered files in
		// dom/nodes (Issue #888), so they sit in their own
		// category instead of the baseline.
		"Range-insertNode.html":            "session-resource-limit-always",
		"Range-mutations-appendData.html":  "session-resource-limit-always",
		"Range-mutations-dataChange.html":  "session-resource-limit-always",
		"Range-mutations-deleteData.html":  "session-resource-limit-always",
		"Range-mutations-insertData.html":  "session-resource-limit-always",
		"Range-mutations-replaceData.html": "session-resource-limit-always",
		"Range-surroundContents.html":      "session-resource-limit-always",
		// Not a test in WPT's own manifest: it is the support file
		// that Range-cloneContents.html and the other Range tests
		// load as their iframe's document. On its own it has no
		// testharness and returns no results — the same situation
		// as Node-parentNode-iframe.html in dom/nodes (Issue #902).
		"Range-test-iframe.html": "wpt-support-file",
	},
	"custom-elements": {
		// A reftest and its reference page: the test is a visual
		// comparison (link rel=match) that this testharness
		// harness cannot judge (same treatment as the reftest in
		// dom/nodes).
		"pseudo-class-defined-print.html":     "wpt-reftest",
		"pseudo-class-defined-print-ref.html": "wpt-reftest-reference",
	},
	"shadow-dom": {
		// slotchange-event.html sat in a result-order-race
		// category while its four nested-slot subtests failed
		// (their indexes raced). With the flattened-tree event
		// path of Issue #959 all 32 subtests pass, so the file
		// needs neither the category nor a baseline entry.
		// Reftests (link rel=match) and their reference pages:
		// visual comparisons that this testharness harness
		// cannot judge (same treatment as the reftest in
		// dom/nodes). They return no testharness results.
		"directionality-001.tentative.html":                    "wpt-reftest",
		"directionality-001-ref.html":                          "wpt-reftest-reference",
		"directionality-002.tentative.html":                    "wpt-reftest",
		"directionality-002-ref.html":                          "wpt-reftest-reference",
		"imperative-slot-layout-invalidation-001.html":         "wpt-reftest",
		"imperative-slot-layout-invalidation-001-ref.html":     "wpt-reftest-reference",
		"imperative-slot-print.html":                           "wpt-reftest",
		"imperative-slot-print-ref.html":                       "wpt-reftest-reference",
		"invalidate-sibling-different-slots.html":              "wpt-reftest",
		"invalidate-sibling-different-slots-ref.html":          "wpt-reftest-reference",
		"layout-slot-no-longer-assigned.html":                  "wpt-reftest",
		"layout-slot-no-longer-fallback.html":                  "wpt-reftest",
		"manual-slot-assignment-no-wrong-unassign.html":        "wpt-reftest",
		"manual-slot-assignment-no-wrong-unassign-ref.html":    "wpt-reftest-reference",
		"nested-hover-pseudo-class-removal.html":               "wpt-reftest",
		"shadow-style-invalidation-vw-units.html":              "wpt-reftest",
		"shadow-style-invalidation-vw-units-ref.html":          "wpt-reftest-reference",
		"slot-display-contents-display-toggle.html":            "wpt-reftest",
		"slot-display-contents-display-toggle-ref.html":        "wpt-reftest-reference",
		"slot-fallback-content-001.html":                       "wpt-reftest",
		"slot-fallback-content-001-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-002.html":                       "wpt-reftest",
		"slot-fallback-content-002-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-003.html":                       "wpt-reftest",
		"slot-fallback-content-003-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-004.html":                       "wpt-reftest",
		"slot-fallback-content-004-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-005.html":                       "wpt-reftest",
		"slot-fallback-content-005-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-006.html":                       "wpt-reftest",
		"slot-fallback-content-006-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-007.html":                       "wpt-reftest",
		"slot-fallback-content-007-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-008.html":                       "wpt-reftest",
		"slot-fallback-content-008-ref.html":                   "wpt-reftest-reference",
		"slot-fallback-content-009.html":                       "wpt-reftest",
		"slot-fallback-content-009-ref.html":                   "wpt-reftest-reference",
		"slot-reassignment-with-pending-style-change.html":     "wpt-reftest",
		"slot-reassignment-with-pending-style-change-ref.html": "wpt-reftest-reference",
	},
	"hr-time": {
		// WPT serves these only over HTTPS (secure context);
		// several of them additionally assume crossOriginIsolated
		// (COOP/COEP response headers from their .headers files),
		// which the file-based harness cannot provide either.
		"audioworklet-cross-origin-isolated.https.html":               "secure-context-required",
		"audioworklet-timing-attack.https.html":                       "secure-context-required",
		"audioworklet.https.html":                                     "secure-context-required",
		"clamped-time-origin-isolated.https.html":                     "secure-context-required",
		"cross-origin-isolated-audioworklet-timing-attack.https.html": "secure-context-required",
		"cross-origin-isolated-timing-attack-frames.https.html":       "secure-context-required",
		"cross-origin-isolated-timing-attack.https.html":              "secure-context-required",
		"raf-coarsened-time.https.html":                               "secure-context-required",
	},
	"web-locks": {
		// Every top-level HTML suite of this area is served by
		// WPT only over HTTPS (secure context): the Web Locks API
		// itself is a secure-context API, and several suites
		// additionally assume a WPT server (cross-origin frames
		// via get-host-info, service-worker helpers with {{...}}
		// substitution). The file-based harness provides neither,
		// so all seven files are skipped with the same reason as
		// the .https.html files of the other areas (Issue #946).
		// The area therefore measures no subtests at all yet; the
		// bulk of the upstream suite is .https.any.js sources,
		// which are not vendored (generated wrappers, see
		// testdata/wpt/README.md). Revisit when the harness gains
		// a secure context or .any.js expansion.
		"clientids.https.html":                       "secure-context-required",
		"frames.https.html":                          "secure-context-required",
		"non-fully-active.https.html":                "secure-context-required",
		"opaque-origin.https.html":                   "secure-context-required",
		"partitioned-web-locks.tentative.https.html": "secure-context-required",
		"query-ordering.https.html":                  "secure-context-required",
		"workers.https.html":                         "secure-context-required",
	},
	"storage": {
		// Every top-level HTML suite of this area is served by
		// WPT only over HTTPS (secure context): the Storage API
		// (navigator.storage) is a secure-context API. The three
		// partitioned suites additionally need the WPT server's
		// {{...}} substitution (get-host-info) and cross-origin
		// helper frames, and persist-permission-manual is a
		// manual test on top of that. The file-based harness
		// provides none of these, so all four files are skipped
		// with the same reason as the .https.html files of the
		// other areas (Issue #947). The area therefore measures
		// no subtests at all yet; the bulk of the upstream suite
		// is .https.any.js / .window.js / .worker.js sources,
		// which are not vendored (generated wrappers, see
		// testdata/wpt/README.md). Revisit when the harness
		// gains a secure context or .any.js expansion.
		"partitioned-estimate-usage-details-caches.tentative.https.sub.html":          "secure-context-required",
		"partitioned-estimate-usage-details-indexeddb.tentative.https.sub.html":       "secure-context-required",
		"partitioned-estimate-usage-details-service-workers.tentative.https.sub.html": "secure-context-required",
		"persist-permission-manual.https.html":                                        "secure-context-required",
	},
	"quirks": {
		// Most of this area is reftests: a visual comparison
		// (link rel=match / mismatch) that this testharness
		// harness cannot judge, with the reference pages WPT
		// treats as references, not tests — the same treatment
		// as the reftests of the other areas (Issue #943). Only
		// the testharness files of the area run; the quirks
		// subdirectories (unitless-length/, hashless-hex-color/,
		// text-decoration-doesnt-propagate-into-tables/,
		// historical/) are not vendored, as for every other
		// area (subdirectories other than support/).
		"body-fills-html-quirk-float.html":                     "wpt-reftest",
		"body-fills-html-quirk-inline.html":                    "wpt-reftest",
		"body-fills-html-quirk-positioned.html":                "wpt-reftest",
		"body-fills-html-quirk-vertical.html":                  "wpt-reftest",
		"body-fills-html-quirk.html":                           "wpt-reftest",
		"body-fills-html-quirk-ref.html":                       "wpt-reftest-reference",
		"body-fills-html-quirk-ref2.html":                      "wpt-reftest-reference",
		"class-names-across-iframes.html":                      "wpt-reftest",
		"class-names-across-iframes-ref.html":                  "wpt-reftest-reference",
		"dd-dl-firefox-001.html":                               "wpt-reftest",
		"dd-dl-firefox-001-ref.html":                           "wpt-reftest-reference",
		"html-fills-viewport-quirk-vertical.html":              "wpt-reftest",
		"html-fills-viewport-quirk.html":                       "wpt-reftest",
		"html-fills-viewport-quirk-ref.html":                   "wpt-reftest-reference",
		"line-height-in-list-item.html":                        "wpt-reftest",
		"line-height-limited-quirks-mode.html":                 "wpt-reftest",
		"line-height-preserved-segment-break.html":             "wpt-reftest",
		"line-height-quirks-mode.html":                         "wpt-reftest",
		"line-height-ref.html":                                 "wpt-reftest-reference",
		"line-height-trailing-collapsable-whitespace.html":     "wpt-reftest",
		"line-height-trailing-collapsable-whitespace-ref.html": "wpt-reftest-reference",
		"margin-collapsing-quirks-max-height.html":             "wpt-reftest",
		"margin-collapsing-quirks-max-height-ref.html":         "wpt-reftest-reference",
		"margin-collapsing-quirks-min-height.html":             "wpt-reftest",
		"margin-collapsing-quirks-min-height-ref.html":         "wpt-reftest-reference",
		"percentage-height-quirk-excludes-flex-grid-001.html":  "wpt-reftest",
		"percentage-height-quirk-excludes-flex-grid-002.html":  "wpt-reftest",
		"percentage-height-quirk-excludes-flex-grid-003.html":  "wpt-reftest",
		"percentage-height-quirk-min-height-001.html":          "wpt-reftest",
		"percentage-height-quirk-min-height-002.html":          "wpt-reftest",
		"percentage-height-quirk-min-height-003.html":          "wpt-reftest",
		"percentage-height-quirk-relpos-percent.html":          "wpt-reftest",
		"table-cell-width-calculation-abspos.html":             "wpt-reftest",
		"tables-inherit-color-from-body-quirk-001.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-002.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-003.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-004.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-004-ref.html":    "wpt-reftest-reference",
		"tables-inherit-color-from-body-quirk-005.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-005-ref.html":    "wpt-reftest-reference",
		"tables-inherit-color-from-body-quirk-006.html":        "wpt-reftest",
		"tables-inherit-color-from-body-quirk-007.html":        "wpt-reftest",
	},
	"compat": {
		// Most of this area is reftests: a visual comparison
		// (link rel=match / mismatch) that this testharness
		// harness cannot judge, with the reference pages WPT
		// treats as references, not tests — the same treatment
		// as the reftests of the other areas (Issue #942). Only
		// the testharness files of the area run (plus one
		// assertion-less file, webkit-box-fixed-position-child,
		// which collects no results and is baselined as such).
		"webkit-background-origin-text.html":                       "wpt-reftest",
		"webkit-box-align-001.html":                                "wpt-reftest",
		"webkit-box-blockify.html":                                 "wpt-reftest",
		"webkit-box-clamp-bottom-border.html":                      "wpt-reftest",
		"webkit-box-clamp-visibility-change.html":                  "wpt-reftest",
		"webkit-box-fieldset.html":                                 "wpt-reftest",
		"webkit-box-horizontal-reverse-variants.html":              "wpt-reftest",
		"webkit-box-horizontal-rtl-variants.html":                  "wpt-reftest",
		"webkit-box-ignores-flex-wrap.tentative.html":              "wpt-reftest",
		"webkit-box-rtl-flex.html":                                 "wpt-reftest",
		"webkit-box-z-index-002.html":                              "wpt-reftest",
		"webkit-box-z-index.html":                                  "wpt-reftest",
		"webkit-input-placeholder.html":                            "wpt-reftest",
		"webkit-linear-gradient-diff-unprefixed.html":              "wpt-reftest",
		"webkit-linear-gradient-line-bottom.html":                  "wpt-reftest",
		"webkit-linear-gradient-line-left.html":                    "wpt-reftest",
		"webkit-linear-gradient-line-right.html":                   "wpt-reftest",
		"webkit-linear-gradient-line-top.html":                     "wpt-reftest",
		"webkit-text-fill-color-property-001a.html":                "wpt-reftest",
		"webkit-text-fill-color-property-001b.html":                "wpt-reftest",
		"webkit-text-fill-color-property-001c.html":                "wpt-reftest",
		"webkit-text-fill-color-property-001d.html":                "wpt-reftest",
		"webkit-text-fill-color-property-002.html":                 "wpt-reftest",
		"webkit-text-fill-color-property-003.html":                 "wpt-reftest",
		"webkit-text-fill-color-property-004.html":                 "wpt-reftest",
		"webkit-text-fill-color-property-005.html":                 "wpt-reftest",
		"webkit-text-fill-color-property-006.html":                 "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-001.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-002.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-003.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-004.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-005.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-006.html":        "wpt-reftest",
		"webkit-text-stroke-colr-foreground-color-007.html":        "wpt-reftest",
		"green-ref.html":                                           "wpt-reftest-reference",
		"webkit-background-origin-text-ref.html":                   "wpt-reftest-reference",
		"webkit-box-clamp-bottom-border-ref.html":                  "wpt-reftest-reference",
		"webkit-box-clamp-visibility-change-ref.html":              "wpt-reftest-reference",
		"webkit-box-fieldset-ref.html":                             "wpt-reftest-reference",
		"webkit-box-horizontal-reverse-variants-ref.html":          "wpt-reftest-reference",
		"webkit-box-horizontal-rtl-variants-ref.html":              "wpt-reftest-reference",
		"webkit-box-rtl-flex-ref.html":                             "wpt-reftest-reference",
		"webkit-input-placeholder-ref.html":                        "wpt-reftest-reference",
		"webkit-linear-gradient-diff-unprefixed-ref.html":          "wpt-reftest-reference",
		"webkit-text-fill-color-property-001-ref.html":             "wpt-reftest-reference",
		"webkit-text-fill-color-property-002-ref.html":             "wpt-reftest-reference",
		"webkit-text-fill-color-property-003-ref.html":             "wpt-reftest-reference",
		"webkit-text-fill-color-property-004-ref.html":             "wpt-reftest-reference",
		"webkit-text-fill-color-property-005-ref.html":             "wpt-reftest-reference",
		"webkit-text-fill-color-property-006-ref.html":             "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-001-notref.html": "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-001-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-002-notref.html": "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-002-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-003-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-004-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-005-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-006-notref.html": "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-006-ref.html":    "wpt-reftest-reference",
		"webkit-text-stroke-colr-foreground-color-007-ref.html":    "wpt-reftest-reference",
	},
	"cors": {
		// Both vendored HTML suites of this area are WPT-server
		// suites end to end (Issue #941): the area's tests drive
		// fetch / XHR / script loads against a second origin (the
		// www1 subdomain) served by wptserve, learn that origin
		// from /common/get-host-info.sub.js ({{...}} template
		// substitution) and get their CORS response headers from
		// wptserve Python handlers under resources/ (*.py /
		// *.asis). The file-based harness has no server, no
		// substitution and no second origin, so neither file can
		// run here. The rest of the upstream area is .htm suites
		// (21 files; the harness runs .html only, as for every
		// other area) plus .any.js / .window.js sources, which
		// are not vendored (generated wrappers, see
		// testdata/wpt/README.md) — and the .htm suites depend on
		// the same server machinery, so the area measures no
		// subtests at all yet. Revisit when the harness gains a
		// WPT-server equivalent (second origin, substitution
		// and handlers).
		"image-tainting-in-cross-origin-iframe.sub.html": "wpt-server-substitution",
		"script-304.html": "wpt-server-handler",
	},
	"resize-observer": {
		// Reftests and their reference pages: the tests are
		// visual comparisons (link rel=match) that this
		// testharness harness cannot judge, and WPT treats the
		// "-ref" pages as references, not tests (same treatment
		// as the reftests of the other areas, Issue #937).
		"devicepixel.html":            "wpt-reftest",
		"devicepixel2.html":           "wpt-reftest",
		"iframe-same-origin.html":     "wpt-reftest",
		"devicepixel-ref.html":        "wpt-reftest-reference",
		"devicepixel2-ref.html":       "wpt-reftest-reference",
		"iframe-same-origin-ref.html": "wpt-reftest-reference",
		// Needs the WPT server's {{...}} template substitution
		// and a second (alt) origin for the cross-origin frame.
		"observer-in-cross-origin-frame.sub.html": "wpt-server-substitution",
	},
	"intersection-observer": {
		// Needs the WPT server's {{...}} template substitution
		// and a second origin for the cross-origin frames.
		"cross-origin-iframe.sub.html":             "wpt-server-substitution",
		"cross-origin-tall-iframe.sub.html":        "wpt-server-substitution",
		"nested-cross-origin-iframe.sub.html":      "wpt-server-substitution",
		"same-origin-grand-child-iframe.sub.html":  "wpt-server-substitution",
		"svg-overflow-clip-margin-iframe.sub.html": "wpt-server-substitution",
		// A crashtest in form, but its cross-origin variant
		// still needs the server's substitution first.
		"transformed-non-invertible-iframe-cross-origin-crash.sub.html": "wpt-server-substitution",
		// A reftest (link rel=match) and its reference page:
		// the test is a visual comparison that this
		// testharness harness cannot judge, and WPT treats
		// the "-ref" page as a reference, not a test (same
		// treatment as the reftests of the other areas).
		// The test file is also a .sub.html suite.
		"cross-origin-tall-iframe-rendering.sub.html": "wpt-reftest",
		"cross-origin-tall-iframe-rendering-ref.html": "wpt-reftest-reference",
		// Not a test in WPT's own manifest: a bare frame host
		// page with no testharness and no match link (same
		// treatment as the support files of the other areas).
		"observer-in-iframe.html": "wpt-support-file",
		// Cross-realm callback exception reporting whose
		// completion races the collection window: two measured
		// runs disagreed on the shape of the failure (no
		// results collected at all, or the single subtest
		// timing out in step_wait_func), so no stable baseline
		// entry exists for it. The underlying gap is the
		// single-realm model (see the webidl area, Issue
		// #939); revisit when frame realms land.
		"callback-cross-realm-report-exception.html": "cross-realm-result-race",
		// Intermittently deadlocks the harness: three measured
		// runs completed it (as no-results), but a fourth hung
		// past the 10-minute go test timeout with the parent
		// session blocked in submitRaw and the frame
		// sub-session blocked in the frame bridge (goroutine
		// dump in the Issue #936 measurement log). A baseline
		// entry cannot describe a file that can hang the whole
		// suite, so it is skipped until the frame round-trip
		// deadlock is fixed (separate-issue candidate).
		"intersection-ratio-with-fractional-bounds-in-iframe.html": "frame-session-deadlock",
	},
	"html/webappapis/dynamic-markup-insertion/opening-the-input-stream": {
		// Needs the WPT server's {{...}} template substitution
		// and a same-origin-domain second origin.
		"origin-check-in-document-open-same-origin-domain.sub.html": "wpt-server-substitution",
	},
	"html/webappapis/scripting/events": {
		// WPT serves this suite only over HTTPS (secure context).
		"messageevent-constructor.https.html": "secure-context-required",
	},
	"html/webappapis/scripting/processing-model-2/unhandled-promise-rejections": {
		// WPT serves this suite only over HTTPS (secure context);
		// it is also a Service Worker suite, which this harness
		// has no model for.
		"promise-rejection-events.serviceworker.https.html": "secure-context-required",
	},
	"html/webappapis/system-state-and-capabilities/the-navigator-object": {
		// WPT serves these suites only over HTTPS (secure
		// context). The protocol-handler suites among them are
		// additionally manual / testdriver-driven (they register
		// a protocol handler and follow the resulting
		// navigation), which the single-session harness cannot
		// perform either; the secure-context label is the
		// primary blocker, as in the other areas.
		"navigator_user_agent.https.tentative.html":        "secure-context-required",
		"protocol-handler-fragment-manual.https.html":      "secure-context-required",
		"protocol-handler-fragment-nosw-manual.https.html": "secure-context-required",
		"protocol-handler-fragment-nosw.https.html":        "secure-context-required",
		"protocol-handler-fragment.https.html":             "secure-context-required",
		"protocol-handler-path-manual.https.html":          "secure-context-required",
		"protocol-handler-path.https.html":                 "secure-context-required",
		"protocol-handler-query-manual.https.html":         "secure-context-required",
		"protocol-handler-query-nosw-manual.https.html":    "secure-context-required",
		"protocol-handler-query-nosw.https.html":           "secure-context-required",
		"protocol-handler-query.https.html":                "secure-context-required",
		"protocol.https.html":                              "secure-context-required",
		"protocol.tentative.https.html":                    "secure-context-required",
	},
	"webidl/ecmascript-binding": {
		// WPT serves this suite only over HTTPS (secure context);
		// it also loads /common/sab.js (SharedArrayBuffer helpers),
		// which is not vendored. The same treatment as the
		// .https.html files of the other areas (Issue #939).
		"allow-shared.https.html": "secure-context-required",
	},
	"domparsing": {
		// Needs the WPT server's {{...}} template substitution.
		"innerhtml-mxss.sub.html": "wpt-server-substitution",
		// Not a test in WPT's own manifest: it is the iframe
		// document of outerhtml-03.html.
		"outerhtml-03-support.html": "wpt-support-file",
		// Load trusted-types/support/csp-violations.js, which is
		// deliberately not vendored (see testdata/wpt/README.md),
		// and wait for securitypolicyviolation events that only
		// the CSP in their .headers files can produce; this
		// file-based harness cannot serve response headers, so
		// the events can never fire here (Issue #958; the
		// no-results degradation with the helper present was
		// measured in Issue #909). Revisit when .headers CSP can
		// be applied.
		"stream-html-with-trusted-types-report-only.html": "csp-violation-events",
		"stream-html-with-trusted-types-reporting.html":   "csp-violation-events",
	},
	"dom/events": {
		// Requires testdriver (trusted input synthesis), which the
		// single-session harness cannot provide.
		"Event-dispatch-on-disabled-elements.html":                  "testdriver-trusted-input",
		"Event-dispatch-redispatch.html":                            "testdriver-trusted-input",
		"click-on-absolute-pseudo.html":                             "testdriver-trusted-input",
		"focus-event-document-move.html":                            "testdriver-trusted-input",
		"handler-count.html":                                        "testdriver-trusted-input",
		"no-focus-events-at-clicking-editable-content-in-link.html": "testdriver-trusted-input",
		"pointer-event-document-move.html":                          "testdriver-trusted-input",
		// WPT serves these only over HTTPS (secure context).
		"Event-timestamp-high-resolution.https.html": "secure-context-required",
		// Needs the WPT server's {{...}} template substitution and
		// cross-origin subframes.
		"EventListener-incumbent-global-1.sub.html":           "wpt-server-substitution",
		"EventListener-incumbent-global-2.sub.html":           "wpt-server-substitution",
		"EventListener-incumbent-global-subframe-1.sub.html":  "wpt-server-substitution",
		"EventListener-incumbent-global-subframe-2.sub.html":  "wpt-server-substitution",
		"EventListener-incumbent-global-subsubframe.sub.html": "wpt-server-substitution",
	},
	"sanitizer-api": {
		// Generates 700+ subtests in a single job (html5lib
		// testcase data expanded in a loop); the job always fires
		// the session memory limit before collection completes, so
		// no DOM verdict can be obtained (Issue #953, measured
		// repeatedly: 700+ results collected per run, none of them
		// failures, done=false every time). Same treatment as the
		// NodeList tampered files (Issue #888).
		"sanitizer-javascript-url.html": "session-resource-limit-always",
		// Load trusted-types/support/csp-violations.js, which is
		// deliberately not vendored (see testdata/wpt/README.md),
		// and wait for securitypolicyviolation events that only
		// the CSP in their .headers files can produce; this
		// file-based harness cannot serve response headers, so
		// the events can never fire here (Issue #958; the
		// no-results degradation with the helper present was
		// measured in Issue #909). The unvetted-* files assert
		// violation reporting for unvetted parser options, and
		// the two report-only files assert report-only behavior;
		// both need the events. Revisit when .headers CSP can
		// be applied.
		"trustedhtml-unvetted-parser-options.html":                             "csp-violation-events",
		"trustedhtml-unvetted-parser-options-default-createHTML.html":          "csp-violation-events",
		"trustedhtml-unvetted-parser-options-default-createParserOptions.html": "csp-violation-events",
		"trustedhtml-unvetted-parser-options-report-only.html":                 "csp-violation-events",
		"sethtml-with-trustedtypes-createParserOptions-report-only.html":       "csp-violation-events",
		"sethtml-xml-document-sanitizer-report-only.html":                      "csp-violation-events",
	},
	"html/syntax/charset": {
		// Reftests: visual comparisons (link rel=match /
		// mismatch) that this testharness harness cannot judge
		// (same treatment as the reftests of the other areas).
		// Their reference pages live in charset/references/,
		// which the vendoring policy does not take; the files
		// themselves are still vendored because
		// with-inheritance.html loads them as frame documents.
		"after-1kb.html":                            "wpt-reftest",
		"after-bogus-after-1kb.html":                "wpt-reftest",
		"after-bogus.html":                          "wpt-reftest",
		"after-head-after-1kb-crlf.html":            "wpt-reftest",
		"after-head-after-1kb.html":                 "wpt-reftest",
		"after-head-in-1kb-crlf.html":               "wpt-reftest",
		"after-head-in-1kb.html":                    "wpt-reftest",
		"baseline.html":                             "wpt-reftest",
		"document-write.html":                       "wpt-reftest",
		"in-comment.html":                           "wpt-reftest",
		"in-noscript-after-template-after-1kb.html": "wpt-reftest",
		"in-object.html":                            "wpt-reftest",
		"in-script.html":                            "wpt-reftest",
		"in-style.html":                             "wpt-reftest",
		"in-svg-in-cdata.html":                      "wpt-reftest",
		"in-svg.html":                               "wpt-reftest",
		"in-template-after-1kb.html":                "wpt-reftest",
		"in-template.html":                          "wpt-reftest",
		"in-title.html":                             "wpt-reftest",
		"ncr.html":                                  "wpt-reftest",
		"non-ascii-in-comment-before.html":          "wpt-reftest",
		"non-ascii-in-title-before.html":            "wpt-reftest",
		// Loads /common/get-host-info.sub.js and frames a
		// cross-origin document: needs the WPT server's {{...}}
		// template substitution and a second origin.
		"inheritance-bogus-meta.html": "wpt-server-substitution",
	},
	"html/syntax/parsing": {
		// Fetches its test data in chunks from the wptserve
		// Python handler resources/chunked-response.py (chunked
		// transfer with delays); the file-based harness has no
		// server to answer those requests.
		"parser-text-node-coalescing-and-mutations.html": "wpt-server-handler",
		// Builds a shadow tree whose host is inside its own
		// shadow root; the insertion path's shadow-connected
		// ancestor walk (shadowConnectedTo in
		// internal/scripting) then never terminates. The loop
		// is in Go native code, so the session's job watchdog
		// cannot interrupt it and the harness would hang
		// forever instead of collecting a verdict (verified
		// with a goroutine dump, Issue #935). The sibling
		// template-cycle and adoption-agency shadow-cycle
		// files complete normally.
		"custom-element-reparenting-shadow-cycle.html": "native-loop-shadow-cycle",
	},
	"html/syntax/speculative-charset": {
		// Its only suite frames support/speculative-script.py,
		// a wptserve Python handler that answers with a
		// generated script document; the file-based harness has
		// no server to run it.
		"speculative-script.tentative.html": "wpt-server-handler",
	},
	"html/dom": {
		// WPT serves these only over HTTPS (secure context).
		"idlharness.https.html":           "secure-context-required",
		"usvstring-reflection.https.html": "secure-context-required",
		// Needs the WPT server's {{...}} template substitution
		// and a second origin (self-origin compares origins).
		"self-origin.sub.html": "wpt-server-substitution",
		// Uses test_driver.get_computed_label, the testdriver
		// accessibility API, which this harness cannot provide.
		"aria-element-reflection-labelledby.html": "testdriver-computed-label",
		// The reflection suites run their whole suite (8,000+
		// subtests) as one synchronous job in reflection.js, and
		// the four largest files sit at the session's per-job
		// limits: the time limit truncated embedded / forms /
		// text at load-dependent points across two runs (the
		// collected prefix, and with it the failure set, differs
		// per run), and the memory limit killed original before
		// completion in both runs (0 results collected once).
		// Like name-validation in dom/nodes (Issue #888), the
		// collected set is therefore the limit's artifact, not a
		// verdict, so the files sit in their own category instead
		// of the baseline. The smaller reflection suites
		// (grouping / sections / tabular / misc / metadata /
		// obsolete / forms-weekmonth) complete well inside the
		// limits and are measured normally.
		"reflection-embedded.html": "session-resource-limit-race",
		"reflection-forms.html":    "session-resource-limit-race",
		"reflection-text.html":     "session-resource-limit-race",
		"reflection-original.html": "session-resource-limit-always",
	},
	"html/dom/directionality": {
		// A reftest and its reference page: visual comparisons
		// (link rel=match) that this testharness harness cannot
		// judge (same treatment as the other areas).
		"bdi-element-invalid-dir.html":     "wpt-reftest",
		"bdi-element-invalid-dir-ref.html": "wpt-reftest-reference",
	},
	"html/dom/elements/global-attributes": {
		// Reftests: visual comparisons (link rel=match) that
		// this testharness harness cannot judge (same treatment
		// as the other areas). Most are the dir_auto / dir-shadow
		// rendering comparisons; their reference pages are the
		// same files' own -ref variants or inline reference
		// markup, and none of them loads testharness.js.
		"dir-auto-dynamic-simple-dataChange.html":    "wpt-reftest",
		"dir-auto-dynamic-simple-replace.html":       "wpt-reftest",
		"dir-auto-dynamic-simple-textContent.html":   "wpt-reftest",
		"dir-shadow-01.html":                         "wpt-reftest",
		"dir-shadow-02.html":                         "wpt-reftest",
		"dir-shadow-03.html":                         "wpt-reftest",
		"dir-shadow-04.html":                         "wpt-reftest",
		"dir-shadow-05.html":                         "wpt-reftest",
		"dir-shadow-06.html":                         "wpt-reftest",
		"dir-shadow-07.html":                         "wpt-reftest",
		"dir-shadow-08.html":                         "wpt-reftest",
		"dir-shadow-09.html":                         "wpt-reftest",
		"dir-shadow-10.html":                         "wpt-reftest",
		"dir-shadow-11.html":                         "wpt-reftest",
		"dir-shadow-12.html":                         "wpt-reftest",
		"dir-shadow-13.html":                         "wpt-reftest",
		"dir-shadow-14.html":                         "wpt-reftest",
		"dir-shadow-15.html":                         "wpt-reftest",
		"dir-shadow-16.html":                         "wpt-reftest",
		"dir-shadow-17.html":                         "wpt-reftest",
		"dir-shadow-18.html":                         "wpt-reftest",
		"dir-shadow-19.html":                         "wpt-reftest",
		"dir-shadow-20.html":                         "wpt-reftest",
		"dir-shadow-21.html":                         "wpt-reftest",
		"dir-shadow-22.html":                         "wpt-reftest",
		"dir-shadow-23.html":                         "wpt-reftest",
		"dir-shadow-24.html":                         "wpt-reftest",
		"dir-shadow-25.html":                         "wpt-reftest",
		"dir-shadow-26.html":                         "wpt-reftest",
		"dir-shadow-27.html":                         "wpt-reftest",
		"dir-shadow-28.html":                         "wpt-reftest",
		"dir-shadow-29.html":                         "wpt-reftest",
		"dir-shadow-30.html":                         "wpt-reftest",
		"dir-shadow-31.html":                         "wpt-reftest",
		"dir-shadow-32.html":                         "wpt-reftest",
		"dir-shadow-33.html":                         "wpt-reftest",
		"dir-shadow-34.html":                         "wpt-reftest",
		"dir-shadow-35.html":                         "wpt-reftest",
		"dir-shadow-36.html":                         "wpt-reftest",
		"dir-shadow-37.html":                         "wpt-reftest",
		"dir-shadow-38.html":                         "wpt-reftest",
		"dir-shadow-39.html":                         "wpt-reftest",
		"dir-shadow-40.html":                         "wpt-reftest",
		"dir-shadow-41.html":                         "wpt-reftest",
		"dir-shadow-42.html":                         "wpt-reftest",
		"dir_auto-EN-L.html":                         "wpt-reftest",
		"dir_auto-EN-R.html":                         "wpt-reftest",
		"dir_auto-L.html":                            "wpt-reftest",
		"dir_auto-N-EN-L.html":                       "wpt-reftest",
		"dir_auto-N-EN-R.html":                       "wpt-reftest",
		"dir_auto-N-EN.html":                         "wpt-reftest",
		"dir_auto-N-L.html":                          "wpt-reftest",
		"dir_auto-N-R.html":                          "wpt-reftest",
		"dir_auto-R.html":                            "wpt-reftest",
		"dir_auto-contained-L.html":                  "wpt-reftest",
		"dir_auto-contained-R.html":                  "wpt-reftest",
		"dir_auto-contained-bdi-L.html":              "wpt-reftest",
		"dir_auto-contained-bdi-R.html":              "wpt-reftest",
		"dir_auto-contained-dir-L.html":              "wpt-reftest",
		"dir_auto-contained-dir-R.html":              "wpt-reftest",
		"dir_auto-contained-dir_auto-L.html":         "wpt-reftest",
		"dir_auto-contained-dir_auto-R.html":         "wpt-reftest",
		"dir_auto-contained-script-L.html":           "wpt-reftest",
		"dir_auto-contained-script-R.html":           "wpt-reftest",
		"dir_auto-contained-style-L.html":            "wpt-reftest",
		"dir_auto-contained-style-R.html":            "wpt-reftest",
		"dir_auto-contained-textarea-L.html":         "wpt-reftest",
		"dir_auto-contained-textarea-R.html":         "wpt-reftest",
		"dir_auto-input-EN-L.html":                   "wpt-reftest",
		"dir_auto-input-EN-R.html":                   "wpt-reftest",
		"dir_auto-input-L.html":                      "wpt-reftest",
		"dir_auto-input-N-EN-L.html":                 "wpt-reftest",
		"dir_auto-input-N-EN-R.html":                 "wpt-reftest",
		"dir_auto-input-N-EN.html":                   "wpt-reftest",
		"dir_auto-input-N-L.html":                    "wpt-reftest",
		"dir_auto-input-N-R.html":                    "wpt-reftest",
		"dir_auto-input-R.html":                      "wpt-reftest",
		"dir_auto-input-script-EN-L.html":            "wpt-reftest",
		"dir_auto-input-script-EN-R.html":            "wpt-reftest",
		"dir_auto-input-script-L.html":               "wpt-reftest",
		"dir_auto-input-script-N-EN-L.html":          "wpt-reftest",
		"dir_auto-input-script-N-EN-R.html":          "wpt-reftest",
		"dir_auto-input-script-N-EN.html":            "wpt-reftest",
		"dir_auto-input-script-N-L.html":             "wpt-reftest",
		"dir_auto-input-script-N-R.html":             "wpt-reftest",
		"dir_auto-input-script-R.html":               "wpt-reftest",
		"dir_auto-isolate.html":                      "wpt-reftest",
		"dir_auto-pre-N-EN.html":                     "wpt-reftest",
		"dir_auto-pre-N-between-Rs.html":             "wpt-reftest",
		"dir_auto-pre-mixed.html":                    "wpt-reftest",
		"dir_auto-textarea-N-EN.html":                "wpt-reftest",
		"dir_auto-textarea-N-between-Rs.html":        "wpt-reftest",
		"dir_auto-textarea-mixed.html":               "wpt-reftest",
		"dir_auto-textarea-script-N-EN.html":         "wpt-reftest",
		"dir_auto-textarea-script-N-between-Rs.html": "wpt-reftest",
		"dir_auto-textarea-script-mixed.html":        "wpt-reftest",
		"lang-xmllang-01.html":                       "wpt-reftest",
		"lang-xyzzy.html":                            "wpt-reftest",
		"style-01.html":                              "wpt-reftest",
		// Sends trusted key input through testdriver
		// (test_driver.send_keys), which the single-session
		// harness cannot provide.
		"dir-not-changed-text-input-typing.html": "testdriver-trusted-input",
	},
	"html/dom/elements/requirements-relating-to-bidirectional-algorithm-formatting-characters": {
		// All 27 suites are reftests (link rel=match into the
		// reference/ pages, which the vendoring policy does not
		// take): visual comparisons that this testharness
		// harness cannot judge.
		"dir-isolation-001a.html": "wpt-reftest",
		"dir-isolation-001b.html": "wpt-reftest",
		"dir-isolation-001c.html": "wpt-reftest",
		"dir-isolation-002a.html": "wpt-reftest",
		"dir-isolation-002b.html": "wpt-reftest",
		"dir-isolation-002c.html": "wpt-reftest",
		"dir-isolation-003a.html": "wpt-reftest",
		"dir-isolation-003b.html": "wpt-reftest",
		"dir-isolation-003c.html": "wpt-reftest",
		"dir-isolation-004a.html": "wpt-reftest",
		"dir-isolation-004b.html": "wpt-reftest",
		"dir-isolation-004c.html": "wpt-reftest",
		"dir-isolation-005a.html": "wpt-reftest",
		"dir-isolation-005b.html": "wpt-reftest",
		"dir-isolation-005c.html": "wpt-reftest",
		"dir-isolation-006a.html": "wpt-reftest",
		"dir-isolation-006b.html": "wpt-reftest",
		"dir-isolation-006c.html": "wpt-reftest",
		"dir-isolation-007a.html": "wpt-reftest",
		"dir-isolation-007b.html": "wpt-reftest",
		"dir-isolation-007c.html": "wpt-reftest",
		"dir-isolation-008a.html": "wpt-reftest",
		"dir-isolation-008b.html": "wpt-reftest",
		"dir-isolation-008c.html": "wpt-reftest",
		"dir-isolation-009a.html": "wpt-reftest",
		"dir-isolation-009b.html": "wpt-reftest",
		"dir-isolation-009c.html": "wpt-reftest",
	},
	"html/dom/elements/images": {
		// Fetches its test image from the wptserve Python
		// handler image.py (cache revalidation responses with
		// server-chosen headers); the file-based harness has
		// no server to answer those requests.
		"bypass-cache-revalidation.html": "wpt-server-handler",
	},
	"html/dom/partial-updates/tentative": {
		// All three suites stream their subject document from
		// the wptserve Python handler resources/chunked-html.py
		// (chunked transfer with delays); the file-based
		// harness has no server to answer those requests.
		"template-for-case-sensitive-dom-inserted.html": "wpt-server-handler",
		"template-for-case-sensitive.html":              "wpt-server-handler",
		"template-for-mutation-observer.html":           "wpt-server-handler",
	},
	"html/dom/partial-updates/tentative/fragment": {
		// The .sub.html suites need the WPT server's {{...}}
		// template substitution (and, for the CSP / SRI /
		// referrer cases, the response headers of their
		// .headers companions).
		"src-csp-cors.sub.html":       "wpt-server-substitution",
		"src-csp.sub.html":            "wpt-server-substitution",
		"src-nonce.sub.html":          "wpt-server-substitution",
		"src-referrerpolicy.sub.html": "wpt-server-substitution",
		"src-sri.sub.html":            "wpt-server-substitution",
		// The remaining suites fetch their fragments from the
		// wptserve Python handler ../resources/chunked-html.py
		// (chunked transfer with delays and handler-chosen
		// content types); the file-based harness has no server
		// to answer those requests.
		"sanitize-default.html":                "wpt-server-handler",
		"sanitize-nested.html":                 "wpt-server-handler",
		"sanitize-regular.html":                "wpt-server-handler",
		"sanitize-unsafe.html":                 "wpt-server-handler",
		"src-cancel.html":                      "wpt-server-handler",
		"src-mime-type.html":                   "wpt-server-handler",
		"src-non-html-target.html":             "wpt-server-handler",
		"src-parser-blocking.html":             "wpt-server-handler",
		"src-streaming.html":                   "wpt-server-handler",
		"streaming-target-marker-removed.html": "wpt-server-handler",
	},
	"css/css-flexbox": {
		// Most of this area is reftests: a visual comparison
		// (link rel=match / mismatch) that this testharness
		// harness cannot judge, with the reference pages WPT
		// treats as references, not tests — the same treatment
		// as the reftests of the other areas. Only the
		// testharness files of the area run (plus its *-crash
		// files, which run as crashtests), and a handful of
		// old visual / manual files (no testharness, no match
		// link: the *-visual suites, the justify-content_*
		// and align-self visual checks and
		// flexbox-order-from-lowest) are skipped as manual
		// tests. The classification of the vendored files was
		// done mechanically from the file contents (a
		// testharness.js reference, a match / mismatch link,
		// or being the target of one) and checked against the
		// upstream manifest counts (Issue #931).
		"align-baseline.html":                                                     "wpt-reftest",
		"align-content-wrap-004.html":                                             "wpt-reftest",
		"align-content_center.html":                                               "wpt-reftest",
		"align-content_flex-end.html":                                             "wpt-reftest",
		"align-content_flex-start.html":                                           "wpt-reftest",
		"align-content_space-around.html":                                         "wpt-reftest",
		"align-content_space-between.html":                                        "wpt-reftest",
		"align-content_stretch.html":                                              "wpt-reftest",
		"align-items-006.html":                                                    "wpt-reftest",
		"align-items-007.html":                                                    "wpt-reftest",
		"align-items-008.html":                                                    "wpt-reftest",
		"align-items-009.html":                                                    "wpt-reftest",
		"align-items-baseline-overflow-non-visible.html":                          "wpt-reftest",
		"align-self-001.html":                                                     "wpt-reftest",
		"align-self-002.html":                                                     "wpt-reftest",
		"align-self-003.html":                                                     "wpt-reftest",
		"align-self-004.html":                                                     "wpt-reftest",
		"align-self-005.html":                                                     "wpt-reftest",
		"align-self-006.html":                                                     "wpt-manual-test",
		"align-self-007.html":                                                     "wpt-reftest",
		"align-self-008.html":                                                     "wpt-reftest",
		"align-self-009.html":                                                     "wpt-reftest",
		"align-self-010.html":                                                     "wpt-manual-test",
		"align-self-011.html":                                                     "wpt-reftest",
		"align-self-012.html":                                                     "wpt-reftest",
		"align-self-013.html":                                                     "wpt-reftest",
		"align-self-015.html":                                                     "wpt-reftest",
		"align-self-016.html":                                                     "wpt-reftest",
		"anonymous-block.html":                                                    "wpt-reftest",
		"anonymous-flex-item-001.html":                                            "wpt-reftest",
		"anonymous-flex-item-002.html":                                            "wpt-reftest",
		"anonymous-flex-item-003.html":                                            "wpt-reftest",
		"anonymous-flex-item-004.html":                                            "wpt-reftest",
		"anonymous-flex-item-005.html":                                            "wpt-reftest",
		"anonymous-flex-item-006.html":                                            "wpt-reftest",
		"anonymous-flex-item-restyle.html":                                        "wpt-reftest",
		"anonymous-flex-item-split-ref.html":                                      "wpt-reftest-reference",
		"aspect-ratio-intrinsic-size-001.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-002.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-003.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-004.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-005.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-006.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-007-ref.html":                                "wpt-reftest-reference",
		"aspect-ratio-intrinsic-size-007.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-008.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-009.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-010.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-011.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-012-ref.html":                                "wpt-reftest-reference",
		"aspect-ratio-intrinsic-size-012.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-013-ref.html":                                "wpt-reftest-reference",
		"aspect-ratio-intrinsic-size-013.html":                                    "wpt-reftest",
		"aspect-ratio-intrinsic-size-014.html":                                    "wpt-reftest",
		"aspect-ratio-nonreplaced-max-content-contribution-001-ref.html":          "wpt-reftest-reference",
		"aspect-ratio-nonreplaced-max-content-contribution-001.html":              "wpt-reftest",
		"aspect-ratio-transferred-max-size.html":                                  "wpt-reftest",
		"auto-height-column-with-border-and-padding.html":                         "wpt-reftest",
		"auto-height-with-flex.html":                                              "wpt-reftest",
		"auto-margins-001-ref.html":                                               "wpt-reftest-reference",
		"auto-margins-001.html":                                                   "wpt-reftest",
		"auto-margins-002.html":                                                   "wpt-reftest",
		"auto-margins-003.html":                                                   "wpt-reftest",
		"baseline-outside-flex-item.html":                                         "wpt-reftest",
		"baseline-synthesis-001.html":                                             "wpt-reftest",
		"baseline-synthesis-002.html":                                             "wpt-reftest",
		"baseline-synthesis-003.html":                                             "wpt-reftest",
		"baseline-synthesis-004.html":                                             "wpt-reftest",
		"baseline-synthesis-vert-lr-line-under.html":                              "wpt-reftest",
		"break-nested-float-in-flex-item-001-print.html":                          "wpt-reftest",
		"break-nested-float-in-flex-item-002-print.html":                          "wpt-reftest",
		"break-nested-float-in-flex-item-print-ref.html":                          "wpt-reftest-reference",
		"canvas-contain-size.html":                                                "wpt-reftest",
		"checkbox-aspect-ratio-calc-height-in-flex-ref.html":                      "wpt-reftest-reference",
		"checkbox-aspect-ratio-calc-height-in-flex.html":                          "wpt-reftest",
		"column-flex-child-center-with-indefinite-height.html":                    "wpt-reftest",
		"column-flex-child-with-max-width.html":                                   "wpt-reftest",
		"content-height-with-scrollbars.html":                                     "wpt-reftest",
		"cross-axis-scrollbar.html":                                               "wpt-reftest",
		"css-box-justify-content.html":                                            "wpt-reftest",
		"css-flexbox-height-animation-stretch-ref.html":                           "wpt-reftest-reference",
		"css-flexbox-height-animation-stretch.html":                               "wpt-reftest",
		"css-flexbox-img-expand-evenly.html":                                      "wpt-reftest",
		"css-flexbox-row-ref.html":                                                "wpt-reftest-reference",
		"css-flexbox-row-reverse-wrap-reverse.html":                               "wpt-reftest",
		"css-flexbox-row-reverse-wrap.html":                                       "wpt-reftest",
		"css-flexbox-row-reverse.html":                                            "wpt-reftest",
		"css-flexbox-row-wrap-reverse.html":                                       "wpt-reftest",
		"css-flexbox-row-wrap.html":                                               "wpt-reftest",
		"css-flexbox-row.html":                                                    "wpt-reftest",
		"css-flexbox-test1-ref.html":                                              "wpt-reftest-reference",
		"css-flexbox-test1.html":                                                  "wpt-reftest",
		"dynamic-baseline-change-nested.html":                                     "wpt-reftest",
		"dynamic-baseline-change-ref.html":                                        "wpt-reftest-reference",
		"dynamic-baseline-change.html":                                            "wpt-reftest",
		"dynamic-bsize-change-ref.html":                                           "wpt-reftest-reference",
		"dynamic-bsize-change.html":                                               "wpt-reftest",
		"dynamic-change-simplified-layout-002.html":                               "wpt-reftest",
		"dynamic-change-simplified-layout.html":                                   "wpt-reftest",
		"dynamic-isize-change-001-ref.html":                                       "wpt-reftest-reference",
		"dynamic-isize-change-001.html":                                           "wpt-reftest",
		"dynamic-isize-change-002.html":                                           "wpt-reftest",
		"dynamic-isize-change-003.html":                                           "wpt-reftest",
		"dynamic-isize-change-004.html":                                           "wpt-reftest",
		"dynamic-orthogonal-flex-item.html":                                       "wpt-reftest",
		"dynamic-stretch-change.html":                                             "wpt-reftest",
		"empty-flex-box-and-margin-collapsing-ref.html":                           "wpt-reftest-reference",
		"empty-flex-box-and-margin-collapsing.html":                               "wpt-reftest",
		"fieldset-as-item-dynamic.html":                                           "wpt-reftest",
		"fieldset-as-item-overflow-ref.html":                                      "wpt-reftest-reference",
		"fieldset-as-item-overflow.html":                                          "wpt-reftest",
		"fieldset-baseline-alignment-ref.html":                                    "wpt-reftest-reference",
		"fieldset-baseline-alignment.html":                                        "wpt-reftest",
		"fit-content-item-001.html":                                               "wpt-reftest",
		"fit-content-item-002.html":                                               "wpt-reftest",
		"fit-content-item-003.html":                                               "wpt-reftest",
		"fit-content-item-004.html":                                               "wpt-reftest",
		"fixed-table-layout-with-percentage-width-in-flex-item-ref.html":          "wpt-reftest-reference",
		"fixed-table-layout-with-percentage-width-in-flex-item.html":              "wpt-reftest",
		"flex-abspos-inset-cross-size-001-ref.html":                               "wpt-reftest-reference",
		"flex-abspos-inset-cross-size-001.html":                                   "wpt-reftest",
		"flex-abspos-inset-nested-001-ref.html":                                   "wpt-reftest-reference",
		"flex-abspos-inset-nested-001.html":                                       "wpt-reftest",
		"flex-abspos-inset-nested-002-ref.html":                                   "wpt-reftest-reference",
		"flex-abspos-inset-nested-002.html":                                       "wpt-reftest",
		"flex-align-content-center.html":                                          "wpt-reftest",
		"flex-align-content-end.html":                                             "wpt-reftest",
		"flex-align-content-space-around.html":                                    "wpt-reftest",
		"flex-align-content-space-between.html":                                   "wpt-reftest",
		"flex-align-content-start.html":                                           "wpt-reftest",
		"flex-aspect-ratio-content-box-padding-001-ref.html":                      "wpt-reftest-reference",
		"flex-aspect-ratio-content-box-padding-001.html":                          "wpt-reftest",
		"flex-aspect-ratio-cross-size-001-ref.html":                               "wpt-reftest-reference",
		"flex-aspect-ratio-cross-size-001.html":                                   "wpt-reftest",
		"flex-aspect-ratio-cross-size-002-ref.html":                               "wpt-reftest-reference",
		"flex-aspect-ratio-cross-size-002.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-001.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-002.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-003.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-004.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-005.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-006.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-007.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-008.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-009.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-010.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-012.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-013.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-014.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-015.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-016.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-column-018.html":                                   "wpt-reftest",
		"flex-aspect-ratio-img-row-001.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-002.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-003.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-004.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-006.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-007.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-008.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-009.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-010.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-011.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-012.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-014.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-015.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-016.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-row-017.html":                                      "wpt-reftest",
		"flex-aspect-ratio-img-vert-lr.html":                                      "wpt-reftest",
		"flex-aspect-ratio-intrinsic-padding-001-ref.html":                        "wpt-reftest-reference",
		"flex-aspect-ratio-intrinsic-padding-001.html":                            "wpt-reftest",
		"flex-aspect-ratio-percentage-height-stale-width.html":                    "wpt-reftest",
		"flex-aspect-ratio-resize-001-ref.html":                                   "wpt-reftest-reference",
		"flex-aspect-ratio-resize-001.html":                                       "wpt-reftest",
		"flex-base-size-ignores-max-width-ref.html":                               "wpt-reftest-reference",
		"flex-base-size-ignores-max-width.html":                                   "wpt-reftest",
		"flex-basis-001.html":                                                     "wpt-reftest",
		"flex-basis-002.html":                                                     "wpt-reftest",
		"flex-basis-003.html":                                                     "wpt-reftest",
		"flex-basis-004.html":                                                     "wpt-reftest",
		"flex-basis-005.html":                                                     "wpt-reftest",
		"flex-basis-006.html":                                                     "wpt-reftest",
		"flex-basis-007.html":                                                     "wpt-reftest",
		"flex-basis-008.html":                                                     "wpt-reftest",
		"flex-basis-010.html":                                                     "wpt-reftest",
		"flex-basis-011-ref.html":                                                 "wpt-reftest-reference",
		"flex-basis-011.html":                                                     "wpt-reftest",
		"flex-basis-012.html":                                                     "wpt-reftest",
		"flex-basis-fit-content-function-001.html":                                "wpt-reftest",
		"flex-basis-item-margins-001.html":                                        "wpt-reftest",
		"flex-basis-stretch-function-001.html":                                    "wpt-reftest",
		"flex-box-wrap.html":                                                      "wpt-reftest",
		"flex-child-percent-basis-resize-1-ref.html":                              "wpt-reftest-reference",
		"flex-child-percent-basis-resize-1.html":                                  "wpt-reftest",
		"flex-column-reverse-multiline-item-position-ref.html":                    "wpt-reftest-reference",
		"flex-column-reverse-multiline-item-position.html":                        "wpt-reftest",
		"flex-container-line-if-empty-vertical-writing-mode-ref.html":             "wpt-reftest-reference",
		"flex-container-line-if-empty-vertical-writing-mode.html":                 "wpt-reftest",
		"flex-container-margin.html":                                              "wpt-reftest",
		"flex-container-max-content-001-ref.html":                                 "wpt-reftest-reference",
		"flex-container-max-content-001.html":                                     "wpt-reftest",
		"flex-container-min-content-001-ref.html":                                 "wpt-reftest-reference",
		"flex-container-min-content-001.html":                                     "wpt-reftest",
		"flex-cross-size-border-box-001-ref.html":                                 "wpt-reftest-reference",
		"flex-cross-size-border-box-001.html":                                     "wpt-reftest",
		"flex-direction-column-001-visual.html":                                   "wpt-manual-test",
		"flex-direction-column-reverse-001-visual.html":                           "wpt-manual-test",
		"flex-direction-column-reverse-002-visual.html":                           "wpt-manual-test",
		"flex-direction-column-reverse.html":                                      "wpt-reftest",
		"flex-direction-column.html":                                              "wpt-reftest",
		"flex-direction-modify.html":                                              "wpt-reftest",
		"flex-direction-row-001-visual.html":                                      "wpt-manual-test",
		"flex-direction-row-002-visual.html":                                      "wpt-manual-test",
		"flex-direction-row-reverse-001-visual.html":                              "wpt-manual-test",
		"flex-direction-row-reverse-002-visual.html":                              "wpt-manual-test",
		"flex-direction-row-reverse.html":                                         "wpt-reftest",
		"flex-direction-row-vertical-ref.html":                                    "wpt-reftest-reference",
		"flex-direction-row-vertical.html":                                        "wpt-reftest",
		"flex-direction-with-element-insert.html":                                 "wpt-reftest",
		"flex-direction.html":                                                     "wpt-reftest",
		"flex-flow-001-ref.html":                                                  "wpt-reftest-reference",
		"flex-flow-001.html":                                                      "wpt-reftest",
		"flex-flow-002-ref.html":                                                  "wpt-reftest-reference",
		"flex-flow-002.html":                                                      "wpt-reftest",
		"flex-flow-003.html":                                                      "wpt-reftest",
		"flex-flow-004.html":                                                      "wpt-reftest",
		"flex-flow-005.html":                                                      "wpt-reftest",
		"flex-flow-006.html":                                                      "wpt-reftest",
		"flex-flow-007-ref.html":                                                  "wpt-reftest-reference",
		"flex-flow-007.html":                                                      "wpt-reftest",
		"flex-flow-008.html":                                                      "wpt-reftest",
		"flex-flow-009.html":                                                      "wpt-reftest",
		"flex-flow-010.html":                                                      "wpt-reftest",
		"flex-flow-011.html":                                                      "wpt-reftest",
		"flex-flow-012.html":                                                      "wpt-reftest",
		"flex-grow-002.html":                                                      "wpt-reftest",
		"flex-grow-003.html":                                                      "wpt-reftest",
		"flex-grow-004.html":                                                      "wpt-reftest",
		"flex-grow-005.html":                                                      "wpt-reftest",
		"flex-grow-006.html":                                                      "wpt-reftest",
		"flex-grow-007.html":                                                      "wpt-reftest",
		"flex-grow-008.html":                                                      "wpt-reftest",
		"flex-grow-009.html":                                                      "wpt-reftest",
		"flex-height-min-content.html":                                            "wpt-reftest",
		"flex-inline.html":                                                        "wpt-reftest",
		"flex-item-and-percentage-abspos.html":                                    "wpt-reftest",
		"flex-item-aspect-ratio-svg-use-symbol-001-ref.html":                      "wpt-reftest-reference",
		"flex-item-aspect-ratio-svg-use-symbol-001.html":                          "wpt-reftest",
		"flex-item-aspect-ratio-svg-use-symbol-002-ref.html":                      "wpt-reftest-reference",
		"flex-item-aspect-ratio-svg-use-symbol-002.html":                          "wpt-reftest",
		"flex-item-contains-size-layout-001.html":                                 "wpt-reftest",
		"flex-item-content-is-min-width-max-content-ref.html":                     "wpt-reftest-reference",
		"flex-item-content-is-min-width-max-content.html":                         "wpt-reftest",
		"flex-item-max-height-min-content.html":                                   "wpt-reftest",
		"flex-item-max-width-min-content-002.html":                                "wpt-reftest",
		"flex-item-max-width-min-content.html":                                    "wpt-reftest",
		"flex-item-min-block-size-intrinsic-max-block-size-ref.html":              "wpt-reftest-reference",
		"flex-item-min-block-size-intrinsic-max-block-size.html":                  "wpt-reftest",
		"flex-item-min-height-min-content-overflow-ref.html":                      "wpt-reftest-reference",
		"flex-item-min-height-min-content-overflow.html":                          "wpt-reftest",
		"flex-item-min-height-min-content.html":                                   "wpt-reftest",
		"flex-item-min-width-min-content-max-width-ref.html":                      "wpt-reftest-reference",
		"flex-item-min-width-min-content-max-width.html":                          "wpt-reftest",
		"flex-item-min-width-min-content.html":                                    "wpt-reftest",
		"flex-item-percentage-in-nested-flex-bsize-001.html":                      "wpt-reftest",
		"flex-item-percentage-in-nested-flex-bsize-002.html":                      "wpt-reftest",
		"flex-item-position-relative-001-ref.html":                                "wpt-reftest-reference",
		"flex-item-position-relative-001.html":                                    "wpt-reftest",
		"flex-item-transferred-sizes-padding-border-sizing.html":                  "wpt-reftest",
		"flex-item-transferred-sizes-padding-content-sizing.html":                 "wpt-reftest",
		"flex-item-vertical-align.html":                                           "wpt-reftest",
		"flex-item-z-ordering-001.html":                                           "wpt-reftest",
		"flex-item-z-ordering-002.html":                                           "wpt-reftest",
		"flex-item-z-ordering-003.html":                                           "wpt-reftest",
		"flex-item-z-ordering-004.html":                                           "wpt-reftest",
		"flex-margin-no-collapse.html":                                            "wpt-reftest",
		"flex-minimum-height-flex-items-013.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-014.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-015.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-016.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-017.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-018.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-019.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-020.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-021.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-022.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-023.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-024.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-026.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-027.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-028.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-029.html":                                 "wpt-reftest",
		"flex-minimum-height-flex-items-030.html":                                 "wpt-reftest",
		"flex-minimum-width-flex-items-009.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-010.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-011.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-012.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-013.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-015.html":                                  "wpt-reftest",
		"flex-minimum-width-flex-items-016.html":                                  "wpt-reftest",
		"flex-order-last-baseline-multiple-ref.html":                              "wpt-reftest-reference",
		"flex-order-last-baseline-multiple.html":                                  "wpt-reftest",
		"flex-order-last-baseline-ref.html":                                       "wpt-reftest-reference",
		"flex-order-last-baseline.html":                                           "wpt-reftest",
		"flex-order-ref.html":                                                     "wpt-reftest-reference",
		"flex-order-wrap-reverse-baseline-ref.html":                               "wpt-reftest-reference",
		"flex-order-wrap-reverse-baseline.html":                                   "wpt-reftest",
		"flex-order.html":                                                         "wpt-reftest",
		"flex-shrink-001.html":                                                    "wpt-reftest",
		"flex-shrink-002.html":                                                    "wpt-reftest",
		"flex-shrink-003.html":                                                    "wpt-reftest",
		"flex-shrink-004.html":                                                    "wpt-reftest",
		"flex-shrink-005.html":                                                    "wpt-reftest",
		"flex-shrink-006.html":                                                    "wpt-reftest",
		"flex-shrink-007.html":                                                    "wpt-reftest",
		"flex-shrink-008.html":                                                    "wpt-reftest",
		"flex-svg-no-intrinsic-column-001-ref.html":                               "wpt-reftest-reference",
		"flex-svg-no-intrinsic-column-001.html":                                   "wpt-reftest",
		"flex-vertical-align-effect.html":                                         "wpt-reftest",
		"flex-wrap-002.html":                                                      "wpt-reftest",
		"flex-wrap-003.html":                                                      "wpt-reftest",
		"flex-wrap-004.html":                                                      "wpt-reftest",
		"flex-wrap-005.html":                                                      "wpt-reftest",
		"flex-wrap-006.html":                                                      "wpt-reftest",
		"flexbox-align-items-center-nested-001-ref.html":                          "wpt-reftest-reference",
		"flexbox-align-items-center-nested-001.html":                              "wpt-reftest",
		"flexbox-align-self-baseline-compatability.html":                          "wpt-reftest",
		"flexbox-align-self-stretch-vert-001-ref.html":                            "wpt-reftest-reference",
		"flexbox-align-self-stretch-vert-001.html":                                "wpt-reftest",
		"flexbox-align-self-stretch-vert-002-ref.html":                            "wpt-reftest-reference",
		"flexbox-align-self-stretch-vert-002.html":                                "wpt-reftest",
		"flexbox-anonymous-items-001-ref.html":                                    "wpt-reftest-reference",
		"flexbox-anonymous-items-001.html":                                        "wpt-reftest",
		"flexbox-baseline-align-self-baseline-horiz-001-ref.html":                 "wpt-reftest-reference",
		"flexbox-baseline-align-self-baseline-horiz-001.html":                     "wpt-reftest",
		"flexbox-baseline-align-self-baseline-vert-001-ref.html":                  "wpt-reftest-reference",
		"flexbox-baseline-align-self-baseline-vert-001.html":                      "wpt-reftest",
		"flexbox-baseline-empty-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-baseline-empty-001a.html":                                        "wpt-reftest",
		"flexbox-baseline-empty-001b.html":                                        "wpt-reftest",
		"flexbox-baseline-multi-item-horiz-001-ref.html":                          "wpt-reftest-reference",
		"flexbox-baseline-multi-item-horiz-001a.html":                             "wpt-reftest",
		"flexbox-baseline-multi-item-horiz-001b.html":                             "wpt-reftest",
		"flexbox-baseline-multi-item-vert-001-ref.html":                           "wpt-reftest-reference",
		"flexbox-baseline-multi-item-vert-001a.html":                              "wpt-reftest",
		"flexbox-baseline-multi-item-vert-001b.html":                              "wpt-reftest",
		"flexbox-baseline-multi-line-horiz-001-ref.html":                          "wpt-reftest-reference",
		"flexbox-baseline-multi-line-horiz-001.html":                              "wpt-reftest",
		"flexbox-baseline-multi-line-horiz-002-ref.html":                          "wpt-reftest-reference",
		"flexbox-baseline-multi-line-horiz-002.html":                              "wpt-reftest",
		"flexbox-baseline-multi-line-horiz-003-ref.html":                          "wpt-reftest-reference",
		"flexbox-baseline-multi-line-horiz-003.html":                              "wpt-reftest",
		"flexbox-baseline-multi-line-horiz-004-ref.html":                          "wpt-reftest-reference",
		"flexbox-baseline-multi-line-horiz-004.html":                              "wpt-reftest",
		"flexbox-baseline-multi-line-vert-001-ref.html":                           "wpt-reftest-reference",
		"flexbox-baseline-multi-line-vert-001.html":                               "wpt-reftest",
		"flexbox-baseline-multi-line-vert-002-ref.html":                           "wpt-reftest-reference",
		"flexbox-baseline-multi-line-vert-002.html":                               "wpt-reftest",
		"flexbox-baseline-nested-001-ref.html":                                    "wpt-reftest-reference",
		"flexbox-baseline-nested-001.html":                                        "wpt-reftest",
		"flexbox-baseline-single-item-001-ref.html":                               "wpt-reftest-reference",
		"flexbox-baseline-single-item-001a.html":                                  "wpt-reftest",
		"flexbox-baseline-single-item-001b.html":                                  "wpt-reftest",
		"flexbox-break-request-horiz-001-ref.html":                                "wpt-reftest-reference",
		"flexbox-break-request-horiz-001a.html":                                   "wpt-reftest",
		"flexbox-break-request-horiz-001b.html":                                   "wpt-reftest",
		"flexbox-break-request-horiz-002-ref.html":                                "wpt-reftest-reference",
		"flexbox-break-request-horiz-002a.html":                                   "wpt-reftest",
		"flexbox-break-request-horiz-002b.html":                                   "wpt-reftest",
		"flexbox-break-request-vert-001-ref.html":                                 "wpt-reftest-reference",
		"flexbox-break-request-vert-001a.html":                                    "wpt-reftest",
		"flexbox-break-request-vert-001b.html":                                    "wpt-reftest",
		"flexbox-break-request-vert-002-ref.html":                                 "wpt-reftest-reference",
		"flexbox-break-request-vert-002a.html":                                    "wpt-reftest",
		"flexbox-break-request-vert-002b.html":                                    "wpt-reftest",
		"flexbox-collapsed-item-baseline-001-ref.html":                            "wpt-reftest-reference",
		"flexbox-collapsed-item-baseline-001.html":                                "wpt-reftest",
		"flexbox-collapsed-item-horiz-001-ref.html":                               "wpt-reftest-reference",
		"flexbox-collapsed-item-horiz-001.html":                                   "wpt-reftest",
		"flexbox-collapsed-item-horiz-002-ref.html":                               "wpt-reftest-reference",
		"flexbox-collapsed-item-horiz-002.html":                                   "wpt-reftest",
		"flexbox-collapsed-item-horiz-003-ref.html":                               "wpt-reftest-reference",
		"flexbox-collapsed-item-horiz-003.html":                                   "wpt-reftest",
		"flexbox-column-row-gap-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-column-row-gap-001.html":                                         "wpt-reftest",
		"flexbox-column-row-gap-002-ref.html":                                     "wpt-reftest-reference",
		"flexbox-column-row-gap-002.html":                                         "wpt-reftest",
		"flexbox-column-row-gap-003-ref.html":                                     "wpt-reftest-reference",
		"flexbox-column-row-gap-003.html":                                         "wpt-reftest",
		"flexbox-column-row-gap-004-ref.html":                                     "wpt-reftest-reference",
		"flexbox-column-row-gap-004.html":                                         "wpt-reftest",
		"flexbox-definite-cross-size-constrained-percentage-ref.html":             "wpt-reftest-reference",
		"flexbox-definite-cross-size-constrained-percentage.html":                 "wpt-reftest",
		"flexbox-definite-sizes-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-definite-sizes-001.html":                                         "wpt-reftest",
		"flexbox-definite-sizes-002.html":                                         "wpt-reftest",
		"flexbox-definite-sizes-003.html":                                         "wpt-reftest",
		"flexbox-definite-sizes-004.html":                                         "wpt-reftest",
		"flexbox-definite-sizes-005-ref.html":                                     "wpt-reftest-reference",
		"flexbox-definite-sizes-005.html":                                         "wpt-reftest",
		"flexbox-definite-sizes-006.html":                                         "wpt-reftest",
		"flexbox-dyn-resize-001-ref.html":                                         "wpt-reftest-reference",
		"flexbox-dyn-resize-001.html":                                             "wpt-reftest",
		"flexbox-flex-basis-content-001-ref.html":                                 "wpt-reftest-reference",
		"flexbox-flex-basis-content-001a.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-001b.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-002-ref.html":                                 "wpt-reftest-reference",
		"flexbox-flex-basis-content-002a.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-002b.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-003-ref.html":                                 "wpt-reftest-reference",
		"flexbox-flex-basis-content-003a.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-003b.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-004-ref.html":                                 "wpt-reftest-reference",
		"flexbox-flex-basis-content-004a.html":                                    "wpt-reftest",
		"flexbox-flex-basis-content-004b.html":                                    "wpt-reftest",
		"flexbox-flex-direction-column-percentage-ignored.html":                   "wpt-reftest",
		"flexbox-flex-flow-001-ref.html":                                          "wpt-reftest-reference",
		"flexbox-flex-flow-001.html":                                              "wpt-reftest",
		"flexbox-flex-flow-002-ref.html":                                          "wpt-reftest-reference",
		"flexbox-flex-flow-002.html":                                              "wpt-reftest",
		"flexbox-flex-wrap-flexing-002.html":                                      "wpt-reftest",
		"flexbox-flex-wrap-flexing-003.html":                                      "wpt-reftest",
		"flexbox-flex-wrap-flexing-ref.html":                                      "wpt-reftest-reference",
		"flexbox-flex-wrap-flexing.html":                                          "wpt-reftest",
		"flexbox-flex-wrap-horiz-001-ref.html":                                    "wpt-reftest-reference",
		"flexbox-flex-wrap-horiz-001.html":                                        "wpt-reftest",
		"flexbox-flex-wrap-horiz-002-ref.html":                                    "wpt-reftest-reference",
		"flexbox-flex-wrap-horiz-002.html":                                        "wpt-reftest",
		"flexbox-flex-wrap-vert-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-flex-wrap-vert-001.html":                                         "wpt-reftest",
		"flexbox-flex-wrap-vert-002-ref.html":                                     "wpt-reftest-reference",
		"flexbox-flex-wrap-vert-002.html":                                         "wpt-reftest",
		"flexbox-gap-position-absolute-ref.html":                                  "wpt-reftest-reference",
		"flexbox-gap-position-absolute.html":                                      "wpt-reftest",
		"flexbox-iframe-intrinsic-size-001-ref.html":                              "wpt-reftest-reference",
		"flexbox-iframe-intrinsic-size-001.html":                                  "wpt-reftest",
		"flexbox-items-as-stacking-contexts-002-ref.html":                         "wpt-reftest-reference",
		"flexbox-items-as-stacking-contexts-002.html":                             "wpt-reftest",
		"flexbox-items-as-stacking-contexts-003-ref.html":                         "wpt-reftest-reference",
		"flexbox-items-as-stacking-contexts-003.html":                             "wpt-reftest",
		"flexbox-min-height-auto-001-ref.html":                                    "wpt-reftest-reference",
		"flexbox-min-height-auto-001.html":                                        "wpt-reftest",
		"flexbox-min-height-auto-002-ref.html":                                    "wpt-reftest-reference",
		"flexbox-min-height-auto-002a.html":                                       "wpt-reftest",
		"flexbox-min-height-auto-002b.html":                                       "wpt-reftest",
		"flexbox-min-height-auto-002c.html":                                       "wpt-reftest",
		"flexbox-min-width-auto-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-min-width-auto-001.html":                                         "wpt-reftest",
		"flexbox-min-width-auto-002-ref.html":                                     "wpt-reftest-reference",
		"flexbox-min-width-auto-002a.html":                                        "wpt-reftest",
		"flexbox-min-width-auto-002b.html":                                        "wpt-reftest",
		"flexbox-min-width-auto-002c.html":                                        "wpt-reftest",
		"flexbox-min-width-auto-003-ref.html":                                     "wpt-reftest-reference",
		"flexbox-min-width-auto-003.html":                                         "wpt-reftest",
		"flexbox-min-width-auto-004-ref.html":                                     "wpt-reftest-reference",
		"flexbox-min-width-auto-004.html":                                         "wpt-reftest",
		"flexbox-min-width-auto-005.html":                                         "wpt-reftest",
		"flexbox-min-width-auto-006.html":                                         "wpt-reftest",
		"flexbox-order-from-lowest.html":                                          "wpt-manual-test",
		"flexbox-order-only-flexitems.html":                                       "wpt-reftest",
		"flexbox-overflow-horiz-001-ref.html":                                     "wpt-reftest-reference",
		"flexbox-overflow-horiz-001.html":                                         "wpt-reftest",
		"flexbox-overflow-horiz-002-ref.html":                                     "wpt-reftest-reference",
		"flexbox-overflow-horiz-002.html":                                         "wpt-reftest",
		"flexbox-overflow-horiz-003-ref.html":                                     "wpt-reftest-reference",
		"flexbox-overflow-horiz-003.html":                                         "wpt-reftest",
		"flexbox-overflow-horiz-004-ref.html":                                     "wpt-reftest-reference",
		"flexbox-overflow-horiz-004.html":                                         "wpt-reftest",
		"flexbox-overflow-horiz-005-ref.html":                                     "wpt-reftest-reference",
		"flexbox-overflow-horiz-005.html":                                         "wpt-reftest",
		"flexbox-overflow-padding-001.html":                                       "wpt-reftest",
		"flexbox-overflow-padding-002.html":                                       "wpt-reftest",
		"flexbox-overflow-vert-001-ref.html":                                      "wpt-reftest-reference",
		"flexbox-overflow-vert-001.html":                                          "wpt-reftest",
		"flexbox-overflow-vert-002-ref.html":                                      "wpt-reftest-reference",
		"flexbox-overflow-vert-002.html":                                          "wpt-reftest",
		"flexbox-overflow-vert-003-ref.html":                                      "wpt-reftest-reference",
		"flexbox-overflow-vert-003.html":                                          "wpt-reftest",
		"flexbox-overflow-vert-004-ref.html":                                      "wpt-reftest-reference",
		"flexbox-overflow-vert-004.html":                                          "wpt-reftest",
		"flexbox-overflow-vert-005-ref.html":                                      "wpt-reftest-reference",
		"flexbox-overflow-vert-005.html":                                          "wpt-reftest",
		"flexbox-paint-ordering-003-ref.html":                                     "wpt-reftest-reference",
		"flexbox-paint-ordering-003.html":                                         "wpt-reftest",
		"flexbox-root-node-001-ref.html":                                          "wpt-reftest-reference",
		"flexbox-root-node-001a.html":                                             "wpt-reftest",
		"flexbox-root-node-001b.html":                                             "wpt-reftest",
		"flexbox-safe-overflow-position-001-ref.html":                             "wpt-reftest-reference",
		"flexbox-safe-overflow-position-001.html":                                 "wpt-reftest",
		"flexbox-safe-overflow-position-002.html":                                 "wpt-reftest",
		"flexbox-safe-overflow-position-003.html":                                 "wpt-reftest",
		"flexbox-safe-overflow-position-004.html":                                 "wpt-reftest",
		"flexbox-safe-overflow-position-005.html":                                 "wpt-reftest",
		"flexbox-safe-overflow-position-006.html":                                 "wpt-reftest",
		"flexbox-single-line-clamp-1-ref.html":                                    "wpt-reftest-reference",
		"flexbox-single-line-clamp-1.html":                                        "wpt-reftest",
		"flexbox-single-line-clamp-2-ref.html":                                    "wpt-reftest-reference",
		"flexbox-single-line-clamp-2.html":                                        "wpt-reftest",
		"flexbox-single-line-clamp-3-ref.html":                                    "wpt-reftest-reference",
		"flexbox-single-line-clamp-3.html":                                        "wpt-reftest",
		"flexbox-vert-lr-with-img.html":                                           "wpt-reftest",
		"flexbox-with-multi-column-property.html":                                 "wpt-reftest",
		"flexbox-with-pseudo-elements-001-ref.html":                               "wpt-reftest-reference",
		"flexbox-with-pseudo-elements-001.html":                                   "wpt-reftest",
		"flexbox-with-pseudo-elements-002-ref.html":                               "wpt-reftest-reference",
		"flexbox-with-pseudo-elements-002.html":                                   "wpt-reftest",
		"flexbox-with-pseudo-elements-003-ref.html":                               "wpt-reftest-reference",
		"flexbox-with-pseudo-elements-003.html":                                   "wpt-reftest",
		"flexbox-writing-mode-001-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-001.html":                                           "wpt-reftest",
		"flexbox-writing-mode-002-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-002.html":                                           "wpt-reftest",
		"flexbox-writing-mode-003-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-003.html":                                           "wpt-reftest",
		"flexbox-writing-mode-004-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-004.html":                                           "wpt-reftest",
		"flexbox-writing-mode-005-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-005.html":                                           "wpt-reftest",
		"flexbox-writing-mode-006-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-006.html":                                           "wpt-reftest",
		"flexbox-writing-mode-007-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-007.html":                                           "wpt-reftest",
		"flexbox-writing-mode-008-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-008.html":                                           "wpt-reftest",
		"flexbox-writing-mode-009-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-009.html":                                           "wpt-reftest",
		"flexbox-writing-mode-010-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-010.html":                                           "wpt-reftest",
		"flexbox-writing-mode-011-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-011.html":                                           "wpt-reftest",
		"flexbox-writing-mode-012-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-012.html":                                           "wpt-reftest",
		"flexbox-writing-mode-013-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-013.html":                                           "wpt-reftest",
		"flexbox-writing-mode-014-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-014.html":                                           "wpt-reftest",
		"flexbox-writing-mode-015-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-015.html":                                           "wpt-reftest",
		"flexbox-writing-mode-016-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-016.html":                                           "wpt-reftest",
		"flexbox-writing-mode-slr-ref.html":                                       "wpt-reftest-reference",
		"flexbox-writing-mode-slr-row-mix-ref.html":                               "wpt-reftest-reference",
		"flexbox-writing-mode-slr-row-mix.html":                                   "wpt-reftest",
		"flexbox-writing-mode-slr-rtl.html":                                       "wpt-reftest",
		"flexbox-writing-mode-slr.html":                                           "wpt-reftest",
		"flexbox-writing-mode-srl-row-mix-ref.html":                               "wpt-reftest-reference",
		"flexbox-writing-mode-srl-row-mix.html":                                   "wpt-reftest",
		"flexbox-writing-mode-srl-rtl.html":                                       "wpt-reftest",
		"flexbox-writing-mode-srl.html":                                           "wpt-reftest",
		"flexbox_align-content-center-ref.html":                                   "wpt-reftest-reference",
		"flexbox_align-content-center.html":                                       "wpt-reftest",
		"flexbox_align-content-flexend-ref.html":                                  "wpt-reftest-reference",
		"flexbox_align-content-flexend.html":                                      "wpt-reftest",
		"flexbox_align-content-flexstart-ref.html":                                "wpt-reftest-reference",
		"flexbox_align-content-flexstart.html":                                    "wpt-reftest",
		"flexbox_align-content-spacearound-ref.html":                              "wpt-reftest-reference",
		"flexbox_align-content-spacearound.html":                                  "wpt-reftest",
		"flexbox_align-content-spacebetween-ref.html":                             "wpt-reftest-reference",
		"flexbox_align-content-spacebetween.html":                                 "wpt-reftest",
		"flexbox_align-content-stretch-2-ref.html":                                "wpt-reftest-reference",
		"flexbox_align-content-stretch-2.html":                                    "wpt-reftest",
		"flexbox_align-content-stretch-ref.html":                                  "wpt-reftest-reference",
		"flexbox_align-content-stretch.html":                                      "wpt-reftest",
		"flexbox_align-items-baseline-ref.html":                                   "wpt-reftest-reference",
		"flexbox_align-items-baseline.html":                                       "wpt-reftest",
		"flexbox_align-items-center-2-ref.html":                                   "wpt-reftest-reference",
		"flexbox_align-items-center-2.html":                                       "wpt-reftest",
		"flexbox_align-items-center-3.html":                                       "wpt-reftest",
		"flexbox_align-items-center-ref.html":                                     "wpt-reftest-reference",
		"flexbox_align-items-center.html":                                         "wpt-reftest",
		"flexbox_align-items-flexend-2-ref.html":                                  "wpt-reftest-reference",
		"flexbox_align-items-flexend-2.html":                                      "wpt-reftest",
		"flexbox_align-items-flexend-ref.html":                                    "wpt-reftest-reference",
		"flexbox_align-items-flexend.html":                                        "wpt-reftest",
		"flexbox_align-items-flexstart-2-ref.html":                                "wpt-reftest-reference",
		"flexbox_align-items-flexstart-2.html":                                    "wpt-reftest",
		"flexbox_align-items-flexstart-ref.html":                                  "wpt-reftest-reference",
		"flexbox_align-items-flexstart.html":                                      "wpt-reftest",
		"flexbox_align-items-stretch-2-ref.html":                                  "wpt-reftest-reference",
		"flexbox_align-items-stretch-2.html":                                      "wpt-reftest",
		"flexbox_align-items-stretch-3.html":                                      "wpt-reftest",
		"flexbox_align-items-stretch-4.html":                                      "wpt-reftest",
		"flexbox_align-items-stretch-ref.html":                                    "wpt-reftest-reference",
		"flexbox_align-items-stretch.html":                                        "wpt-reftest",
		"flexbox_align-self-auto-ref.html":                                        "wpt-reftest-reference",
		"flexbox_align-self-auto.html":                                            "wpt-reftest",
		"flexbox_align-self-baseline-ref.html":                                    "wpt-reftest-reference",
		"flexbox_align-self-baseline.html":                                        "wpt-reftest",
		"flexbox_align-self-center-ref.html":                                      "wpt-reftest-reference",
		"flexbox_align-self-center.html":                                          "wpt-reftest",
		"flexbox_align-self-flexend-ref.html":                                     "wpt-reftest-reference",
		"flexbox_align-self-flexend.html":                                         "wpt-reftest",
		"flexbox_align-self-flexstart-ref.html":                                   "wpt-reftest-reference",
		"flexbox_align-self-flexstart.html":                                       "wpt-reftest",
		"flexbox_align-self-stretch-ref.html":                                     "wpt-reftest-reference",
		"flexbox_align-self-stretch.html":                                         "wpt-reftest",
		"flexbox_block.html":                                                      "wpt-reftest",
		"flexbox_box-clear-ref.html":                                              "wpt-reftest-reference",
		"flexbox_box-clear.html":                                                  "wpt-reftest",
		"flexbox_columns-flexitems-2-ref.html":                                    "wpt-reftest-reference",
		"flexbox_columns-flexitems-2.html":                                        "wpt-reftest",
		"flexbox_columns-flexitems-ref.html":                                      "wpt-reftest-reference",
		"flexbox_columns-flexitems.html":                                          "wpt-reftest",
		"flexbox_direction-column-ref.html":                                       "wpt-reftest-reference",
		"flexbox_direction-column-reverse-ref.html":                               "wpt-reftest-reference",
		"flexbox_direction-column-reverse.html":                                   "wpt-reftest",
		"flexbox_direction-column.html":                                           "wpt-reftest",
		"flexbox_direction-row-reverse-ref.html":                                  "wpt-reftest-reference",
		"flexbox_direction-row-reverse.html":                                      "wpt-reftest",
		"flexbox_display-ref.html":                                                "wpt-reftest-reference",
		"flexbox_display.html":                                                    "wpt-reftest",
		"flexbox_fbfc-ref.html":                                                   "wpt-reftest-reference",
		"flexbox_fbfc.html":                                                       "wpt-reftest",
		"flexbox_fbfc2-ref.html":                                                  "wpt-reftest-reference",
		"flexbox_fbfc2.html":                                                      "wpt-reftest",
		"flexbox_first-line-ref.html":                                             "wpt-reftest-reference",
		"flexbox_first-line.html":                                                 "wpt-reftest",
		"flexbox_flex-0-0-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-0-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-0-0-0.html":                                                 "wpt-reftest",
		"flexbox_flex-0-0-1-unitless-basis.html":                                  "wpt-reftest",
		"flexbox_flex-0-0-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-0-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-0-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-0-0-N-unitless-basis.html":                                  "wpt-reftest",
		"flexbox_flex-0-0-N.html":                                                 "wpt-reftest",
		"flexbox_flex-0-0-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-0-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-0-0-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-0-0-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-0-0-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-0-0-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-0-0-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-0-0-auto.html":                                              "wpt-reftest",
		"flexbox_flex-0-0.html":                                                   "wpt-reftest",
		"flexbox_flex-0-1-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-1-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-0-1-0.html":                                                 "wpt-reftest",
		"flexbox_flex-0-1-1-unitless-basis.html":                                  "wpt-reftest",
		"flexbox_flex-0-1-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-1-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-1-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-0-1-N-unitless-basis.html":                                  "wpt-reftest",
		"flexbox_flex-0-1-N.html":                                                 "wpt-reftest",
		"flexbox_flex-0-1-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-1-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-0-1-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-0-1-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-0-1-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-0-1-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-0-1-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-0-1-auto.html":                                              "wpt-reftest",
		"flexbox_flex-0-1.html":                                                   "wpt-reftest",
		"flexbox_flex-0-N-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-N-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-0-N-0.html":                                                 "wpt-reftest",
		"flexbox_flex-0-N-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-0-N-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-N-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-0-N-N.html":                                                 "wpt-reftest",
		"flexbox_flex-0-N-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-0-N-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-0-N-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-0-N-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-0-N-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-0-N-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-0-N-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-0-N-auto.html":                                              "wpt-reftest",
		"flexbox_flex-0-N.html":                                                   "wpt-reftest",
		"flexbox_flex-0-auto.html":                                                "wpt-reftest",
		"flexbox_flex-1-0-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-0-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-1-0-0.html":                                                 "wpt-reftest",
		"flexbox_flex-1-0-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-0-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-0-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-1-0-N.html":                                                 "wpt-reftest",
		"flexbox_flex-1-0-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-0-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-1-0-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-1-0-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-1-0-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-1-0-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-1-0-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-1-0-auto.html":                                              "wpt-reftest",
		"flexbox_flex-1-0.html":                                                   "wpt-reftest",
		"flexbox_flex-1-1-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-1-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-1-1-0.html":                                                 "wpt-reftest",
		"flexbox_flex-1-1-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-1-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-1-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-1-1-N.html":                                                 "wpt-reftest",
		"flexbox_flex-1-1-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-1-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-1-1-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-1-1-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-1-1-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-1-1-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-1-1-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-1-1-auto.html":                                              "wpt-reftest",
		"flexbox_flex-1-1.html":                                                   "wpt-reftest",
		"flexbox_flex-1-N-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-N-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-1-N-0.html":                                                 "wpt-reftest",
		"flexbox_flex-1-N-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-1-N-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-N-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-1-N-N.html":                                                 "wpt-reftest",
		"flexbox_flex-1-N-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-1-N-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-1-N-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-1-N-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-1-N-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-1-N-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-1-N-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-1-N-auto.html":                                              "wpt-reftest",
		"flexbox_flex-1-N.html":                                                   "wpt-reftest",
		"flexbox_flex-N-0-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-0-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-N-0-0.html":                                                 "wpt-reftest",
		"flexbox_flex-N-0-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-0-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-0-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-N-0-N.html":                                                 "wpt-reftest",
		"flexbox_flex-N-0-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-0-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-N-0-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-N-0-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-N-0-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-N-0-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-N-0-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-N-0-auto.html":                                              "wpt-reftest",
		"flexbox_flex-N-0.html":                                                   "wpt-reftest",
		"flexbox_flex-N-1-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-1-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-N-1-0.html":                                                 "wpt-reftest",
		"flexbox_flex-N-1-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-1-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-1-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-N-1-N.html":                                                 "wpt-reftest",
		"flexbox_flex-N-1-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-1-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-N-1-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-N-1-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-N-1-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-N-1-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-N-1-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-N-1-auto.html":                                              "wpt-reftest",
		"flexbox_flex-N-1.html":                                                   "wpt-reftest",
		"flexbox_flex-N-N-0-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-N-0-unitless.html":                                        "wpt-reftest",
		"flexbox_flex-N-N-0.html":                                                 "wpt-reftest",
		"flexbox_flex-N-N-N-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-N-N-N-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-N-N-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-N-N-N.html":                                                 "wpt-reftest",
		"flexbox_flex-N-N-Npercent-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-N-N-Npercent-shrink-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-N-N-Npercent-shrink.html":                                   "wpt-reftest",
		"flexbox_flex-N-N-Npercent.html":                                          "wpt-reftest",
		"flexbox_flex-N-N-auto-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flex-N-N-auto-shrink-ref.html":                                   "wpt-reftest-reference",
		"flexbox_flex-N-N-auto-shrink.html":                                       "wpt-reftest",
		"flexbox_flex-N-N-auto.html":                                              "wpt-reftest",
		"flexbox_flex-N-N.html":                                                   "wpt-reftest",
		"flexbox_flex-auto-ref.html":                                              "wpt-reftest-reference",
		"flexbox_flex-auto.html":                                                  "wpt-reftest",
		"flexbox_flex-basis-ref.html":                                             "wpt-reftest-reference",
		"flexbox_flex-basis-shrink-ref.html":                                      "wpt-reftest-reference",
		"flexbox_flex-basis-shrink.html":                                          "wpt-reftest",
		"flexbox_flex-basis.html":                                                 "wpt-reftest",
		"flexbox_flex-formatting-interop-ref.html":                                "wpt-reftest-reference",
		"flexbox_flex-formatting-interop.html":                                    "wpt-reftest",
		"flexbox_flex-initial-2-ref.html":                                         "wpt-reftest-reference",
		"flexbox_flex-initial-2.html":                                             "wpt-reftest",
		"flexbox_flex-initial-ref.html":                                           "wpt-reftest-reference",
		"flexbox_flex-initial.html":                                               "wpt-reftest",
		"flexbox_flex-natural-mixed-basis-auto-ref.html":                          "wpt-reftest-reference",
		"flexbox_flex-natural-mixed-basis-auto.html":                              "wpt-reftest",
		"flexbox_flex-natural-mixed-basis-ref.html":                               "wpt-reftest-reference",
		"flexbox_flex-natural-mixed-basis.html":                                   "wpt-reftest",
		"flexbox_flex-natural-ref.html":                                           "wpt-reftest-reference",
		"flexbox_flex-natural-variable-auto-basis-ref.html":                       "wpt-reftest-reference",
		"flexbox_flex-natural-variable-auto-basis.html":                           "wpt-reftest",
		"flexbox_flex-natural-variable-zero-basis-ref.html":                       "wpt-reftest-reference",
		"flexbox_flex-natural-variable-zero-basis.html":                           "wpt-reftest",
		"flexbox_flex-natural.html":                                               "wpt-reftest",
		"flexbox_flex-none-ref.html":                                              "wpt-reftest-reference",
		"flexbox_flex-none-wrappable-content-ref.html":                            "wpt-reftest-reference",
		"flexbox_flex-none-wrappable-content.html":                                "wpt-reftest",
		"flexbox_flex-none.html":                                                  "wpt-reftest",
		"flexbox_flex-unitless-basis-ref.html":                                    "wpt-reftest-reference",
		"flexbox_flow-column-reverse-wrap-ref.html":                               "wpt-reftest-reference",
		"flexbox_flow-column-reverse-wrap-reverse-ref.html":                       "wpt-reftest-reference",
		"flexbox_flow-column-reverse-wrap-reverse.html":                           "wpt-reftest",
		"flexbox_flow-column-reverse-wrap.html":                                   "wpt-reftest",
		"flexbox_flow-column-wrap-ref.html":                                       "wpt-reftest-reference",
		"flexbox_flow-column-wrap-reverse-ref.html":                               "wpt-reftest-reference",
		"flexbox_flow-column-wrap-reverse.html":                                   "wpt-reftest",
		"flexbox_flow-column-wrap.html":                                           "wpt-reftest",
		"flexbox_flow-row-wrap-ref.html":                                          "wpt-reftest-reference",
		"flexbox_flow-row-wrap-reverse-ref.html":                                  "wpt-reftest-reference",
		"flexbox_flow-row-wrap-reverse.html":                                      "wpt-reftest",
		"flexbox_flow-row-wrap.html":                                              "wpt-reftest",
		"flexbox_generated-flex-ref.html":                                         "wpt-reftest-reference",
		"flexbox_generated-flex.html":                                             "wpt-reftest",
		"flexbox_generated-nested-flex.html":                                      "wpt-reftest",
		"flexbox_generated-ref.html":                                              "wpt-reftest-reference",
		"flexbox_generated.html":                                                  "wpt-reftest",
		"flexbox_inline-float.html":                                               "wpt-reftest",
		"flexbox_inline-ref.html":                                                 "wpt-reftest-reference",
		"flexbox_inline.html":                                                     "wpt-reftest",
		"flexbox_item-bottom-float-ref.html":                                      "wpt-reftest-reference",
		"flexbox_item-bottom-float.html":                                          "wpt-reftest",
		"flexbox_item-clear-ref.html":                                             "wpt-reftest-reference",
		"flexbox_item-clear.html":                                                 "wpt-reftest",
		"flexbox_item-float-ref.html":                                             "wpt-reftest-reference",
		"flexbox_item-float.html":                                                 "wpt-reftest",
		"flexbox_item-top-float-ref.html":                                         "wpt-reftest-reference",
		"flexbox_item-top-float.html":                                             "wpt-reftest",
		"flexbox_item-vertical-align-ref.html":                                    "wpt-reftest-reference",
		"flexbox_item-vertical-align.html":                                        "wpt-reftest",
		"flexbox_justifycontent-center-ref.html":                                  "wpt-reftest-reference",
		"flexbox_justifycontent-center.html":                                      "wpt-reftest",
		"flexbox_justifycontent-end-ref.html":                                     "wpt-reftest-reference",
		"flexbox_justifycontent-end-rtl-ref.html":                                 "wpt-reftest-reference",
		"flexbox_justifycontent-end-rtl.html":                                     "wpt-reftest",
		"flexbox_justifycontent-end.html":                                         "wpt-reftest",
		"flexbox_justifycontent-flex-end-ref.html":                                "wpt-reftest-reference",
		"flexbox_justifycontent-flex-end.html":                                    "wpt-reftest",
		"flexbox_justifycontent-flex-start-ref.html":                              "wpt-reftest-reference",
		"flexbox_justifycontent-flex-start.html":                                  "wpt-reftest",
		"flexbox_justifycontent-left-001-ref.html":                                "wpt-reftest-reference",
		"flexbox_justifycontent-left-001.html":                                    "wpt-reftest",
		"flexbox_justifycontent-left-002-ref.html":                                "wpt-reftest-reference",
		"flexbox_justifycontent-left-002.html":                                    "wpt-reftest",
		"flexbox_justifycontent-right-001-ref.html":                               "wpt-reftest-reference",
		"flexbox_justifycontent-right-001.html":                                   "wpt-reftest",
		"flexbox_justifycontent-right-002-ref.html":                               "wpt-reftest-reference",
		"flexbox_justifycontent-right-002.html":                                   "wpt-reftest",
		"flexbox_justifycontent-spacearound-negative-ref.html":                    "wpt-reftest-reference",
		"flexbox_justifycontent-spacearound-negative.html":                        "wpt-reftest",
		"flexbox_justifycontent-spacearound-only-ref.html":                        "wpt-reftest-reference",
		"flexbox_justifycontent-spacearound-only.html":                            "wpt-reftest",
		"flexbox_justifycontent-spacearound-ref.html":                             "wpt-reftest-reference",
		"flexbox_justifycontent-spacearound.html":                                 "wpt-reftest",
		"flexbox_justifycontent-spacebetween-negative-ref.html":                   "wpt-reftest-reference",
		"flexbox_justifycontent-spacebetween-negative.html":                       "wpt-reftest",
		"flexbox_justifycontent-spacebetween-only-ref.html":                       "wpt-reftest-reference",
		"flexbox_justifycontent-spacebetween-only.html":                           "wpt-reftest",
		"flexbox_justifycontent-spacebetween-ref.html":                            "wpt-reftest-reference",
		"flexbox_justifycontent-spacebetween.html":                                "wpt-reftest",
		"flexbox_justifycontent-start-ref.html":                                   "wpt-reftest-reference",
		"flexbox_justifycontent-start-rtl-ref.html":                               "wpt-reftest-reference",
		"flexbox_justifycontent-start-rtl.html":                                   "wpt-reftest",
		"flexbox_justifycontent-start.html":                                       "wpt-reftest",
		"flexbox_justifycontent-stretch.html":                                     "wpt-reftest",
		"flexbox_margin-auto-overflow-ref.html":                                   "wpt-reftest-reference",
		"flexbox_margin-auto-overflow.html":                                       "wpt-reftest",
		"flexbox_margin-auto-ref.html":                                            "wpt-reftest-reference",
		"flexbox_margin-auto.html":                                                "wpt-reftest",
		"flexbox_margin-collapse-ref.html":                                        "wpt-reftest-reference",
		"flexbox_margin-left-ex-ref.html":                                         "wpt-reftest-reference",
		"flexbox_margin-left-ex.html":                                             "wpt-reftest",
		"flexbox_margin-ref.html":                                                 "wpt-reftest-reference",
		"flexbox_margin.html":                                                     "wpt-reftest",
		"flexbox_nested-flex.html":                                                "wpt-reftest",
		"flexbox_object-ref.html":                                                 "wpt-reftest-reference",
		"flexbox_object.html":                                                     "wpt-reftest",
		"flexbox_order-abspos-space-around-ref.html":                              "wpt-reftest-reference",
		"flexbox_order-abspos-space-around.html":                                  "wpt-reftest",
		"flexbox_order-box-ref.html":                                              "wpt-reftest-reference",
		"flexbox_order-box.html":                                                  "wpt-reftest",
		"flexbox_order-noninteger-invalid.html":                                   "wpt-reftest",
		"flexbox_order-ref.html":                                                  "wpt-reftest-reference",
		"flexbox_order.html":                                                      "wpt-reftest",
		"flexbox_quirks_body.html":                                                "wpt-reftest",
		"flexbox_rowspan-overflow-automatic.html":                                 "wpt-reftest",
		"flexbox_rowspan-overflow.html":                                           "wpt-reftest",
		"flexbox_rowspan-ref.html":                                                "wpt-reftest-reference",
		"flexbox_rowspan.html":                                                    "wpt-reftest",
		"flexbox_rtl-direction-ref.html":                                          "wpt-reftest-reference",
		"flexbox_rtl-direction.html":                                              "wpt-reftest",
		"flexbox_rtl-flow-ref.html":                                               "wpt-reftest-reference",
		"flexbox_rtl-flow-reverse-ref.html":                                       "wpt-reftest-reference",
		"flexbox_rtl-flow-reverse.html":                                           "wpt-reftest",
		"flexbox_rtl-flow.html":                                                   "wpt-reftest",
		"flexbox_rtl-order-ref.html":                                              "wpt-reftest-reference",
		"flexbox_rtl-order.html":                                                  "wpt-reftest",
		"flexbox_stf-abspos.html":                                                 "wpt-reftest",
		"flexbox_stf-fixpos.html":                                                 "wpt-reftest",
		"flexbox_stf-float.html":                                                  "wpt-reftest",
		"flexbox_stf-inline-block.html":                                           "wpt-reftest",
		"flexbox_stf-table-caption.html":                                          "wpt-reftest",
		"flexbox_stf-table-cell.html":                                             "wpt-reftest",
		"flexbox_stf-table-row-group.html":                                        "wpt-reftest",
		"flexbox_stf-table-row.html":                                              "wpt-reftest",
		"flexbox_stf-table-singleline-2.html":                                     "wpt-reftest",
		"flexbox_stf-table-singleline-ref.html":                                   "wpt-reftest-reference",
		"flexbox_stf-table-singleline.html":                                       "wpt-reftest",
		"flexbox_stf-table.html":                                                  "wpt-reftest",
		"flexbox_table-fixed-layout.html":                                         "wpt-reftest",
		"flexbox_visibility-collapse-line-wrapping-ref.html":                      "wpt-reftest-reference",
		"flexbox_visibility-collapse-line-wrapping.html":                          "wpt-reftest",
		"flexbox_visibility-collapse-ref.html":                                    "wpt-reftest-reference",
		"flexbox_visibility-collapse.html":                                        "wpt-reftest",
		"flexbox_width-overflow.html":                                             "wpt-reftest",
		"flexbox_wrap-long-ref.html":                                              "wpt-reftest-reference",
		"flexbox_wrap-long.html":                                                  "wpt-reftest",
		"flexbox_wrap-ref.html":                                                   "wpt-reftest-reference",
		"flexbox_wrap-reverse-ref.html":                                           "wpt-reftest-reference",
		"flexbox_wrap-reverse.html":                                               "wpt-reftest",
		"flexbox_wrap.html":                                                       "wpt-reftest",
		"flexbox_writing_mode_vertical_lays_out_contents_from_top_to_bottom.html": "wpt-reftest",
		"flexible-box-float.html":                                                 "wpt-reftest",
		"flexible-order.html":                                                     "wpt-reftest",
		"flexitem-stretch-range.html":                                             "wpt-reftest",
		"gap-001-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-001-lr.html":                                                         "wpt-reftest",
		"gap-001-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-001-ltr.html":                                                        "wpt-reftest",
		"gap-001-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-001-rl.html":                                                         "wpt-reftest",
		"gap-001-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-001-rtl.html":                                                        "wpt-reftest",
		"gap-002-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-002-lr.html":                                                         "wpt-reftest",
		"gap-002-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-002-ltr.html":                                                        "wpt-reftest",
		"gap-002-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-002-rl.html":                                                         "wpt-reftest",
		"gap-002-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-002-rtl.html":                                                        "wpt-reftest",
		"gap-003-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-003-lr.html":                                                         "wpt-reftest",
		"gap-003-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-003-ltr.html":                                                        "wpt-reftest",
		"gap-003-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-003-rl.html":                                                         "wpt-reftest",
		"gap-003-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-003-rtl.html":                                                        "wpt-reftest",
		"gap-004-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-004-lr.html":                                                         "wpt-reftest",
		"gap-004-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-004-ltr.html":                                                        "wpt-reftest",
		"gap-004-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-004-rl.html":                                                         "wpt-reftest",
		"gap-004-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-004-rtl.html":                                                        "wpt-reftest",
		"gap-005-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-005-lr.html":                                                         "wpt-reftest",
		"gap-005-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-005-ltr.html":                                                        "wpt-reftest",
		"gap-005-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-005-rl.html":                                                         "wpt-reftest",
		"gap-005-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-005-rtl.html":                                                        "wpt-reftest",
		"gap-006-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-006-lr.html":                                                         "wpt-reftest",
		"gap-006-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-006-ltr.html":                                                        "wpt-reftest",
		"gap-006-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-006-rl.html":                                                         "wpt-reftest",
		"gap-006-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-006-rtl.html":                                                        "wpt-reftest",
		"gap-007-lr-ref.html":                                                     "wpt-reftest-reference",
		"gap-007-lr.html":                                                         "wpt-reftest",
		"gap-007-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-007-ltr.html":                                                        "wpt-reftest",
		"gap-007-rl-ref.html":                                                     "wpt-reftest-reference",
		"gap-007-rl.html":                                                         "wpt-reftest",
		"gap-007-rtl-ref.html":                                                    "wpt-reftest-reference",
		"gap-007-rtl.html":                                                        "wpt-reftest",
		"gap-008-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-008-ltr.html":                                                        "wpt-reftest",
		"gap-009-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-009-ltr.html":                                                        "wpt-reftest",
		"gap-010-ltr-ref.html":                                                    "wpt-reftest-reference",
		"gap-010-ltr.html":                                                        "wpt-reftest",
		"gap-011.html":                                                            "wpt-reftest",
		"gap-012.html":                                                            "wpt-reftest",
		"gap-013.html":                                                            "wpt-reftest",
		"gap-014.html":                                                            "wpt-reftest",
		"gap-015.html":                                                            "wpt-reftest",
		"gap-016.html":                                                            "wpt-reftest",
		"gap-019.html":                                                            "wpt-reftest",
		"gap-020.html":                                                            "wpt-reftest",
		"gap-021.html":                                                            "wpt-reftest",
		"gap-collapse-ref.html":                                                   "wpt-reftest-reference",
		"gap-collapse.html":                                                       "wpt-reftest",
		"gap-percentage-wrap.html":                                                "wpt-reftest",
		"grandchild-span-height.html":                                             "wpt-reftest",
		"grid-flex-item-001.html":                                                 "wpt-reftest",
		"grid-flex-item-002.html":                                                 "wpt-reftest",
		"grid-flex-item-003.html":                                                 "wpt-reftest",
		"grid-flex-item-004.html":                                                 "wpt-reftest",
		"grid-flex-item-005.html":                                                 "wpt-reftest",
		"grid-flex-item-006.html":                                                 "wpt-reftest",
		"grid-flex-item-007.html":                                                 "wpt-reftest",
		"image-items-flake-001.html":                                              "wpt-reftest",
		"image-nested-within-definite-column-flexbox.html":                        "wpt-reftest",
		"inline-flex-column-image-load-ref.html":                                  "wpt-reftest-reference",
		"inline-flex-column-image-load.html":                                      "wpt-reftest",
		"inline-flex-min-content-height.html":                                     "wpt-reftest",
		"inline-flexbox-vertical-rl-image-flexitem-crash-print.html":              "wpt-reftest",
		"item-with-max-height-and-scrollbar.html":                                 "wpt-reftest",
		"item-with-table-with-infinite-max-intrinsic-width.html":                  "wpt-reftest",
		"justify-content-sideways-001.html":                                       "wpt-reftest",
		"justify-content_center.html":                                             "wpt-manual-test",
		"justify-content_flex-end.html":                                           "wpt-manual-test",
		"justify-content_flex-start.html":                                         "wpt-manual-test",
		"justify-content_space-around.html":                                       "wpt-manual-test",
		"justify-content_space-between-001.html":                                  "wpt-manual-test",
		"justify-content_space-between-003.tentative.html":                        "wpt-reftest",
		"layout-algorithm_algo-cross-line-001.html":                               "wpt-reftest",
		"layout-algorithm_algo-cross-line-002.html":                               "wpt-reftest",
		"min-size-auto-overflow-clip-ref.html":                                    "wpt-reftest-reference",
		"min-size-auto-overflow-clip.html":                                        "wpt-reftest",
		"multiline-column-max-height.html":                                        "wpt-reftest",
		"multiline-last-baseline-item-count-ref.html":                             "wpt-reftest-reference",
		"multiline-last-baseline-item-count.html":                                 "wpt-reftest",
		"multiline-reverse-wrap-baseline.html":                                    "wpt-reftest",
		"multiline-shrink-to-fit.html":                                            "wpt-reftest",
		"negative-margins-001.html":                                               "wpt-reftest",
		"nested-flex-image-loading-invalidates-intrinsic-sizes.html":              "wpt-reftest",
		"nested-orthogonal-flexbox-relayout.html":                                 "wpt-reftest",
		"order-painting.html":                                                     "wpt-reftest",
		"ortho-table-item-001.html":                                               "wpt-reftest",
		"overflow-area-001.html":                                                  "wpt-reftest",
		"overflow-area-002.html":                                                  "wpt-reftest",
		"overflow-area-003.html":                                                  "wpt-reftest",
		"overflow-auto-001.html":                                                  "wpt-reftest",
		"overflow-auto-005.html":                                                  "wpt-reftest",
		"overflow-auto-007.html":                                                  "wpt-reftest",
		"overflow-top-left-ref.html":                                              "wpt-reftest-reference",
		"overflow-top-left.html":                                                  "wpt-reftest",
		"padding-overflow.html":                                                   "wpt-reftest",
		"percentage-descendant-of-anonymous-flex-item.html":                       "wpt-reftest",
		"percentage-heights-002-ref.html":                                         "wpt-reftest-reference",
		"percentage-heights-002.html":                                             "wpt-reftest",
		"percentage-heights-004-ref.html":                                         "wpt-reftest-reference",
		"percentage-heights-004.html":                                             "wpt-reftest",
		"percentage-heights-005.html":                                             "wpt-reftest",
		"percentage-heights-006.html":                                             "wpt-reftest",
		"percentage-heights-007.html":                                             "wpt-reftest",
		"percentage-heights-008.html":                                             "wpt-reftest",
		"percentage-heights-009.html":                                             "wpt-reftest",
		"percentage-heights-010.html":                                             "wpt-reftest",
		"percentage-heights-014.html":                                             "wpt-reftest",
		"percentage-heights-015-ref.html":                                         "wpt-reftest-reference",
		"percentage-heights-015.html":                                             "wpt-reftest",
		"percentage-heights-016.html":                                             "wpt-reftest",
		"percentage-heights-017.html":                                             "wpt-reftest",
		"percentage-heights-018.html":                                             "wpt-reftest",
		"percentage-heights-019.html":                                             "wpt-reftest",
		"percentage-heights-020.html":                                             "wpt-reftest",
		"percentage-heights-021.html":                                             "wpt-reftest",
		"percentage-heights-022.html":                                             "wpt-reftest",
		"percentage-heights-023.html":                                             "wpt-reftest",
		"percentage-heights-024.html":                                             "wpt-reftest",
		"percentage-max-height-001.html":                                          "wpt-reftest",
		"percentage-max-height-002.html":                                          "wpt-reftest",
		"percentage-max-height-003.html":                                          "wpt-reftest",
		"percentage-max-height-004-ref.html":                                      "wpt-reftest-reference",
		"percentage-max-height-004.html":                                          "wpt-reftest",
		"percentage-max-height-005.html":                                          "wpt-reftest",
		"percentage-padding-002-ref.html":                                         "wpt-reftest-reference",
		"percentage-padding-002.html":                                             "wpt-reftest",
		"percentage-padding-003.html":                                             "wpt-reftest",
		"percentage-padding-004.html":                                             "wpt-reftest",
		"percentage-padding-005.html":                                             "wpt-reftest",
		"percentage-size-quirks-003.html":                                         "wpt-reftest",
		"percentage-size-subitems-001.html":                                       "wpt-reftest",
		"percentage-widths-001-ref.html":                                          "wpt-reftest-reference",
		"percentage-widths-001.html":                                              "wpt-reftest",
		"position-absolute-scrollbar-freeze-ref.html":                             "wpt-reftest-reference",
		"position-absolute-scrollbar-freeze.html":                                 "wpt-reftest",
		"position-fixed-001.html":                                                 "wpt-reftest",
		"position-relative-percentage-top-002.html":                               "wpt-reftest",
		"position-relative-percentage-top-003.html":                               "wpt-reftest",
		"relayout-intrinsic-block-size.html":                                      "wpt-reftest",
		"remove-wrapped-001.html":                                                 "wpt-reftest",
		"remove-wrapped-002.html":                                                 "wpt-reftest",
		"scrollbars-auto-ref.html":                                                "wpt-reftest-reference",
		"scrollbars-auto.html":                                                    "wpt-reftest",
		"scrollbars-no-margin-ref.html":                                           "wpt-reftest-reference",
		"scrollbars-no-margin.html":                                               "wpt-reftest",
		"scrollbars-ref.html":                                                     "wpt-reftest-reference",
		"scrollbars.html":                                                         "wpt-reftest",
		"select-element-multiple-ref.html":                                        "wpt-reftest-reference",
		"select-element-multiple.html":                                            "wpt-reftest",
		"select-element-zero-height-001-ref.html":                                 "wpt-reftest-reference",
		"select-element-zero-height-001.html":                                     "wpt-reftest",
		"select-element-zero-height-002-ref.html":                                 "wpt-reftest-reference",
		"select-element-zero-height-002.html":                                     "wpt-reftest",
		"stretch-flex-item-checkbox-input-ref.html":                               "wpt-reftest-reference",
		"stretch-flex-item-checkbox-input.html":                                   "wpt-reftest",
		"stretch-flex-item-radio-input-ref.html":                                  "wpt-reftest-reference",
		"stretch-flex-item-radio-input.html":                                      "wpt-reftest",
		"stretch-input-in-column.html":                                            "wpt-reftest",
		"stretch-obeys-min-max-001.html":                                          "wpt-reftest",
		"stretch-obeys-min-max-002.html":                                          "wpt-reftest",
		"stretch-obeys-min-max-003.html":                                          "wpt-reftest",
		"stretch-requires-computed-auto-size.html":                                "wpt-reftest",
		"stretched-child-in-nested-flexbox-001.html":                              "wpt-reftest",
		"stretched-child-in-nested-flexbox-002.html":                              "wpt-reftest",
		"stretched-child-in-nested-flexbox-003.html":                              "wpt-reftest",
		"stretching-orthogonal-flows.html":                                        "wpt-reftest",
		"svg-no-natural-size-grandchild.html":                                     "wpt-reftest",
		"svg-root-as-flex-item-001.html":                                          "wpt-reftest",
		"svg-root-as-flex-item-002.html":                                          "wpt-reftest",
		"svg-root-as-flex-item-003.html":                                          "wpt-reftest",
		"svg-root-as-flex-item-004.html":                                          "wpt-reftest",
		"svg-root-as-flex-item-005.html":                                          "wpt-reftest",
		"synthesize-vrl-baseline.html":                                            "wpt-reftest",
		"table-as-flex-item-max-content.html":                                     "wpt-reftest",
		"table-as-item-auto-min-width.html":                                       "wpt-reftest",
		"table-as-item-change-cell.html":                                          "wpt-reftest",
		"table-as-item-fixed-min-width-2.html":                                    "wpt-reftest",
		"table-as-item-fixed-min-width-3.html":                                    "wpt-reftest",
		"table-as-item-fixed-min-width.html":                                      "wpt-reftest",
		"table-as-item-flex-cross-size.html":                                      "wpt-reftest",
		"table-as-item-inflexible-in-column-1.html":                               "wpt-reftest",
		"table-as-item-inflexible-in-column-2.html":                               "wpt-reftest",
		"table-as-item-inflexible-in-row-1.html":                                  "wpt-reftest",
		"table-as-item-inflexible-in-row-2.html":                                  "wpt-reftest",
		"table-as-item-large-intrinsic-size.html":                                 "wpt-reftest",
		"table-as-item-min-content-height-1.tentative.html":                       "wpt-reftest",
		"table-as-item-min-content-height-2.tentative.html":                       "wpt-reftest",
		"table-as-item-min-height-1.html":                                         "wpt-reftest",
		"table-as-item-narrow-content-2.html":                                     "wpt-reftest",
		"table-as-item-narrow-content.html":                                       "wpt-reftest",
		"table-as-item-percent-width-cell-001-ref.html":                           "wpt-reftest-reference",
		"table-as-item-percent-width-cell-001.html":                               "wpt-reftest",
		"table-as-item-specified-height-002-ref.html":                             "wpt-reftest-reference",
		"table-as-item-specified-height-002.html":                                 "wpt-reftest",
		"table-as-item-specified-height-003-ref.html":                             "wpt-reftest-reference",
		"table-as-item-specified-height-003.html":                                 "wpt-reftest",
		"table-as-item-specified-height.html":                                     "wpt-reftest",
		"table-as-item-specified-width-vertical.html":                             "wpt-reftest",
		"table-as-item-specified-width.html":                                      "wpt-reftest",
		"table-as-item-stretch-cross-size-2.html":                                 "wpt-reftest",
		"table-as-item-stretch-cross-size-3.html":                                 "wpt-reftest",
		"table-as-item-stretch-cross-size-4.html":                                 "wpt-reftest",
		"table-as-item-stretch-cross-size-5.html":                                 "wpt-reftest",
		"table-as-item-stretch-cross-size.html":                                   "wpt-reftest",
		"table-as-item-wide-content.html":                                         "wpt-reftest",
		"table-flex-item-borders-001-ref.html":                                    "wpt-reftest-reference",
		"table-flex-item-borders-001.html":                                        "wpt-reftest",
		"table-flex-item-min-width-001-ref.html":                                  "wpt-reftest-reference",
		"table-flex-item-min-width-001.html":                                      "wpt-reftest",
		"table-item-flex-percentage-min-width-ref.html":                           "wpt-reftest-reference",
		"table-item-flex-percentage-min-width.html":                               "wpt-reftest",
		"table-item-flex-percentage-width-ref.html":                               "wpt-reftest-reference",
		"table-item-flex-percentage-width.html":                                   "wpt-reftest",
		"table-with-float-paint.html":                                             "wpt-reftest",
		"table-with-infinite-max-intrinsic-width.html":                            "wpt-reftest",
		"text-overflow-on-flexbox-001.html":                                       "wpt-reftest",
		"webkit-box-vertical-writing-mode-ref.html":                               "wpt-reftest-reference",
		"webkit-box-vertical-writing-mode.html":                                   "wpt-reftest",
		"whitespace-in-flexitem-001-ref.html":                                     "wpt-reftest-reference",
		"whitespace-in-flexitem-001.html":                                         "wpt-reftest",
	},
	"css/css-flexbox/abspos": {
		// Reftests and their reference pages, as in the
		// top-level area above: only the testharness files
		// run (Issue #931).
		"abspos-autopos-htb-ltr.html":                                 "wpt-reftest",
		"abspos-autopos-htb-rtl.html":                                 "wpt-reftest",
		"abspos-autopos-vlr-ltr.html":                                 "wpt-reftest",
		"abspos-autopos-vlr-rtl.html":                                 "wpt-reftest",
		"abspos-autopos-vrl-ltr.html":                                 "wpt-reftest",
		"abspos-autopos-vrl-rtl.html":                                 "wpt-reftest",
		"dynamic-align-self-001.html":                                 "wpt-reftest",
		"flex-abspos-align-self-safe-outer-cb-001-ref.html":           "wpt-reftest-reference",
		"flex-abspos-align-self-safe-outer-cb-001.tentative.html":     "wpt-reftest",
		"flex-abspos-align-self-safe-outer-cb-002-ref.html":           "wpt-reftest-reference",
		"flex-abspos-align-self-safe-outer-cb-002.tentative.html":     "wpt-reftest",
		"flex-abspos-align-self-safe-outer-cb-003-ref.html":           "wpt-reftest-reference",
		"flex-abspos-align-self-safe-outer-cb-003.tentative.html":     "wpt-reftest",
		"flex-abspos-staticpos-align-self-safe-001-ref.html":          "wpt-reftest-reference",
		"flex-abspos-staticpos-align-self-safe-001.html":              "wpt-reftest",
		"flex-abspos-staticpos-align-self-safe-002-ref.html":          "wpt-reftest-reference",
		"flex-abspos-staticpos-align-self-safe-002.html":              "wpt-reftest",
		"flex-abspos-staticpos-align-self-safe-003-ref.html":          "wpt-reftest-reference",
		"flex-abspos-staticpos-align-self-safe-003.html":              "wpt-reftest",
		"flex-abspos-staticpos-fallback-justify-content-001-ref.html": "wpt-reftest-reference",
		"flex-abspos-staticpos-fallback-justify-content-001.html":     "wpt-reftest",
		"flex-abspos-staticpos-justify-self-001-ref.html":             "wpt-reftest-reference",
		"flex-abspos-staticpos-justify-self-001.html":                 "wpt-reftest",
		"flex-abspos-staticpos-margin-001-ref.html":                   "wpt-reftest-reference",
		"flex-abspos-staticpos-margin-001.html":                       "wpt-reftest",
		"flex-abspos-staticpos-margin-002-ref.html":                   "wpt-reftest-reference",
		"flex-abspos-staticpos-margin-002.html":                       "wpt-reftest",
		"flex-abspos-staticpos-margin-003-ref.html":                   "wpt-reftest-reference",
		"flex-abspos-staticpos-margin-003.html":                       "wpt-reftest",
		"flexbox-abspos-child-001-ref.html":                           "wpt-reftest-reference",
		"flexbox-abspos-child-001a.html":                              "wpt-reftest",
		"flexbox-abspos-child-001b.html":                              "wpt-reftest",
		"flexbox-abspos-child-002-ref.html":                           "wpt-reftest-reference",
		"flexbox-abspos-child-002.html":                               "wpt-reftest",
		"flexbox_absolute-atomic-ref.html":                            "wpt-reftest-reference",
		"flexbox_absolute-atomic.html":                                "wpt-reftest",
		"flexbox_inline-abspos.html":                                  "wpt-reftest",
		"position-absolute-005-ref.html":                              "wpt-reftest-reference",
		"position-absolute-005.html":                                  "wpt-reftest",
		"position-absolute-006.html":                                  "wpt-reftest",
		"position-absolute-007.html":                                  "wpt-reftest",
		"position-absolute-008.html":                                  "wpt-reftest",
		"position-absolute-009.html":                                  "wpt-reftest",
		"position-absolute-010.html":                                  "wpt-reftest",
		"position-absolute-011.html":                                  "wpt-reftest",
		"position-absolute-containing-block-001-ref.html":             "wpt-reftest-reference",
		"position-absolute-containing-block-001.html":                 "wpt-reftest",
		"position-absolute-containing-block-002-ref.html":             "wpt-reftest-reference",
		"position-absolute-containing-block-002.html":                 "wpt-reftest",
	},
	"css/css-flexbox/alignment": {
		// Reftests and their reference pages, as in the
		// top-level area above: only the testharness files
		// run (Issue #931).
		"flex-align-baseline-column-rtl-direction.html":            "wpt-reftest",
		"flex-align-baseline-column-vert-lr-rtl-wrap-reverse.html": "wpt-reftest",
		"flex-align-baseline-column-vert-rl-rtl-wrap-reverse.html": "wpt-reftest",
		"flow-start-flow-end-align-properties-ref.html":            "wpt-reftest-reference",
		"flow-start-flow-end-align-properties.html":                "wpt-reftest",
		"flow-start-flow-end-justify-content-ref.html":             "wpt-reftest-reference",
		"flow-start-flow-end-justify-content.html":                 "wpt-reftest",
		"flow-start-flow-end-reverse-abspos-ref.html":              "wpt-reftest-reference",
		"flow-start-flow-end-reverse-abspos.html":                  "wpt-reftest",
		"flow-start-flow-end-reverse-ref.html":                     "wpt-reftest-reference",
		"flow-start-flow-end-reverse.html":                         "wpt-reftest",
		"flow-start-flow-end-wrap-reverse-ref.html":                "wpt-reftest-reference",
		"flow-start-flow-end-wrap-reverse.html":                    "wpt-reftest",
	},
	"css/css-flexbox/balance": {
		// Reftests and their reference pages, as in the
		// top-level area above: only the testharness files
		// run, plus the area's one crashtest (Issue #931).
		"balance-001-ref.html":                         "wpt-reftest-reference",
		"balance-001.html":                             "wpt-reftest",
		"balance-002-ref.html":                         "wpt-reftest-reference",
		"balance-002.html":                             "wpt-reftest",
		"balance-003-ref.html":                         "wpt-reftest-reference",
		"balance-003.html":                             "wpt-reftest",
		"balance-004-ref.html":                         "wpt-reftest-reference",
		"balance-004.html":                             "wpt-reftest",
		"balance-005-ref.html":                         "wpt-reftest-reference",
		"balance-005.html":                             "wpt-reftest",
		"balance-available-size-001-ref.html":          "wpt-reftest-reference",
		"balance-available-size-001.html":              "wpt-reftest",
		"balance-available-size-002-ref.html":          "wpt-reftest-reference",
		"balance-available-size-002.html":              "wpt-reftest",
		"balance-complex-ref.html":                     "wpt-reftest-reference",
		"balance-complex.html":                         "wpt-reftest",
		"balance-dynamic-001.html":                     "wpt-reftest",
		"balance-dynamic-002.html":                     "wpt-reftest",
		"balance-dynamic-003.html":                     "wpt-reftest",
		"balance-dynamic-004.html":                     "wpt-reftest",
		"balance-dynamic-005.html":                     "wpt-reftest",
		"balance-dynamic-006.html":                     "wpt-reftest",
		"balance-dynamic-007.html":                     "wpt-reftest",
		"balance-flex-grow-ref.html":                   "wpt-reftest-reference",
		"balance-flex-grow.html":                       "wpt-reftest",
		"balance-line-break-overflowing-item-ref.html": "wpt-reftest-reference",
		"balance-line-break-overflowing-item.html":     "wpt-reftest",
		"balance-line-count-intrinsic-001.html":        "wpt-reftest",
		"balance-line-count-intrinsic-002.html":        "wpt-reftest",
		"balance-line-count-intrinsic-003.html":        "wpt-reftest",
		"balance-line-count-intrinsic-004.html":        "wpt-reftest",
		"balance-line-count-intrinsic-005.html":        "wpt-reftest",
		"balance-line-count-intrinsic-006.html":        "wpt-reftest",
		"balance-line-count-intrinsic-007.html":        "wpt-reftest",
		"balance-min-line-count-001.html":              "wpt-reftest",
		"balance-min-line-count-002.html":              "wpt-reftest",
		"balance-min-line-count-003-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-003.html":              "wpt-reftest",
		"balance-min-line-count-004-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-004.html":              "wpt-reftest",
		"balance-min-line-count-005-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-005.html":              "wpt-reftest",
		"balance-min-line-count-006-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-006.html":              "wpt-reftest",
		"balance-min-line-count-007-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-007.html":              "wpt-reftest",
		"balance-min-line-count-008-ref.html":          "wpt-reftest-reference",
		"balance-min-line-count-008.html":              "wpt-reftest",
		"balance-negative-margin-001.html":             "wpt-reftest",
		"balance-percentage-size-001-ref.html":         "wpt-reftest-reference",
		"balance-percentage-size-001.html":             "wpt-reftest",
		"balance-percentage-size-002-ref.html":         "wpt-reftest-reference",
		"balance-percentage-size-002.html":             "wpt-reftest",
		"balance-start-bias-001-ref.html":              "wpt-reftest-reference",
		"balance-start-bias-001.html":                  "wpt-reftest",
		"balance-start-bias-002-ref.html":              "wpt-reftest-reference",
		"balance-start-bias-002.html":                  "wpt-reftest",
		"balance-start-bias-003-ref.html":              "wpt-reftest-reference",
		"balance-start-bias-003.html":                  "wpt-reftest",
		"balance-zero-size.html":                       "wpt-reftest",
		"webkit-box-no-balance.html":                   "wpt-reftest",
	},
	"css/css-flexbox/flex-lines": {
		// All eight suites are reftests or their reference
		// pages, so this area measures nothing yet — the
		// figure records that the flex-lines surface is
		// reftest-only in this harness (Issue #931).
		"multi-line-wrap-reverse-column-reverse-ref.html": "wpt-reftest-reference",
		"multi-line-wrap-reverse-column-reverse.html":     "wpt-reftest",
		"multi-line-wrap-reverse-row-reverse-ref.html":    "wpt-reftest-reference",
		"multi-line-wrap-reverse-row-reverse.html":        "wpt-reftest",
		"multi-line-wrap-with-column-reverse-ref.html":    "wpt-reftest-reference",
		"multi-line-wrap-with-column-reverse.html":        "wpt-reftest",
		"multi-line-wrap-with-row-reverse-ref.html":       "wpt-reftest-reference",
		"multi-line-wrap-with-row-reverse.html":           "wpt-reftest",
	},
	"css/css-flexbox/intrinsic-size": {
		// Reftests, as in the top-level area above: only
		// the testharness files run, plus the area's one
		// crashtest (Issue #931).
		"auto-min-size-001.html":                        "wpt-reftest",
		"col-flex-grow-negative-margin-001.html":        "wpt-reftest",
		"col-negative-margin-hidden-grid-item-001.html": "wpt-reftest",
		"col-wrap-001.html":                             "wpt-reftest",
		"col-wrap-002.html":                             "wpt-reftest",
		"col-wrap-003.html":                             "wpt-reftest",
		"col-wrap-006.html":                             "wpt-reftest",
		"col-wrap-007.html":                             "wpt-reftest",
		"col-wrap-008.html":                             "wpt-reftest",
		"col-wrap-009.html":                             "wpt-reftest",
		"col-wrap-011.html":                             "wpt-reftest",
		"col-wrap-012.html":                             "wpt-reftest",
		"col-wrap-013.html":                             "wpt-reftest",
		"col-wrap-014.html":                             "wpt-reftest",
		"col-wrap-015.html":                             "wpt-reftest",
		"col-wrap-016.html":                             "wpt-reftest",
		"col-wrap-017.html":                             "wpt-reftest",
		"col-wrap-020.html":                             "wpt-reftest",
		"col-wrap-dynamic.html":                         "wpt-reftest",
		"row-001.html":                                  "wpt-reftest",
		"row-002.html":                                  "wpt-reftest",
		"row-003.html":                                  "wpt-reftest",
		"row-004.html":                                  "wpt-reftest",
		"row-006.html":                                  "wpt-reftest",
		"row-007.html":                                  "wpt-reftest",
		"row-009.html":                                  "wpt-reftest",
		"row-010.html":                                  "wpt-reftest",
		"row-wrap-002.tentative.html":                   "wpt-reftest",
	},
	"css/css-flexbox/order": {
		// All six suites are reftests or their reference
		// pages, so this area measures nothing yet — the
		// figure records that the order subdirectory is
		// reftest-only in this harness. The order property
		// itself is also exercised by testharness suites of
		// the top-level area (Issue #931).
		"order-abs-children-painting-order-different-container.html": "wpt-reftest",
		"order-abs-children-painting-order.html":                     "wpt-reftest",
		"order-with-column-reverse-ref.html":                         "wpt-reftest-reference",
		"order-with-column-reverse.html":                             "wpt-reftest",
		"order-with-row-reverse-ref.html":                            "wpt-reftest-reference",
		"order-with-row-reverse.html":                                "wpt-reftest",
	},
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

	// Capped and Waited describe how collection settled; they are
	// harness-side observations, not part of the JSON report.
	// Capped is true when the wait hit settleMaxWait without the
	// result count stabilising and without the completion callback.
	Capped bool          `json:"-"`
	Waited time.Duration `json:"-"`
	// Alive is true when the final collection probe still got an
	// answer out of the session. For a crashtest (no testharness,
	// hence no results to collect) that is the pass criterion:
	// the file ran and the session did not die.
	Alive bool `json:"-"`
	// LimitEvents records the job-limit firings the session
	// reported while this file ran (Issue #888). A file with any
	// firing is excluded from the baseline comparison: a subtest
	// that was running when the wall-clock job limit fired records
	// the interrupt as its failure, so the collected set is the
	// limit's artifact, not the DOM implementation's verdict.
	LimitEvents []scripting.JobLimitEvent `json:"-"`
}

// excludedByLimit reports whether rep must be kept out of the
// baseline comparison because a job resource limit fired while the
// file ran (Issue #888).
func excludedByLimit(rep fileReport) bool {
	return len(rep.LimitEvents) > 0
}

// describeLimitEvents renders recorded limit firings in one line
// for the resource-limit log entry, so a firing stays identifiable
// (kind, stage, job) from the log alone.
func describeLimitEvents(evs []scripting.JobLimitEvent) string {
	parts := make([]string, 0, len(evs))
	for _, e := range evs {
		if e.Kind == "time" {
			parts = append(parts, fmt.Sprintf("time stage %d in job %q", e.Stage, e.Job))
		} else {
			parts = append(parts, fmt.Sprintf("%s in job %q", e.Kind, e.Job))
		}
	}
	return strings.Join(parts, "; ")
}

// settleTracker decides when result collection for one test file is
// finished. Some files never fire the testharness completion
// callback in this harness (their remaining work is driven by APIs
// the session only approximates), so collection cannot rely on the
// callback alone. The previous logic waited a fixed 3s grace period
// and collected whatever had arrived; under CPU load the async work
// could still be in flight at that point, so a run could collect
// fewer results than the baseline expects and fail spuriously
// (observed once after PR #865, not reproducible in 6 reruns).
//
// Instead, collection now settles when the result count has been
// unchanged for settleStableFor, with settleMaxWait as a hard cap.
// Under load the count keeps changing sporadically, which extends
// the wait and collects the full set; in the common case the count
// stops changing quickly and the wait is about the old grace period.
type settleTracker struct {
	start      time.Time
	lastChange time.Time
	lastCount  int
	stableFor  time.Duration
	maxWait    time.Duration
}

const (
	// settlePollInterval is how often the harness samples the
	// result count while waiting for a file to settle. Each sample
	// is an Eval, which also pumps the session's event loop.
	settlePollInterval = 100 * time.Millisecond
	// settleStableFor is how long the result count must stay
	// unchanged before collection settles without the completion
	// callback. It matches the old fixed grace period, so a file
	// that goes quiet immediately waits about as long as before.
	settleStableFor = 3 * time.Second
	// settleMaxWait caps the per-file wait. A file that reaches it
	// is collected as-is and logged as capped, so a future flake
	// can be traced to the file from the log alone.
	settleMaxWait = 30 * time.Second
)

func newSettleTracker(now time.Time) *settleTracker {
	return &settleTracker{
		start:      now,
		lastChange: now,
		lastCount:  -1,
		stableFor:  settleStableFor,
		maxWait:    settleMaxWait,
	}
}

// observe records one poll sample taken at now. It reports
// settled=true when collection should stop: immediately when the
// completion callback fired, once the count has been stable for
// stableFor, or at the maxWait cap (then capped=true).
func (tr *settleTracker) observe(now time.Time, count int, done bool) (settled, capped bool) {
	if count != tr.lastCount {
		tr.lastCount = count
		tr.lastChange = now
	}
	if done {
		return true, false
	}
	if now.Sub(tr.start) >= tr.maxWait {
		return true, true
	}
	if now.Sub(tr.lastChange) >= tr.stableFor {
		return true, false
	}
	return false, false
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

// vendoredFrameSrc resolves an iframe src from a vendored test
// file to a path inside the vendored tree, in the same way a WPT
// server resolves it against the server root: a leading "/" is
// root-relative, anything else is relative to the test file's
// directory. It reports false for references the harness cannot
// serve (absolute URLs, about: references, missing files).
func vendoredFrameSrc(areaDir, src string) (string, bool) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", false
	}
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "", false
	}
	p := u.Path
	if p == "" {
		return "", false
	}
	var rel string
	if strings.HasPrefix(p, "/") {
		rel = strings.TrimPrefix(p, "/")
	} else {
		rel = path.Join(areaDir, p)
	}
	rel = path.Clean(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	info, err := os.Stat(filepath.Join(testdataRoot, filepath.FromSlash(rel)))
	if err != nil || info.IsDir() {
		return "", false
	}
	return rel, true
}

// markVendoredFrames plays the loader for one test file (Issue
// #876): an iframe whose src resolves into the vendored tree is
// marked the way netload marks a fetched frame — data-asagao-src
// keeps the original reference, src becomes the vendored path the
// session reads back under its base directory. Without this, the
// frame keeps the empty fallback document and every subtest that
// reads its contentDocument fails on an empty tree.
func markVendoredFrames(areaDir string, doc *dom.Document) bool {
	root := doc.Body
	if root == nil {
		return false
	}
	for root.Parent != nil {
		root = root.Parent
	}
	marked := false
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "iframe" || n.Tag == "frame" {
			if _, has := n.Attr["srcdoc"]; !has {
				if rel, ok := vendoredFrameSrc(areaDir, n.Attr["src"]); ok {
					n.Attr["data-asagao-src"] = n.Attr["src"]
					n.Attr["src"] = "/" + rel
					marked = true
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return marked
}

// metaTagRe and metaAttrRe pick <meta> tags and their attributes
// out of a test file's raw HTML for queryVariants. Attribute order,
// case and quoting (double, single or none) may vary.
var (
	metaTagRe  = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	metaAttrRe = regexp.MustCompile(`(?is)([a-z][a-z0-9_:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// queryVariants returns the query variants a test file declares with
// <meta name="variant" content="?...">, in document order (Issue
// #902). Real WPT runs each variant as its own test URL, so a file
// such as dom/ranges/Range-in-shadow-after-the-shadow-removed.html
// reads location.search and does nothing useful without one. Only
// content values starting with "?" are query variants; a "#..."
// fragment variant or an empty content is not collected.
func queryVariants(raw []byte) []string {
	var variants []string
	for _, tag := range metaTagRe.FindAll(raw, -1) {
		attrs := map[string]string{}
		for _, m := range metaAttrRe.FindAllSubmatch(tag, -1) {
			key := strings.ToLower(string(m[1]))
			if _, seen := attrs[key]; seen {
				continue
			}
			attrs[key] = string(m[2]) + string(m[3]) + string(m[4])
		}
		if !strings.EqualFold(strings.TrimSpace(attrs["name"]), "variant") {
			continue
		}
		if content := strings.TrimSpace(attrs["content"]); strings.HasPrefix(content, "?") {
			variants = append(variants, content)
		}
	}
	return variants
}

// runVariants runs one vendored test file once per query variant it
// declares (Issue #902), or once without a query when it declares
// none, and merges the runs into a single report. Results are
// concatenated in variant order, so their indexes (the "#<n>" of
// the baseline key) number the variants' subtests consecutively.
// LimitEvents are concatenated too, so a limit firing in any variant
// keeps the whole file out of the baseline comparison as before.
// Done and Alive hold only if they hold for every variant, Capped
// if it holds for any, and Waited is the total wait. The harness
// status and message are the first variant's, replaced by the first
// later one that did not report OK, so a broken variant stays
// visible in the no-results log line.
func runVariants(t *testing.T, areaDir, name string) fileReport {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testdataRoot, filepath.FromSlash(areaDir), name))
	if err != nil {
		t.Fatal(err)
	}
	variants := queryVariants(raw)
	if len(variants) == 0 {
		return runFile(t, areaDir, name, "")
	}
	var merged fileReport
	for i, v := range variants {
		rep := runFile(t, areaDir, name, v)
		t.Logf("%s%s: collected %d result(s), done=%v capped=%v waited=%s",
			name, v, len(rep.Results), rep.Done, rep.Capped, rep.Waited.Round(time.Millisecond))
		if i == 0 {
			merged = rep
			continue
		}
		merged.Results = append(merged.Results, rep.Results...)
		merged.LimitEvents = append(merged.LimitEvents, rep.LimitEvents...)
		merged.Done = merged.Done && rep.Done
		merged.Capped = merged.Capped || rep.Capped
		merged.Alive = merged.Alive && rep.Alive
		merged.Waited += rep.Waited
		if merged.HarnessStatus == 0 && rep.HarnessStatus != 0 {
			merged.HarnessStatus = rep.HarnessStatus
			merged.HarnessMessage = rep.HarnessMessage
		}
	}
	return merged
}

// runFile runs one vendored test file. areaDir is the vendored
// directory relative to testdataRoot (e.g. "dom/nodes"). query is a
// query variant (see queryVariants) to put on the page URL, with or
// without its leading "?"; "" runs the file without a query.
func runFile(t *testing.T, areaDir, name, query string) fileReport {
	t.Helper()
	rel := filepath.Join(filepath.FromSlash(areaDir), name)
	raw, err := os.ReadFile(filepath.Join(testdataRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	// Log lines name the variant too, so each run of a file with
	// query variants stays identifiable (Issue #902).
	query = strings.TrimPrefix(query, "?")
	if query != "" {
		name += "?" + query
	}
	doc, err := dom.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("%s: dom.Parse: %v", name, err)
	}
	markVendoredFrames(areaDir, doc)
	scripts := scripting.Collect(doc, func(src string) (string, bool) {
		return resolveScript(areaDir, src)
	})
	var logs []string
	// The test file's own file: URL is the document URL: a frame
	// src relative to the test file resolves against its directory,
	// as it resolves against the document's URL on the WPT server.
	// A query variant goes on that URL, where location.search reads
	// it back as on the WPT server's variant URL (Issue #902).
	var pageURL *url.URL
	if abs, err := filepath.Abs(filepath.Join(testdataRoot, rel)); err == nil {
		pageURL = &url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: query}
	}
	s := scripting.NewSession(doc, pageURL, nil, func(level, text string) {
		logs = append(logs, level+": "+text)
	})
	defer s.Close()
	// attachLimits stamps a report with the session's job-limit
	// firings (Issue #888); every return path goes through it.
	attachLimits := func(rep fileReport) fileReport {
		rep.LimitEvents = s.JobLimitEvents()
		return rep
	}
	// The session reads frame documents back from the vendored
	// tree, as it reads a fetched frame's document from the
	// loader's directory. The base directory is set unconditionally
	// (not only when a parser-inserted frame was marked): a frame a
	// script creates and points into the tree navigates the same
	// way (Issue #866).
	if abs, err := filepath.Abs(testdataRoot); err == nil {
		s.SetBaseDir(abs)
		// Element geometry comes from the real layout engine, as the
		// browser host provides it (giobackend), so tests that read
		// boxes or mouse offsets see actual positions (Issue #881).
		if fonts, err := text.LoadFontSet(nil, "", "", "", ""); err == nil {
			s.SetGeometry(func(n *dom.Node) scripting.Geometry {
				boxes := make(map[*dom.Node]layout.BoxGeometry)
				if _, err := layout.Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), fonts, layout.Options{
					PageWidth: 768, PageHeight: 576, Continuous: true, Boxes: boxes, BaseDir: abs,
				}); err != nil {
					return scripting.Geometry{}
				}
				// Layout works in points; scripts see CSS pixels.
				box, ok := boxes[n]
				return scripting.Geometry{
					X: box.X / 0.75, Y: box.Y / 0.75, Width: box.Width / 0.75, Height: box.Height / 0.75,
					ClientWidth: box.ClientWidth / 0.75, ClientHeight: box.ClientHeight / 0.75,
					HasBox: ok,
				}
			})
		}
	}
	s.Run(scripts)

	// Synchronous tests are done when Run returns. Async tests may
	// still be in flight; wait until the completion callback fires
	// or the collected result count stabilises (see settleTracker).
	// Each poll is an Eval, which also pumps the session's timers.
	tracker := newSettleTracker(time.Now())
	capped := false
	for {
		out, has, err := s.Eval(`JSON.stringify({done: !!(globalThis.__wpt && globalThis.__wpt.done), n: (globalThis.__wpt ? globalThis.__wpt.results.length : -1)})`, "wpt-settle-check")
		settled := false
		if err == nil && has {
			var sample struct {
				Done bool `json:"done"`
				N    int  `json:"n"`
			}
			if json.Unmarshal([]byte(out), &sample) == nil {
				settled, capped = tracker.observe(time.Now(), sample.N, sample.Done)
			}
		}
		if settled {
			break
		}
		if time.Now().Sub(tracker.start) >= tracker.maxWait {
			capped = true
			break
		}
		time.Sleep(settlePollInterval)
	}
	waited := time.Since(tracker.start)
	out, has, err := s.Eval(`JSON.stringify(globalThis.__wpt || {results:[],done:false,harnessStatus:-1,harnessMessage:"no __wpt"})`, "wpt-collect")
	if err != nil {
		t.Logf("%s: collect eval: %v (logs: %s)", name, err, strings.Join(logs, " | "))
		return attachLimits(fileReport{HarnessStatus: -1, HarnessMessage: "collect-eval-error", Capped: capped, Waited: waited})
	}
	if !has {
		return attachLimits(fileReport{HarnessStatus: -1, HarnessMessage: "collect-no-value", Capped: capped, Waited: waited})
	}
	var rep fileReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Logf("%s: unmarshal report: %v (raw %q)", name, err, out)
		return attachLimits(fileReport{HarnessStatus: -1, HarnessMessage: "collect-bad-json", Capped: capped, Waited: waited})
	}
	rep.Capped = capped
	rep.Waited = waited
	rep.Alive = true
	if len(logs) > 0 {
		t.Logf("%s: session logs: %s", name, strings.Join(logs, " | "))
	}
	return attachLimits(rep)
}

// isCrashTest reports whether name is a WPT crashtest, by the same
// rule as WPT's manifest builder (tools/manifest/sourcefile.py,
// name_is_crashtest): the type flag — the part of the file name
// after the last "-", with any "."-separated meta flags dropped —
// is "crash", or the file lives in a crashtests directory (no
// vendored area has one). Note "remove-and-adopt-thcrash.html"
// does not qualify: its type flag is "thcrash", and in WPT it is a
// testharness test that happens to have crash in its name.
func isCrashTest(name string) bool {
	base := name
	if i := strings.LastIndex(base, "."); i >= 0 {
		base = base[:i]
	}
	i := strings.LastIndex(base, "-")
	if i < 0 {
		return false
	}
	flag := base[i+1:]
	if j := strings.Index(flag, "."); j >= 0 {
		flag = flag[:j]
	}
	return flag == "crash"
}

// runArea runs every vendored .html file of one area directory and
// checks the failures against the area's own baseline file, so each
// area's pass-rate stays visible on its own summary line.
func runArea(t *testing.T, kind, areaDir, baseline string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(testdataRoot, filepath.FromSlash(areaDir)))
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
		t.Fatalf("no vendored tests found in %s", areaDir)
	}

	fails := map[string]string{}
	total, skipped := 0, 0
	limited := map[string]bool{}
	for _, name := range files {
		if reason, ok := skippedFiles[areaDir][name]; ok {
			skipped++
			t.Logf("skip %s: %s", name, reason)
			continue
		}
		// A file with query variants runs once per variant and comes
		// back as one merged report (Issue #902).
		rep := runVariants(t, areaDir, name)
		// Always log how collection settled for this file, so a
		// future flake can be traced to the file (and to a capped
		// wait) from the log alone.
		t.Logf("%s: collected %d result(s), done=%v capped=%v waited=%s",
			name, len(rep.Results), rep.Done, rep.Capped, rep.Waited.Round(time.Millisecond))
		if excludedByLimit(rep) {
			// A job limit fired while this file ran (Issue #888):
			// whichever subtest was executing at that moment has
			// the interrupt recorded as its result, so the
			// collected set is the limit's artifact, not a verdict
			// on the implementation. The file is kept out of the
			// baseline comparison and recorded as resource-limit
			// instead of failing (or passing); a file that fires
			// only under load is compared again on a quiet rerun.
			// The name is recorded so finish also leaves the file's
			// baseline entries alone (Issue #951).
			limited[name] = true
			t.Logf("resource-limit %s: %s; excluded from baseline comparison", name, describeLimitEvents(rep.LimitEvents))
			continue
		}
		if isCrashTest(name) {
			// A crashtest carries no testharness results: in WPT
			// it is a single test that passes when the file loads
			// and runs without crashing. The harness equivalent
			// of "did not crash" is that the session still
			// answered the collection probe after running the
			// file. It counts as one test, like in WPT.
			total++
			if !rep.Alive {
				fails["wpt:"+name+"#0"] = "fail"
				t.Logf("FAIL %s: crashtest left the session unresponsive (%s)", name, rep.HarnessMessage)
			}
			continue
		}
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
	}
	finish(t, kind, baseline, total, skipped, limited, fails)
}

func TestWPTTraversal(t *testing.T) {
	runArea(t, "wpt-traversal", "dom/traversal", "baseline.txt")
}

func TestWPTNodes(t *testing.T) {
	runArea(t, "wpt-nodes", "dom/nodes", "baseline-nodes.txt")
}

func TestWPTEvents(t *testing.T) {
	runArea(t, "wpt-events", "dom/events", "baseline-events.txt")
}

func TestWPTRanges(t *testing.T) {
	runArea(t, "wpt-ranges", "dom/ranges", "baseline-ranges.txt")
}

func TestWPTParsing(t *testing.T) {
	runArea(t, "wpt-parsing", "domparsing", "baseline-parsing.txt")
}

func TestWPTCollections(t *testing.T) {
	runArea(t, "wpt-collections", "dom/collections", "baseline-collections.txt")
}

func TestWPTLists(t *testing.T) {
	runArea(t, "wpt-lists", "dom/lists", "baseline-lists.txt")
}

func TestWPTAbort(t *testing.T) {
	runArea(t, "wpt-abort", "dom/abort", "baseline-abort.txt")
}

func TestWPTSanitizer(t *testing.T) {
	runArea(t, "wpt-sanitizer", "sanitizer-api", "baseline-sanitizer.txt")
}

func TestWPTCustomElements(t *testing.T) {
	runArea(t, "wpt-custom-elements", "custom-elements", "baseline-custom-elements.txt")
}

func TestWPTShadowDOM(t *testing.T) {
	runArea(t, "wpt-shadow-dom", "shadow-dom", "baseline-shadow-dom.txt")
}

func TestWPTConsole(t *testing.T) {
	runArea(t, "wpt-console", "console", "baseline-console.txt")
}

func TestWPTHrTime(t *testing.T) {
	runArea(t, "wpt-hr-time", "hr-time", "baseline-hr-time.txt")
}

func TestWPTWebLocks(t *testing.T) {
	runArea(t, "wpt-web-locks", "web-locks", "baseline-web-locks.txt")
}

func TestWPTStorage(t *testing.T) {
	runArea(t, "wpt-storage", "storage", "baseline-storage.txt")
}

func TestWPTCompat(t *testing.T) {
	runArea(t, "wpt-compat", "compat", "baseline-compat.txt")
}

func TestWPTCookies(t *testing.T) {
	runArea(t, "wpt-cookies", "cookies", "baseline-cookies.txt")
}

func TestWPTQuirks(t *testing.T) {
	runArea(t, "wpt-quirks", "quirks", "baseline-quirks.txt")
}

func TestWPTCors(t *testing.T) {
	runArea(t, "wpt-cors", "cors", "baseline-cors.txt")
}

func TestWPTWebIDL(t *testing.T) {
	runArea(t, "wpt-webidl", "webidl", "baseline-webidl.txt")
}

func TestWPTWebIDLBinding(t *testing.T) {
	runArea(t, "wpt-webidl-binding", "webidl/ecmascript-binding", "baseline-webidl-binding.txt")
}

func TestWPTUIEvents(t *testing.T) {
	runArea(t, "wpt-uievents", "uievents", "baseline-uievents.txt")
}

func TestWPTResizeObserver(t *testing.T) {
	runArea(t, "wpt-resize-observer", "resize-observer", "baseline-resize-observer.txt")
}

func TestWPTIntersectionObserver(t *testing.T) {
	runArea(t, "wpt-intersection-observer", "intersection-observer", "baseline-intersection-observer.txt")
}

func TestWPTHTMLSyntaxParsing(t *testing.T) {
	runArea(t, "wpt-html-syntax-parsing", "html/syntax/parsing", "baseline-html-syntax-parsing.txt")
}

func TestWPTHTMLSyntaxCharset(t *testing.T) {
	runArea(t, "wpt-html-syntax-charset", "html/syntax/charset", "baseline-html-syntax-charset.txt")
}

func TestWPTHTMLSyntaxParsingHTMLFragments(t *testing.T) {
	runArea(t, "wpt-html-syntax-parsing-html-fragments", "html/syntax/parsing-html-fragments", "baseline-html-syntax-parsing-html-fragments.txt")
}

func TestWPTHTMLSyntaxParsingXMLFragments(t *testing.T) {
	runArea(t, "wpt-html-syntax-parsing-xml-fragments", "html/syntax/parsing-xml-fragments", "baseline-html-syntax-parsing-xml-fragments.txt")
}

func TestWPTHTMLSyntaxSerializingHTMLFragments(t *testing.T) {
	runArea(t, "wpt-html-syntax-serializing-html-fragments", "html/syntax/serializing-html-fragments", "baseline-html-syntax-serializing-html-fragments.txt")
}

func TestWPTHTMLSyntaxSerializingXMLFragments(t *testing.T) {
	runArea(t, "wpt-html-syntax-serializing-xml-fragments", "html/syntax/serializing-xml-fragments", "baseline-html-syntax-serializing-xml-fragments.txt")
}

func TestWPTHTMLSyntaxXMLDecl(t *testing.T) {
	runArea(t, "wpt-html-syntax-xmldecl", "html/syntax/xmldecl", "baseline-html-syntax-xmldecl.txt")
}

func TestWPTHTMLSyntaxSpeculativeCharset(t *testing.T) {
	runArea(t, "wpt-html-syntax-speculative-charset", "html/syntax/speculative-charset", "baseline-html-syntax-speculative-charset.txt")
}

func TestWPTHTMLWebAppAPIsAnimationFrames(t *testing.T) {
	runArea(t, "wpt-html-webappapis-animation-frames", "html/webappapis/animation-frames", "baseline-html-webappapis-animation-frames.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionClosingTheInputStream(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-closing-the-input-stream", "html/webappapis/dynamic-markup-insertion/closing-the-input-stream", "baseline-html-webappapis-dynamic-markup-insertion-closing-the-input-stream.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionDocumentWrite(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-document-write", "html/webappapis/dynamic-markup-insertion/document-write", "baseline-html-webappapis-dynamic-markup-insertion-document-write.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionDocumentWriteln(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-document-writeln", "html/webappapis/dynamic-markup-insertion/document-writeln", "baseline-html-webappapis-dynamic-markup-insertion-document-writeln.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionHtmlUnsafeMethods(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-html-unsafe-methods", "html/webappapis/dynamic-markup-insertion/html-unsafe-methods", "baseline-html-webappapis-dynamic-markup-insertion-html-unsafe-methods.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionOpeningTheInputStream(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-opening-the-input-stream", "html/webappapis/dynamic-markup-insertion/opening-the-input-stream", "baseline-html-webappapis-dynamic-markup-insertion-opening-the-input-stream.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionTheInnerhtmlProperty(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-the-innerhtml-property", "html/webappapis/dynamic-markup-insertion/the-innerhtml-property", "baseline-html-webappapis-dynamic-markup-insertion-the-innerhtml-property.txt")
}

func TestWPTHTMLWebAppAPIsDynamicMarkupInsertionTheOuterhtmlProperty(t *testing.T) {
	runArea(t, "wpt-html-webappapis-dynamic-markup-insertion-the-outerhtml-property", "html/webappapis/dynamic-markup-insertion/the-outerhtml-property", "baseline-html-webappapis-dynamic-markup-insertion-the-outerhtml-property.txt")
}

func TestWPTHTMLWebAppAPIsEvents(t *testing.T) {
	runArea(t, "wpt-html-webappapis-events", "html/webappapis/events", "baseline-html-webappapis-events.txt")
}

func TestWPTHTMLWebAppAPIsMicrotaskQueuing(t *testing.T) {
	runArea(t, "wpt-html-webappapis-microtask-queuing", "html/webappapis/microtask-queuing", "baseline-html-webappapis-microtask-queuing.txt")
}

func TestWPTHTMLWebAppAPIsScripting(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting", "html/webappapis/scripting", "baseline-html-webappapis-scripting.txt")
}

func TestWPTHTMLWebAppAPIsScriptingEventLoops(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-event-loops", "html/webappapis/scripting/event-loops", "baseline-html-webappapis-scripting-event-loops.txt")
}

func TestWPTHTMLWebAppAPIsScriptingEvents(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-events", "html/webappapis/scripting/events", "baseline-html-webappapis-scripting-events.txt")
}

func TestWPTHTMLWebAppAPIsScriptingEventsEventHandlerProcessingAlgorithmError(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-events-event-handler-processing-algorithm-error", "html/webappapis/scripting/events/event-handler-processing-algorithm-error", "baseline-html-webappapis-scripting-events-event-handler-processing-algorithm-error.txt")
}

func TestWPTHTMLWebAppAPIsScriptingProcessingModel2(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-processing-model-2", "html/webappapis/scripting/processing-model-2", "baseline-html-webappapis-scripting-processing-model-2.txt")
}

func TestWPTHTMLWebAppAPIsScriptingProcessingModel2IntegrationWithTheJavascriptJobQueue(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-processing-model-2-integration-with-the-javascript-job-queue", "html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue", "baseline-html-webappapis-scripting-processing-model-2-integration-with-the-javascript-job-queue.txt")
}

func TestWPTHTMLWebAppAPIsScriptingProcessingModel2UnhandledPromiseRejections(t *testing.T) {
	runArea(t, "wpt-html-webappapis-scripting-processing-model-2-unhandled-promise-rejections", "html/webappapis/scripting/processing-model-2/unhandled-promise-rejections", "baseline-html-webappapis-scripting-processing-model-2-unhandled-promise-rejections.txt")
}

func TestWPTHTMLWebAppAPIsStructuredClone(t *testing.T) {
	runArea(t, "wpt-html-webappapis-structured-clone", "html/webappapis/structured-clone", "baseline-html-webappapis-structured-clone.txt")
}

func TestWPTHTMLWebAppAPIsSystemStateAndCapabilitiesTheNavigatorObject(t *testing.T) {
	runArea(t, "wpt-html-webappapis-system-state-and-capabilities-the-navigator-object", "html/webappapis/system-state-and-capabilities/the-navigator-object", "baseline-html-webappapis-system-state-and-capabilities-the-navigator-object.txt")
}

func TestWPTHTMLWebAppAPIsTheWindoworworkerglobalscopeMixin(t *testing.T) {
	runArea(t, "wpt-html-webappapis-the-windoworworkerglobalscope-mixin", "html/webappapis/the-windoworworkerglobalscope-mixin", "baseline-html-webappapis-the-windoworworkerglobalscope-mixin.txt")
}

func TestWPTHTMLWebAppAPIsTimers(t *testing.T) {
	runArea(t, "wpt-html-webappapis-timers", "html/webappapis/timers", "baseline-html-webappapis-timers.txt")
}

func TestWPTHTMLWebAppAPIsUpdateRendering(t *testing.T) {
	runArea(t, "wpt-html-webappapis-update-rendering", "html/webappapis/update-rendering", "baseline-html-webappapis-update-rendering.txt")
}

func TestWPTHTMLWebAppAPIsUserPrompts(t *testing.T) {
	runArea(t, "wpt-html-webappapis-user-prompts", "html/webappapis/user-prompts", "baseline-html-webappapis-user-prompts.txt")
}

func TestWPTHTMLDom(t *testing.T) {
	runArea(t, "wpt-html-dom", "html/dom", "baseline-html-dom.txt")
}

func TestWPTHTMLDomDirectionality(t *testing.T) {
	runArea(t, "wpt-html-dom-directionality", "html/dom/directionality", "baseline-html-dom-directionality.txt")
}

func TestWPTHTMLDomDocumentsDomTreeAccessors(t *testing.T) {
	runArea(t, "wpt-html-dom-documents-dom-tree-accessors", "html/dom/documents/dom-tree-accessors", "baseline-html-dom-documents-dom-tree-accessors.txt")
}

func TestWPTHTMLDomDocumentsDomTreeAccessorsDocumentGetElementsByName(t *testing.T) {
	runArea(t, "wpt-html-dom-documents-dom-tree-accessors-document-getelementsbyname", "html/dom/documents/dom-tree-accessors/document.getElementsByName", "baseline-html-dom-documents-dom-tree-accessors-document-getelementsbyname.txt")
}

func TestWPTHTMLDomDocumentsResourceMetadataManagement(t *testing.T) {
	runArea(t, "wpt-html-dom-documents-resource-metadata-management", "html/dom/documents/resource-metadata-management", "baseline-html-dom-documents-resource-metadata-management.txt")
}

func TestWPTHTMLDomElements(t *testing.T) {
	runArea(t, "wpt-html-dom-elements", "html/dom/elements", "baseline-html-dom-elements.txt")
}

func TestWPTHTMLDomElementsElementsInTheDom(t *testing.T) {
	runArea(t, "wpt-html-dom-elements-elements-in-the-dom", "html/dom/elements/elements-in-the-dom", "baseline-html-dom-elements-elements-in-the-dom.txt")
}

func TestWPTHTMLDomElementsGlobalAttributes(t *testing.T) {
	runArea(t, "wpt-html-dom-elements-global-attributes", "html/dom/elements/global-attributes", "baseline-html-dom-elements-global-attributes.txt")
}

func TestWPTHTMLDomElementsImages(t *testing.T) {
	runArea(t, "wpt-html-dom-elements-images", "html/dom/elements/images", "baseline-html-dom-elements-images.txt")
}

func TestWPTHTMLDomElementsBidiRequirements(t *testing.T) {
	runArea(t, "wpt-html-dom-elements-requirements-relating-to-bidirectional-algorithm-formatting-characters", "html/dom/elements/requirements-relating-to-bidirectional-algorithm-formatting-characters", "baseline-html-dom-elements-requirements-relating-to-bidirectional-algorithm-formatting-characters.txt")
}

func TestWPTHTMLDomElementsInnerText(t *testing.T) {
	runArea(t, "wpt-html-dom-elements-the-innertext-and-outertext-properties", "html/dom/elements/the-innertext-and-outertext-properties", "baseline-html-dom-elements-the-innertext-and-outertext-properties.txt")
}

func TestWPTHTMLDomPartialUpdatesTentative(t *testing.T) {
	runArea(t, "wpt-html-dom-partial-updates-tentative", "html/dom/partial-updates/tentative", "baseline-html-dom-partial-updates-tentative.txt")
}

func TestWPTHTMLDomPartialUpdatesTentativeFragment(t *testing.T) {
	runArea(t, "wpt-html-dom-partial-updates-tentative-fragment", "html/dom/partial-updates/tentative/fragment", "baseline-html-dom-partial-updates-tentative-fragment.txt")
}

func TestWPTHTMLDomRenderBlocking(t *testing.T) {
	runArea(t, "wpt-html-dom-render-blocking", "html/dom/render-blocking", "baseline-html-dom-render-blocking.txt")
}

func TestWPTCSSFlexbox(t *testing.T) {
	runArea(t, "wpt-css-flexbox", "css/css-flexbox", "baseline-css-flexbox.txt")
}

func TestWPTCSSFlexboxAbspos(t *testing.T) {
	runArea(t, "wpt-css-flexbox-abspos", "css/css-flexbox/abspos", "baseline-css-flexbox-abspos.txt")
}

func TestWPTCSSFlexboxAlignment(t *testing.T) {
	runArea(t, "wpt-css-flexbox-alignment", "css/css-flexbox/alignment", "baseline-css-flexbox-alignment.txt")
}

func TestWPTCSSFlexboxAnimation(t *testing.T) {
	runArea(t, "wpt-css-flexbox-animation", "css/css-flexbox/animation", "baseline-css-flexbox-animation.txt")
}

func TestWPTCSSFlexboxBalance(t *testing.T) {
	runArea(t, "wpt-css-flexbox-balance", "css/css-flexbox/balance", "baseline-css-flexbox-balance.txt")
}

func TestWPTCSSFlexboxFlexLines(t *testing.T) {
	runArea(t, "wpt-css-flexbox-flex-lines", "css/css-flexbox/flex-lines", "baseline-css-flexbox-flex-lines.txt")
}

func TestWPTCSSFlexboxGetComputedStyle(t *testing.T) {
	runArea(t, "wpt-css-flexbox-getcomputedstyle", "css/css-flexbox/getcomputedstyle", "baseline-css-flexbox-getcomputedstyle.txt")
}

func TestWPTCSSFlexboxIntrinsicSize(t *testing.T) {
	runArea(t, "wpt-css-flexbox-intrinsic-size", "css/css-flexbox/intrinsic-size", "baseline-css-flexbox-intrinsic-size.txt")
}

func TestWPTCSSFlexboxOrder(t *testing.T) {
	runArea(t, "wpt-css-flexbox-order", "css/css-flexbox/order", "baseline-css-flexbox-order.txt")
}

func TestWPTCSSFlexboxParsing(t *testing.T) {
	runArea(t, "wpt-css-flexbox-parsing", "css/css-flexbox/parsing", "baseline-css-flexbox-parsing.txt")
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
