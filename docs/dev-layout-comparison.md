# Comparing Layout with Chrome — the Frozen-DOM Geometry Diff

A development note that records how to compare Asagao's layout against
Chrome's systematically, and how to verify an individual difference
once the comparison finds one. Established in
[Issue #527](https://github.com/kujirahand/asagao-browser/issues/527)
and used to find and fix Issues #532 (box-sizing) and #531 (margin
collapsing).

## Principle

- **Geometry is the main axis.** Compare every element's border box
  (size and position relative to its parent) between the two engines.
  The first element that diverges in a cluster — the *root cause* —
  is where the bug lives; its descendants usually just inherit the
  shift.
- **Pixel differences are not the main axis.** The rendering backends
  differ (font rasterization, anti-aliasing), so pixel equality is
  impossible in principle. Keep screenshots for human side-by-side
  checks only.
- **Freeze once, compare many times.** A live page changes between
  runs (ads, timestamps, A/B tests). Capture the page once as a
  *Frozen DOM*, then run both engines against that fixed input as
  often as needed.

## Fixed conditions

Layout results only compare under identical conditions:

| Condition | Value | Why |
| --- | --- | --- |
| Layout width | **794 CSS px** | Asagao's headless rendering is fixed to A4: 595.28 pt ÷ 0.75 = 794 px. Chrome must use `--window-size=794,1123`. |
| Scrollbars | hidden on the Chrome side | Without `--hide-scrollbars`, Chrome reserves ~15 px for the scrollbar and every width is off by that much. |
| Units | Asagao reports pt; divide by 0.75 | `gao query` returns pt. Chrome returns CSS px. |
| Snapshot | one frozen input for both engines | See the Frozen DOM section. |
| Network | the same proxy for both, when fetching a live page | Some sites refuse direct connections from some networks; freeze through the route that works, then compare offline. |

## Running it: the `just` recipe

The whole procedure below is wrapped in one recipe:

```sh
just frozen-diff https://example.org/
just frozen-diff path/to/page.html outdir
```

The target may be a URL or a local HTML file. The recipe runs
`scripts/layout-diff/frozen_diff.sh`, which freezes the page,
captures both engines' boxes and writes the diff to
`out/frozen-diff/<name>/` (or the given outdir): `frozen.html`,
`chrome.json`, `asagao.json` and `diff.txt`. Chrome is required
(auto-detected; override with `CHROME_BIN`). For sites that need a
proxy, pass `ASAGAO_PROXY=http://127.0.0.1:8888`. A prebuilt `gao`
can be supplied with `GAO_BIN`; otherwise the script builds one
into the outdir. `THRESHOLD`, `TOP` and `ALL` adjust the diff.

## Procedure

### 1. Capture the Chrome reference

For a static fixture, copy the HTML and inject the extraction script
(Appendix A) just before `</body>`. For a live page, first take the
post-JavaScript DOM:

```sh
chrome --headless=new --disable-gpu --no-sandbox --hide-scrollbars \
  --window-size=794,1123 --virtual-time-budget=5000 \
  --dump-dom "https://example.org/" > dump.html
```

`--dump-dom` returns the serialized DOM after scripts ran — that is
already the frozen DOM. Then turn it into a self-contained file with
`freeze.py` (Appendix C): it inlines `<link>` stylesheets as
`<style>`, rewrites `url(...)` and relative `href`/`src` to absolute
URLs, and removes `<script>` elements (scripts must not run a second
time and diverge the two engines).

Inject the extraction script into the frozen file the same way, and
run Chrome on it. The script writes every element's path, border-box
size and parent-relative position as JSON into
`<pre id="__boxdump">`, which `--dump-dom` carries out.

### 2. Capture the Asagao side

```sh
gao query '*' frozen.html > asagao.json
```

`query` reports the layout's BoxGeometry (the border box) for every
element that has one. Two format differences are normal and are
normalized by the diff tool: Chrome's paths are 0-based and always
indexed (`html[0]/body[0]/div[2]`), Asagao's are 1-based with
`html`/`head`/`body` unindexed and a leading slash.

