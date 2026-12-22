# WPT test data (DOM Traversal / Nodes / Events)

Vendored subset of [web-platform-tests/wpt](https://github.com/web-platform-tests/wpt)
for the WPT testharness harness (Issues #858, #864). The tests run only via
`just test-wpt`; the normal test suite does not read this directory.

## Contents and provenance

| Path | Source in WPT | Files |
|---|---|---|
| `resources/testharness.js`, `resources/testharnessreport.js` | `resources/` | 2 |
| `dom/common.js`, `dom/constants.js` | `dom/` | 2 |
| `dom/traversal/*.html` | `dom/traversal/` | 17 |
| `dom/traversal/support/assert-node.js`, `dom/traversal/support/empty-document.html` | `dom/traversal/support/` | 2 |
| `dom/nodes/*.html` (top level only) | `dom/nodes/` | 239 |
| `dom/nodes/*.js` (top level only, shared test scripts such as `attributes.js`, `creators.js`, `productions.js`) | `dom/nodes/` | 21 |
| `dom/nodes/Element-getElementsByTagName-change-document-HTMLNess-iframe.xml` | `dom/nodes/` | 1 |
| `common/dummy.xml`, `common/dummy.xhtml` (iframe documents for the `Document.createElement` / `createElementNS` suites) | `common/` | 2 |
| `dom/nodes/support/NodeList-static-length-tampered.js` | `dom/nodes/support/` | 1 |
| `dom/events/*.html` (top level only) | `dom/events/` | 92 |
| `dom/events/resources/*` (frame documents and shared scripts) | `dom/events/resources/` | 7 |

- Snapshot commit: `75c374df604fcf5c0057cee2f519ed69247472df` (2026-12-21)
- License: `LICENSE` — BSD 3-Clause, applies to everything in this directory.
- Only the files listed above were fetched (raw file downloads from the
  pinned commit); the WPT repository was not cloned.

Not vendored, with reasons:

- `.window.js` / `.any.js` sources (e.g. `dom/nodes/adoption.window.js`,
  `dom/events/EventTarget-addEventListener.any.js`): a WPT runner first
  expands them into generated HTML wrappers, which is out of scope.
- Non-HTML test documents (`.xhtml`, `.svg`, `.xml`, `.htm`): the harness
  runs testharness HTML files only.
- Subdirectories other than `support/` / `resources/`:
  `dom/nodes/crashtests/` (crash tests, not testharness),
  `dom/nodes/Document-contentType/` and
  `dom/nodes/Document-createElement-namespace-tests/` (data documents for
  the namespace suite), `dom/nodes/insertion-removing-steps/` and
  `dom/nodes/moveBefore/` (script-execution timing and rendering-dependent
  suites), `dom/events/non-cancelable-when-passive/` (needs testdriver
  trusted input), `dom/events/scrolling/` (needs real scrolling and
  animation frames).

## How the harness uses these files

`internal/wpttest` parses each area's `*.html` files with `internal/dom`,
collects their scripts with `scripting.Collect`, and resolves external
script sources from this vendored tree. It also plays the loader for
iframes (Issue #876): an iframe whose `src` resolves into the vendored
tree is marked like a fetched frame (`data-asagao-src` plus the vendored
path), and the session reads the frame document back from the tree, so
suites that read `iframe.contentDocument` test against the real frame
documents (including the XML / XHTML ones under `common/`). The one substitution is
`/resources/testharnessreport.js`: the harness serves a small shim
instead, which calls `setup({ output: false })` (the vendor switch that
disables testharness.js's own HTML result rendering) and registers
`add_result_callback` / `add_completion_callback` handlers that record
subtest results for the harness to read back. The vendored
`testharnessreport.js` itself is kept unmodified for provenance.

Each area has its own baseline file in `internal/wpttest`
(`baseline.txt` for traversal, `baseline-nodes.txt`,
`baseline-events.txt`) and its own summary line, so the areas' pass
rates stay visible separately. Files the harness does not run at all
are listed in `skippedFiles` in `wpt_test.go` with a reason (testdriver
trusted input, secure-context `.https.html`, WPT server `{{...}}`
template substitution, cross-realm iframes).

## Measured results (2026-12-21, Issue #864)

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| dom/traversal | 1,598 | 3 | 1,595 | 0 | 100.0% |
| dom/nodes | 9,457 | 5 | 5,699 | 3,753 | 60.3% |
| dom/events | 562 | 13 | 283 | 266 | 51.5% |

Before this expansion, dom/nodes measured 27.9% (2,469 / 8,853) and
dom/events 32.5% (190 / 598) on the same snapshot. The events total
shrank because the `webkit-*` files' shared helper registers fewer,
more specific subtests once the `AnimationEvent` constructor exists.

The remaining known failures cluster into groups that are tracked as
baseline, broadly: the namespace model asagao intentionally does not
have (`createElementNS`, `*NS` accessors, `DOMImplementation.createDocument`),
`DOMParser` plus processing-instruction pseudo-attributes, tests that
need a real browsing context (iframe document loading, document URL /
baseURI, unload), Range completeness, the Attr node model
(`createAttribute` / `getAttributeNode` identity), MutationObserver
record details, and — for events — activation behaviour of synthetic
clicks and dispatch on non-Node EventTargets (MessagePort and
friends).

## Updating

1. Fetch the files above from the new pinned WPT commit.
2. Update the snapshot commit in this README.
3. Run `just test-wpt`, review the baseline differences, and update the
   area baselines (`UPDATE_BASELINE=1 just test-wpt` regenerates them)
   for the changes that are understood.
