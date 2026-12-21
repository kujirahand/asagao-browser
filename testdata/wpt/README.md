# WPT test data (DOM Traversal pilot)

Vendored subset of [web-platform-tests/wpt](https://github.com/web-platform-tests/wpt)
for the WPT testharness pilot (Issue #858). The tests run only via
`just test-wpt`; the normal test suite does not read this directory.

## Contents and provenance

| Path | Source in WPT | Files |
|---|---|---|
| `resources/testharness.js`, `resources/testharnessreport.js` | `resources/` | 2 |
| `dom/common.js`, `dom/constants.js` | `dom/` | 2 |
| `dom/traversal/*.html` | `dom/traversal/` | 17 |
| `dom/traversal/support/assert-node.js`, `dom/traversal/support/empty-document.html` | `dom/traversal/support/` | 2 |

- Snapshot commit: `75c374df604fcf5c0057cee2f519ed69247472df` (2026-12-21)
- License: `LICENSE` — BSD 3-Clause, applies to everything in this directory.
- Only the files listed above were fetched (raw file downloads from the
  pinned commit); the WPT repository was not cloned.

Not vendored: `dom/traversal/TreeWalker-nextNode-detached-currentNode.window.js`
— it is a `.window.js` source that a WPT runner first expands into a
generated HTML wrapper, which is out of scope for the pilot.

## How the harness uses these files

`internal/wpttest` parses each `dom/traversal/*.html` with
`internal/dom`, collects its scripts with `scripting.Collect`, and
resolves external script sources from this vendored tree. The one
substitution is `/resources/testharnessreport.js`: the harness serves
a small shim instead, which calls `setup({ output: false })` (the
vendor switch that disables testharness.js's own HTML result
rendering) and registers `add_result_callback` /
`add_completion_callback` handlers that record subtest results for
the harness to read back. The vendored `testharnessreport.js` itself
is kept unmodified for provenance.

## Known structural gaps at the snapshot date

- `TreeWalker-acceptNode-filter-cross-realm.html`,
  `TreeWalker-acceptNode-filter-cross-realm-null-browsing-context.html`
  and `TreeWalker-realm.html` are skipped by the harness: they need a
  separate browsing context (iframe `contentWindow` / `contentDocument`
  realms) and a window `load` event delivered to that frame, which the
  single-session synchronous harness does not drive.
- `NodeIterator.html`, `NodeIterator-removal.html` and `TreeWalker.html`
  run but produce no subtest results: their shared `dom/common.js`
  setup (`setupRangeTests`) calls `new Document()`, which asagao
  currently rejects with `TypeError: Illegal constructor`, so
  testharness aborts the file with a harness error before any subtest
  registers. Each such file is recorded in the baseline as one
  `no-results` failure so the gap stays visible and a future fix is
  detected as a baseline change.

## Updating

1. Fetch the files above from the new pinned WPT commit.
2. Update the snapshot commit in this README.
3. Run `just test-wpt`, review the baseline differences, and update
   `internal/wpttest/baseline.txt` (`UPDATE_BASELINE=1 just test-wpt`
   regenerates it) for the changes that are understood.