### 3. Diff

```sh
python3 layout_diff.py --chrome chrome.json --asagao asagao.json \
  --threshold 4 --top 20 --all 10
```

The output has three parts:

1. **Element counts.** If the DOM counts differ, stop — the two
   engines did not parse the same document, and geometry comparison
   is meaningless until that is understood.
2. **Root causes.** Clusters of differences, each represented by the
   shallowest divergent element, with Chrome vs Asagao size and
   parent-relative position. This is the list to work through.
3. **Largest individual diffs** (`--all N`). Useful for spotting a
   single element that is wrong in a way the clustering hides (for
   example a 0×0 logo).

The `html` element itself is excluded (Asagao's internal box for it
is not the CSS box), and `body` is compared against the origin.

## Verifying a difference

A diff entry says *where* the engines disagree, not *why*. Verify in
this order:

1. **Isolate.** Build a minimal fixture that contains only the
   root-cause element, its relevant ancestors and its styles. Copy
   the computed styles from the frozen page; do not retype them from
   memory.
2. **Reproduce in isolation.** Run the same extraction on the minimal
   fixture in both engines. If the difference reproduces, the cause
   is inside that fixture. If it does not, the cause is an
   interaction with something outside it — widen the fixture step by
   step.
3. **Read the engine code only now.** With a failing minimal fixture,
   the relevant property and code path are usually identifiable
   (one property, one function).
4. **After the fix, re-check both levels.** The minimal fixture must
   reach zero difference, *and* the full frozen page must be
   re-compared: the cluster should disappear and the `body` height
   delta should shrink. A fix that only helps the fixture may have
   broken something else on the real page.

### Giving the log to an AI

Yes — this workflow was run with an AI throughout, and the diff
output is the right thing to hand over:

- **Do give** the `layout_diff.py` output (root causes plus the
  largest diffs). It is already compressed to causes; a few dozen
  lines carry the whole picture.
- **Do not give** the raw box JSON for a whole page. Hundreds of
  elements of raw numbers drown the signal; neither a human nor an
  AI triages that well.
- **Also give** the minimal fixture (or the frozen HTML) and the
  exact styles of the root-cause element, so the AI can reproduce
  before it theorizes.
- Ask for the isolation step explicitly. An AI that jumps from the
  log straight to a code change skips the step that separates
  coincidence from cause.

Worked examples:

