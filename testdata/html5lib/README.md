# html5lib-tests / WPT test data

Vendored test corpora for the html5lib conformance tests (Issue #166).
They run only via `just test-html5lib`; the normal test suite does not
read this directory.

## Contents and provenance

| Directory | Source | Snapshot | Files | Size | Cases |
|---|---|---|---|---|---|
| `tree-construction/` | [web-platform-tests/wpt](https://github.com/web-platform-tests/wpt) `html/syntax/parsing/resources/*.dat` | commit `2f147eb52a5d1f098d3bcd2b3504cb3498da9e96` (2026-12-03) | 62 | 612KB | 1,973 |
| `tokenizer/` | [html5lib/html5lib-tests](https://github.com/html5lib/html5lib-tests) `tokenizer/*.test` | commit `c5495c539ca8a79c3c5107f5f14010bcff9a35d5` (2026-11-05) | 14 | 1.7MB | 6,820 |

The tree construction tests used to live in html5lib-tests; they are
now maintained solely in WPT (see the html5lib-tests README), so the
WPT copy is the canonical one. The copy bundled with
golang.org/x/net (56 files, 1,778 cases) is an older snapshot and is
not used.

## Licenses

- `LICENSE.wpt` — BSD 3-Clause, applies to `tree-construction/`.
- `LICENSE.html5lib-tests` — MIT, applies to `tokenizer/`.

## Updating

1. Fetch the new snapshot of each source repository.
2. Replace the `*.dat` / `*.test` files with the new ones.
3. Update the snapshot commits and the counts in the table above
   (recount with `grep -ac '^#data' tree-construction/*.dat` and by
   summing the `tests` arrays of the tokenizer JSON files).
4. Run `just test-html5lib`, review the baseline differences, and
   update `internal/html5libtest/baseline.txt` for the changes that
   are understood.
