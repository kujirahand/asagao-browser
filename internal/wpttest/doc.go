//go:build wpt

// Package wpttest runs a vendored subset of the web-platform-tests
// (WPT) testharness tests against asagao's scripting session and
// reports a quantitative pass rate for the covered Web API surface.
//
// Scope: dom/traversal (pilot, Issue #858), dom/nodes and
// dom/events (Issue #864), dom/ranges, domparsing,
// dom/collections, dom/lists and dom/abort (Issue #900, measured
// and baselined only; no product fixes), sanitizer-api
// (Issue #909, also measured and baselined only), and
// custom-elements and shadow-dom (Issues #924 and #925, likewise
// measured and baselined only; no product fixes), console
// (Issue #944, likewise measured and baselined only: its vendored
// HTML suites all need WebDriver BiDi or are manual tests, so the
// measured rate is a harness-coverage figure, not a verdict on
// the console implementation), hr-time (Issue #945, likewise
// measured and baselined only; no product fixes), web-locks
// (Issue #946, likewise measured and baselined only: every
// vendored HTML suite is a secure-context .https.html file and
// is skipped, and the rest of the upstream suite is
// .https.any.js sources, so the area measures no subtests at
// all yet — the figure records that the Web Locks surface is
// entirely unmeasured, not a pass rate), storage
// (Issue #947, likewise measured and baselined only: every
// vendored HTML suite is a secure-context .https.html file and
// is skipped, and the rest of the upstream suite is
// .any.js / .window.js / .worker.js sources, so the area
// measures no subtests at all yet — the figure records that
// the Storage API surface is entirely unmeasured, not a pass
// rate), and quirks
// (Issue #943, likewise measured and baselined only: most of
// the area is reftests, which are skipped, and the testharness
// remainder shows that asagao has no quirks mode at all —
// document.compatMode is always "CSS1Compat" — plus a group
// of suites that never collect because they drive iframes
// through document.write and the window load event), and
// compat
// (Issue #942, likewise measured and baselined only: most of
// the area is reftests, which are skipped, and the testharness
// remainder shows that no -webkit- prefixed property alias
// exists on CSSStyleDeclaration and that the CSS global is
// not defined), cors
// (Issue #941, likewise measured and baselined only: both
// vendored HTML suites are WPT-server suites — a second origin
// learned through get-host-info {{...}} substitution plus
// wptserve Python handlers — and the rest of the upstream
// area is .htm suites and .any.js / .window.js sources, so
// the area measures no subtests at all yet — the figure
// records that the CORS surface is entirely unmeasured by
// this harness, not a verdict on the CORS implementation,
// which asagao does implement for fetch / XHR), and cookies
// (Issue #940, likewise measured and baselined only: only
// the area's three top-level suites are vendored — the rest
// of the upstream area lives in topic subdirectories, which
// the vendoring policy does not take, and those suites
// additionally need testdriver (their shared cookie-test.js
// calls test_driver.delete_all_cookies() around every case)
// or the wptserve cookie handlers — and the one measured
// failure shows document.cookie coming back undefined on a
// saved about:blank frame document), webidl
// (Issue #939, likewise measured and baselined only: the
// upstream area keeps almost all of its suites in the one
// subdirectory webidl/ecmascript-binding/, so the area is
// measured as two directories — webidl/ itself, whose only
// suite is current-realm, and webidl/ecmascript-binding/ —
// and the results show the single-realm binding model:
// objects an iframe document creates report the top-level
// realm, brand checks do not throw on incompatible
// receivers, and several interface-object descriptor and
// sequence-conversion details differ), uievents
// (Issue #938, likewise measured and baselined only: only
// the area's three top-level suites are vendored — the rest
// of the upstream area lives in topic subdirectories, which
// the vendoring policy does not take, and the interaction
// groups among them additionally need testdriver trusted
// input — and the measured failures show the constructor
// modifier* dictionary members not feeding getModifierState
// and UIEvent.prototype.pseudoTarget not implemented),
// resize-observer
// (Issue #937, likewise measured and baselined only: the
// area's suites are plain top-level HTML, so unlike
// web-locks / storage / cors this is a real measurement
// of the ResizeObserver implementation — the basic
// observe / notify suites pass, and the failures cluster
// in size computation: zoom is not applied, border-box
// and writing-mode sizes are exchanged or over-counted,
// scrollbars are not subtracted, content-box observation
// fires on the wrong changes, multi-fragment targets
// report one fragment, and the ResizeTestHelper-driven
// suites never complete inside the settle window), and
// intersection-observer
// (Issue #936, likewise measured and baselined only: the
// area's suites are plain top-level HTML, so unlike
// web-locks / storage / cors this is a real measurement
// of the IntersectionObserver implementation — the basic
// observe / notify suites pass, and the failures cluster
// in scroll and scroll-margin semantics the headless
// approximation does not model, SVG targets, iframe
// suites whose results never reach the harness, and
// constructor validation; two files are not baselined
// but skipped, one because its failure shape races the
// collection window and one because it intermittently
// deadlocks the frame round-trip), and
// html/syntax (Issue #935, likewise measured and baselined
// only: upstream html/syntax has no top-level files, so
// eight of its subdirectories are measured as areas of
// their own, following the webidl precedent. The parsing
// subdirectory is a real measurement of the HTML parser
// at 90.2% — its largest failure cluster is the html5lib
// runner suites, whose .dat loads all fail on XHR's
// unsupported file: scheme in this harness — while the
// charset / xmldecl / byte-stream areas mostly record
// that asagao has no encoding-sniffing layer, and the
// XML fragment areas show innerHTML / outerHTML not
// following the XML parsing and serialization rules.
// One parsing suite is skipped because it hangs the
// harness: the shadow-cycle file drives a native
// ancestor walk in internal/scripting that never
// terminates), and
// html/webappapis
// (Issue #934, likewise measured and baselined only: the
// upstream area keeps all of its suites in topic
// subdirectories, so — following the html/syntax
// precedent — each subdirectory is an independent area,
// twenty-three in all; the combined figure is 40.0% and
// the failures cluster in the document.write /
// document.open input-stream model, task and script
// ordering, event-handler content attributes and
// window.onerror argument details, and the unimplemented
// Worker surface; two sub-areas, atob and the
// agent-formalism integration, exist upstream only as
// .any.js sources and are not vendored), and
// html/dom
// (Issue #933, likewise measured and baselined only:
// upstream html/dom keeps its suites in topic
// subdirectories, so fourteen directories are measured
// as areas of their own, following the webidl /
// html-syntax precedent. The top-level area is
// dominated by the reflection suites: most of their
// ~28,000 failures are one cluster — the HTMLElement
// global reflected attributes (title / lang / dir /
// inert / autofocus / accessKey / tabIndex) are not
// implemented on the element wrappers — plus
// per-interface reflection value mismatches, and the
// four largest reflection files are skipped because
// their single synchronous reflection.js job sits at
// the session's per-job limits, so the collected
// prefix is load-dependent. Five of the fourteen
// areas measure nothing at all: directionality and
// the bidi-requirements directory are all reftests,
// elements/images is a single wptserve-handler suite,
// and the two partial-updates areas stream their
// subject documents from wptserve Python handlers), and
// css/css-flexbox
// (Issue #931, likewise measured and baselined only:
// the area is classification B — most of it is
// reftests, which are skipped with their reference
// pages — so the testharness remainder is measured
// as ten areas, the top level and the nine topic
// subdirectories that hold suites. The combined
// figure is 14.0%. The largest cluster is the 185
// suites driven from an onload handler, which never
// collect because the harness session does not
// deliver the load event — the same phenomenon
// recorded for quirks — followed by check-layout
// geometry mismatches in the top-level area, the
// undefined CSS global in the parsing / animation
// suites (the same gap as compat), and the
// flex-flow / flex-wrap parsing and computed-value
// differences in balance; flex-flow is one of the
// two flex features docs/unsupported.md lists as
// unimplemented. Two subdirectories, flex-lines and
// order, are reftest-only and measure nothing, and
// the area's .htm / .xhtml / .xht suites, its
// crashtests/ and interactive/ subdirectories and
// the reference/ pages are not vendored), and
// css/css-grid
// (Issue #932, likewise measured and baselined only:
// the Issue classifies the area as B — most of it is
// reftests, and 1,173 of the 1,878 vendored files are
// skipped as reftests, reference pages or visual
// tests. The top level and each first-level
// subdirectory are areas of their own, following the
// html/syntax precedent; the nested subdirectory
// trees — above all grid-lanes' two thousand files —
// are not vendored. Most of the testharness remainder
// is the check-layout family, which initiates from
// body.onload and never collects in this harness, as
// the quirks table-cell suites already showed; the
// parts that do measure record that the animation
// suites fail in setup on the undefined CSS global,
// and that in parsing (20.9%) the grid shorthand does
// not expand into its longhands and invalid
// track-list values are not rejected), and
// css/css-cascade
// (Issue #930, likewise measured and baselined only:
// the area is classification A (partly B) — the
// reftests are skipped with their reference pages —
// so the testharness remainder is measured as two
// areas, the top level and the parsing subdirectory.
// The combined figure is 22.4%. The largest cluster
// is the @scope suites (254 of the 402 top-level
// failures): the at-scope parsing suites fail on the
// CSSOM cssText serialization format of group rules
// (no space before the block and no newline inside
// it), and the remaining scope suites fail on @scope
// semantics and on the lightweight CSSOM's missing
// group-rule surface (no cssRules / insertRule on
// group rules, no CSSPositionTryRule — the same gap
// behind the declaration-context suite's 28
// failures), followed by the @layer CSSOM suites
// and the revert / revert-layer suites. Eight files
// collect no results at all, among them the
// all-prop revert suites, whose per-property test
// loop registers nothing here), and
// css/selectors
// (Issue #929, likewise measured and baselined only:
// the area is classification A (partly B) — the
// reftests are skipped with their reference pages —
// so the testharness remainder is measured as nine
// areas, the top level and the first-level
// subdirectories (attribute-case sits one level
// deeper, under attribute-selectors, and is an area
// of its own; old-tests is not vendored, because its
// suites are .xml documents, not HTML files). The
// combined figure is 60.3%. Invalidation is the
// strong area (93.9%); the top level (39.8%) is held
// back above all by the unimplemented :heading
// pseudo-class (the heading suite alone is 182 of
// its 580 failures), the focus-visible family
// (142, mostly results driven by the missing
// test_driver) and the :dir() suites. The
// attribute-case areas (25.3%) turn on two generated
// suites whose selector strings carry CSS comments,
// which the selector parser rejects in querySelector
// and matches. The parsing area records 0.0%: its
// suites run against the lightweight CSSOM through
// the shared parsing-testcommon helper, where valid
// selectors record no rule on the sheet and invalid
// ones do not throw in insertRule — the same CSSOM
// gap as css-cascade's. The media area (0.0%) needs
// the media loading / playback pseudo-classes, which
// are not implemented. Twenty-eight files whose
// every result is the missing-test_driver
// ReferenceError are skipped as
// testdriver-trusted-input instead of baselined), and
// css/cssom
// (Issue #928, likewise measured and baselined only:
// the upper cssom/ directory holds no test files
// upstream, so the area is css/cssom alone, measured
// as one area at 29.2%. The failures cluster in the
// lightweight CSSOM's surface: the undefined CSS
// global (44 subtests), the suites that build a
// <style> element and read its rules back through
// firstChild / sheet (77 subtests read firstChild of
// undefined, and the insertRule / CSSStyleRule /
// @import families collect no results at all
// because the element's sheet is undefined),
// constructable stylesheets, whose sheets are not
// applied to the layout and whose title is
// undefined, namespaced selector serialization (60),
// and getComputedStyle for pseudo-elements (49).
// Thirty-two files collect no results; seven of
// them are the getComputedStyle insets suites,
// whose shared helper is an ES module the module
// loader cannot load from a file: URL), and
// dom/observable
// (Issue #908; the API was implemented in Issue #1011 and
// 230 of 247 subtests pass. It
// is the first area whose suites are .any.js / .window.js
// sources), and encoding with its streams and legacy-mb-*
// subdirectories (Issue #913, measured and baselined only:
// 3,805 of 265,153 subtests pass).
// Everything lives behind the "wpt" build
// tag and runs only through `just test-wpt` (which adds the
// asagao_js tag), so `go test ./...` and `just check` never pay
// for it.
//
// .any.js / .window.js sources run through the window wrapper a
// WPT server would generate for them (see wrapper.go); the worker
// variants of .any.js sources are not run.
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
// Collection per file waits for the completion callback or for
// the result count to stabilise (see settleTracker in
// wpt_test.go): a fixed grace period proved load-sensitive, because
// files whose async work outlasted it were collected short and
// then mismatched the baseline. Every file logs how it settled
// (result count, callback or not, capped wait or not), so a flake
// can be traced to its file from the log alone.
//
// Known failures are recorded per area in baseline.txt
// (dom/traversal), baseline-nodes.txt, baseline-events.txt,
// baseline-ranges.txt, baseline-parsing.txt,
// baseline-collections.txt, baseline-lists.txt,
// baseline-abort.txt, baseline-sanitizer.txt,
// baseline-custom-elements.txt, baseline-shadow-dom.txt,
// baseline-console.txt, baseline-hr-time.txt,
// baseline-web-locks.txt and baseline-storage.txt (the last
// two empty: every vendored file of those areas is skipped)
// and baseline-quirks.txt, baseline-compat.txt and
// baseline-cors.txt (also empty: both vendored files are
// skipped as WPT-server suites) and baseline-cookies.txt,
// baseline-webidl.txt / baseline-webidl-binding.txt,
// baseline-uievents.txt, baseline-resize-observer.txt,
// baseline-intersection-observer.txt, the eight
// baseline-html-syntax-*.txt files, the
// twenty-three baseline-html-webappapis-*.txt
// files, the fourteen
// baseline-html-dom*.txt files, the ten
// baseline-css-flexbox*.txt files and
// baseline-css-grid.txt plus the twelve
// baseline-css-grid-*.txt files and the two
// baseline-css-cascade*.txt files and the nine
// baseline-css-selectors*.txt files and
// baseline-css-cssom.txt, baseline-observable.txt and the nine
// baseline-encoding*.txt files, one
// `wpt:<file>#<subtest-index> <class>` per line (the encoding files
// join consecutive indexes to `#<first>-<last>`). A run passes only
// when the actual failure set equals the area's baseline.
// Regenerate with UPDATE_BASELINE=1.
//
// One exclusion: if a job resource limit (the session's per-job
// wall-clock or memory watchdog) fired while a file ran, the file
// is kept out of the comparison and logged as resource-limit
// (Issue #888). The stage-1 interrupt is catchable, so it lands
// inside whichever subtest was running and is recorded as that
// subtest's ordinary failure; under CPU load that made files with
// long single-job test loops fail at a different subtest index on
// every run. The session reports firings structurally
// (Session.JobLimitEvents), and a file that fires only under load
// is compared again on a quiet rerun. Files whose own loops always
// exceed the job limit (the NodeList tampered files, like
// name-validation) are not run at all: they sit in skippedFiles
// with a session-resource-limit reason.
package wpttest