- **box-sizing (Issue #532).** The gutenberg.org comparison showed
  one root cause: a flex grid at +403 px. The minimal fixture
  (`flex-basis: 330px; padding: 19px 24px` on the items) reproduced
  it alone — 380 px vs Chrome's 330 — and pointed at `box-sizing:
  border-box` not being applied to heights and flex item sizes.
- **Margin collapsing (Issue #531).** Two small fixtures disagreed
  only in `body` height, with opposite signs. The minimal fixture
  (a 50 px child with `margin-bottom: 16px`) reproduced it: Chrome
  collapses the last child's bottom margin through the parent,
  Asagao kept it inside. Note the follow-up trap the isolation
  exposed: the newline before `</body>` — a whitespace-only text
  run — must not break margin adjacency, or the collapse silently
  never happens on real documents.

## Pitfalls

- **Scrollbar width.** Forgetting `--hide-scrollbars` makes `body`
  779 px instead of 794 px on the Chrome side and poisons every
  width.
- **Page height vs box height.** The full scroll height can agree
  while individual boxes disagree (a collapsed margin stays in the
  scroll area). Compare boxes, not just the page total.
- **Fonts.** Glyph widths come from different font stacks, so text
  widths differ by a pixel or two even when the layout logic is
  identical. Judge by structure and by padding/border-inclusive
  sizes, not by exact text widths.
- **Inline elements.** An inline element's box is the union of its
  line fragments, expanded by its padding and border
  (Issue #529). An empty inline element produces no fragments and
  has no box.
- **Determinism of resources.** Images and web fonts must actually
  be loaded on both sides before capture; a missing image changes
  heights. Freeze only after the page settles
  (`--virtual-time-budget` on the Chrome side).
- **Live pages move.** Never compare a Chrome capture from today
  with an Asagao run against the live site tomorrow. Freeze first.

## Appendix A — extract.js (Chrome-side extraction)

```js
// Geometry extractor injected into the Chrome-side copy of a fixture.
// Walks every element, computes a stable path, the border-box size and
// the position relative to the parent element, then writes JSON into
// <pre id="__boxdump"> so `chrome --headless --dump-dom` can return it.
(function () {
  function pathOf(el) {
    var parts = [];
    var cur = el;
    while (cur && cur.nodeType === 1) {
      var idx = 0;
      var sib = cur.previousElementSibling;
      while (sib) { if (sib.tagName === cur.tagName) idx++; sib = sib.previousElementSibling; }
      parts.unshift(cur.tagName.toLowerCase() + '[' + idx + ']');
      cur = cur.parentElement;
    }
    return parts.join('/');
  }
  function collect() {
    var out = [];
    var all = document.querySelectorAll('*');
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.id === '__boxdump') continue;
      var r = el.getBoundingClientRect();
      var pr = null;
      if (el.parentElement) {
        var p = el.parentElement.getBoundingClientRect();
        pr = { x: r.left - p.left, y: r.top - p.top };
      }
      var lines = 0;
      try { lines = el.getClientRects().length; } catch (e) { /* ignore */ }
      out.push({
        path: pathOf(el),
        id: el.id || '',
        tag: el.tagName.toLowerCase(),
        w: r.width, h: r.height,
        x: r.left + window.scrollX, y: r.top + window.scrollY,
        rel: pr,
        rects: lines
      });
    }
    var pre = document.createElement('pre');
    pre.id = '__boxdump';
    pre.textContent = JSON.stringify({ pageH: document.documentElement.scrollHeight, boxes: out });
    document.body.appendChild(pre);
  }
  if (document.readyState === 'complete') collect();
  else window.addEventListener('load', collect);
})();
```

## Appendix B — layout_diff.py (the diff tool)

```python
#!/usr/bin/env python3
"""layout_diff.py - Stage-1 MVP geometry diff for Issue #527.

Compares element boxes between Chrome (reference) and asagao for one
static HTML fixture, following the design fixed in Issue #527:

- Compare SIZE (w/h) and PARENT-RELATIVE position, not absolute coords,
  so one early shift does not flood the report with cascade noise.
- Report only the SHALLOWEST elements whose diff exceeds the threshold
  (the root causes); descendants of a reported element are suppressed.
- DOM structure is checked first: paths present on only one side are
  listed separately (that is a DOM/JS problem, not a layout problem).
- Units are CSS px. asagao boxes are points, converted with /0.75.

Inputs:
  --chrome  chrome.json produced from the injected extractor
            (see extract.js; <name>.chrome.json next to the fixture)
  --asagao  JSON output of `gao query '*' fixture.html`
  --threshold  px threshold for size / relative-position diffs (default 4)

Exit code: 0 = no root-cause diffs, 1 = diffs found, 2 = usage error.
"""
import argparse
import json
import re
import sys

PT_TO_PX = 1.0 / 0.75


def chrome_key(box):
    """Convert a Chrome extractor path to the asagao NodePath format.

    Chrome: html[0]/body[0]/div[1]/div[0]  (0-based, index always shown)
    asagao: html/body/div[2]/div[1]        (1-based, html/head/body bare)
    """
    parts = []
    for seg in box["path"].split("/"):
        m = re.fullmatch(r"([a-z0-9_-]+)\[(\d+)\]", seg)
        if m is None:
            # Unknown segment shape (should not happen with extract.js,
            # which always emits tag[index]): keep it verbatim instead
            # of crashing, so the path shows up as a DOM difference.
            parts.append(seg)
            continue
        tag, idx = m.group(1), int(m.group(2))
        if tag in ("html", "head", "body"):
            parts.append(tag)
        else:
            parts.append(f"{tag}[{idx + 1}]")
    return "/".join(parts)


def load_chrome(path):
    data = json.load(open(path))
    out = {}
    for b in data["boxes"]:
        if b["tag"] in ("script", "style", "meta", "title", "link"):
            continue
        out[chrome_key(b)] = b
    return out


def load_asagao(path):
    """Returns (all_paths, boxed). all_paths covers every matched element
    (for the DOM structure check); boxed only those the layout gave a box.

    Stage-0 finding (Issue #527): `gao query` currently attaches a box
    only to elements that emit a layout item themselves, so containers
    such as a plain flex div, table/tr/tbody, html and body have no box.
    Geometry is therefore compared for boxed elements only, with the
    parent-relative position taken against the nearest boxed ancestor.
    """
    data = json.load(open(path))
    all_paths = set()
    out = {}
    for m in data["matches"]:
        if m["tag"] in ("script", "style", "meta", "title", "link"):
            continue
        p = m["path"].lstrip("/")
        all_paths.add(p)
        if m.get("box") is None:
            continue
        bx = m["box"]
        out[p] = {
            "path": p,
            "id": m.get("id", ""),
            "tag": m["tag"],
            "w": bx["width"] * PT_TO_PX,
            "h": bx["height"] * PT_TO_PX,
            "x": bx["x"] * PT_TO_PX,
            "y": bx["y"] * PT_TO_PX,
        }
    for p, b in out.items():
        b["rel"] = {"x": b["x"], "y": b["y"]}
        b["relbase"] = None
        parts = p.split("/")
        for i in range(len(parts) - 1, 0, -1):
            anc = "/".join(parts[:i])
            if anc in out:
                if i == 1:
                    # The root element's recorded origin is an internal
                    # artifact in asagao (its box can start far off-page);
                    # the document origin is (0,0) in both engines.
                    b["rel"] = {"x": b["x"], "y": b["y"]}
                else:
                    b["rel"] = {"x": b["x"] - out[anc]["x"], "y": b["y"] - out[anc]["y"]}
                b["relbase"] = anc
                break
    return all_paths, out


def chrome_relbase(chrome, p):
    parts = p.split("/")
    for i in range(len(parts) - 1, 0, -1):
        anc = "/".join(parts[:i])
        if anc in chrome:
            return anc
    return None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--chrome", required=True)
    ap.add_argument("--asagao", required=True)
    ap.add_argument("--threshold", type=float, default=4.0)
    ap.add_argument("--top", type=int, default=20)
    ap.add_argument("--all", type=int, default=0,
                    help="also list the N largest individual diffs")
    args = ap.parse_args()

    chrome = load_chrome(args.chrome)
    asagao_paths, asagao = load_asagao(args.asagao)
    th = args.threshold

    only_chrome = sorted(set(chrome) - asagao_paths)
    only_asagao = sorted(asagao_paths - set(chrome))
    common = sorted(set(chrome) & set(asagao))

    print(f"elements: chrome={len(chrome)} asagao-dom={len(asagao_paths)} asagao-boxed={len(asagao)} compared={len(common)}")
    if only_chrome or only_asagao:
        print("== DOM structure differences (not layout) ==")
        for p in only_chrome:
            print(f"  chrome only: {p}")
        for p in only_asagao:
            print(f"  asagao only: {p}")

    diffs = []
    for p in common:
        if p == "html":
            # The root element's box has different semantics in the two
            # engines (asagao records an internal root box, Chrome the
            # document box); it carries no layout signal, so it is
            # excluded from the geometry comparison.
            continue
        c, a = chrome[p], asagao[p]
        dw, dh = a["w"] - c["w"], a["h"] - c["h"]
        drx = dry = 0.0
        if a["relbase"] is not None and a["relbase"] in chrome:
            base = chrome[a["relbase"]]
            crel = {"x": c["x"] - base["x"], "y": c["y"] - base["y"]}
        else:
            crel = {"x": c["x"], "y": c["y"]}
        drx, dry = a["rel"]["x"] - crel["x"], a["rel"]["y"] - crel["y"]
        c = dict(c, rel=crel)
        worst = max(abs(dw), abs(dh), abs(drx), abs(dry))
        if worst > th:
            diffs.append((p, c, a, dw, dh, drx, dry, worst))

    # root causes only: drop any diff whose ancestor is also a diff
    diff_paths = {d[0] for d in diffs}
    roots = []
    for d in diffs:
        parts = d[0].split("/")
        ancestors = {"/".join(parts[:i]) for i in range(1, len(parts))}
        if not (ancestors & diff_paths):
            roots.append(d)
    roots.sort(key=lambda d: -d[7])

    print(f"== geometry diffs over {th:g}px: {len(diffs)} elements, {len(roots)} root causes ==")
    for p, c, a, dw, dh, drx, dry, worst in roots[: args.top]:
        label = f"#{a['id']}" if a["id"] else ""
        print(f"  {p} {label}")
        print(f"    size  chrome {c['w']:.1f}x{c['h']:.1f}  asagao {a['w']:.1f}x{a['h']:.1f}  (dw {dw:+.1f}, dh {dh:+.1f})")
        arel = a["rel"] or {"x": 0.0, "y": 0.0}
        print(f"    rel   chrome ({c['rel']['x']:.1f},{c['rel']['y']:.1f})  asagao ({arel['x']:.1f},{arel['y']:.1f})  (d {drx:+.1f},{dry:+.1f})  [base: {a.get('relbase') or 'page'}]")
    if args.all:
        ranked = sorted(diffs, key=lambda d: -d[7])
        print(f"== largest individual diffs (top {args.all}) ==")
        for p, c, a, dw, dh, drx, dry, worst in ranked[: args.all]:
            label = f"#{a['id']}" if a["id"] else ""
            print(f"  {p} {label}  size d({dw:+.1f},{dh:+.1f})  rel d({drx:+.1f},{dry:+.1f})  chrome {c['w']:.0f}x{c['h']:.0f} asagao {a['w']:.0f}x{a['h']:.0f}")
    return 1 if roots else 0


if __name__ == "__main__":
    sys.exit(main())
```

## Appendix C — freeze.py (Frozen DOM builder)

```python
#!/usr/bin/env python3
"""Freeze a Chrome --dump-dom snapshot into a self-contained HTML file.

- inlines <link rel=stylesheet> as <style> (fetched over HTTP), rewriting
  url(...) references to absolute URLs
- decodes fetched stylesheets tolerantly (BOM, @charset, UTF-8, Shift_JIS,
  EUC-JP, then UTF-8 with replacement), so a legacy-encoded CSS never aborts
  the freeze
- skips stylesheet URLs that answer with an HTML document (SPA fallback
  pages) instead of inlining them, leaving an HTML comment in their place
- absolutizes relative href/src attributes against the page URL
- drops <script> elements (the dump is already the post-JS DOM; scripts
  must not run again and diverge the two engines)
- contamination guard: aborts if inlining/absolutizing increased the number
  of <script>, <main> or <html> tags compared with the script-stripped dump

Usage: freeze.py <dump.html> <page-url> <out.html>
"""
import codecs
import re
import subprocess
import sys
from urllib.parse import urljoin

GUARDED_TAGS = ("script", "main", "html")


def fetch_bytes(url: str) -> bytes:
    out = subprocess.run(["curl", "-sL", "-m", "30", url],
                         capture_output=True)
    if out.returncode != 0:
        msg = out.stderr.decode("utf-8", errors="replace")
        raise SystemExit(f"fetch failed: {url}: {msg}")
    return out.stdout


def decode_text(data: bytes) -> str:
    """Decode bytes to str; never raises."""
    if data.startswith(codecs.BOM_UTF8):
        try:
            return data.decode("utf-8-sig")
        except UnicodeDecodeError:
            pass
    elif data.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)):
        try:
            return data.decode("utf-16")
        except UnicodeDecodeError:
            pass

    head = data[:1024].decode("latin-1")
    m = (re.search(r"@charset\s+[\"']([^\"']+)[\"']", head, re.I)
         or re.search(r"charset\s*=\s*[\"']?([\w.:-]+)", head, re.I))
    if m:
        try:
            name = codecs.lookup(m.group(1).strip().lower()).name
            return data.decode(name)
        except (LookupError, UnicodeDecodeError):
            pass

    for enc in ("utf-8", "shift_jis", "euc_jp"):
        try:
            return data.decode(enc)
        except UnicodeDecodeError:
            pass
    return data.decode("utf-8", errors="replace")


def fetch_text(url: str) -> str:
    return decode_text(fetch_bytes(url))


fetch = fetch_text


def looks_like_html(text: str) -> bool:
    """True when text is an HTML document rather than CSS.

    CSS that legitimately contains "<script" etc. inside a declaration value
    within the first 1024 chars is misdetected; acceptable collateral for a
    measurement tool.
    """
    if re.match(r"\s*<(!doctype|html)", text, re.I):
        return True
    return re.search(r"<(script|main|html)\b", text[:1024], re.I) is not None


def tag_counts(s: str) -> dict:
    return {t: len(re.findall(r"<" + t + r"\b", s, re.I))
            for t in GUARDED_TAGS}


def check_contamination(before: dict, after: dict) -> None:
    grew = [t for t in GUARDED_TAGS if after.get(t, 0) > before.get(t, 0)]
    if grew:
        detail = ", ".join(f"{t}: {before.get(t, 0)} -> {after.get(t, 0)}"
                           for t in GUARDED_TAGS)
        raise SystemExit("frozen: contamination detected, tag counts "
                         f"increased ({detail})")


def absolutize_css(css: str, css_url: str) -> str:
    def rep(m):
        ref = m.group(2).strip('\'"')
        if ref.startswith(("data:", "http:", "https:", "#")):
            return m.group(0)
        return f"url({urljoin(css_url, ref)})"
    return re.sub(r"url\(\s*(['\"]?)([^)'\"]+)\1\s*\)", rep, css)


def freeze_html(src: str, page_url: str, fetch_text_fn) -> str:
    src = re.sub(r"<script\b[^>]*>.*?</script>", "", src, flags=re.S | re.I)
    src = re.sub(r"<script\b[^>]*/>", "", src, flags=re.I)
    before = tag_counts(src)

    def inline_link(m):
        tag = m.group(0)
        if 'rel="stylesheet"' not in tag and "rel='stylesheet'" not in tag:
            return tag
        hm = re.search(r'href="([^"]+)"', tag) or re.search(r"href='([^']+)'", tag)
        if not hm:
            return tag
        css_url = urljoin(page_url, hm.group(1))
        text = fetch_text_fn(css_url)
        if looks_like_html(text):
            print(f"frozen: warning: skipped non-CSS response for {css_url}",
                  file=sys.stderr)
            return f"<!-- frozen: skipped non-CSS stylesheet: {css_url} -->"
        css = absolutize_css(text, css_url)
        return f'<style data-frozen-from="{css_url}">\n{css}\n</style>'

    src = re.sub(r"<link[^>]*>", inline_link, src)

    def abs_attr(m):
        attr, ref = m.group(1), m.group(2)
        if ref.startswith(("data:", "http:", "https:", "#", "mailto:", "file:")):
            return m.group(0)
        return f'{attr}="{urljoin(page_url, ref)}"'

    src = re.sub(r'(src|href)="([^"]+)"', abs_attr, src)
    check_contamination(before, tag_counts(src))
    return src


def main() -> None:
    dump_path, page_url, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
    with open(dump_path, encoding="utf-8", errors="replace") as f:
        src = f.read()
    src = freeze_html(src, page_url, fetch_text)
    with open(out_path, "w", encoding="utf-8") as f:
        f.write(src)
    print(f"frozen: {out_path} ({len(src)} bytes)")


if __name__ == "__main__":
    main()
```
