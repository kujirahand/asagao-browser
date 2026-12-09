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
- SVG tag names are normalized to the canonical camelCase form on both
  sides (Chrome's extractor lowercases them), so animateMotion, clipPath,
  linearGradient etc. do not show up as false DOM differences.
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

# SVG elements whose names are camelCase (HTML Standard, "SVG tag name
# adjustment"). Chrome's extractor lowercases tagName, asagao keeps the
# canonical form, so both sides are normalized to the canonical one.
_SVG_ADJUSTED_TAGS = """
altGlyph altGlyphDef altGlyphItem animateColor animateMotion
animateTransform clipPath feBlend feColorMatrix feComponentTransfer
feComposite feConvolveMatrix feDiffuseLighting feDisplacementMap
feDistantLight feDropShadow feFlood feFuncA feFuncB feFuncG feFuncR
feGaussianBlur feImage feMerge feMergeNode feMorphology feOffset
fePointLight feSpecularLighting feSpotLight feTile feTurbulence
foreignObject glyphRef linearGradient radialGradient textPath
""".split()
SVG_TAG_CASE = {t.lower(): t for t in _SVG_ADJUSTED_TAGS}


def normalize_tag(tag):
    """Canonical SVG camelCase form if tag is one of the adjusted names
    (case-insensitive); any other tag is returned untouched."""
    return SVG_TAG_CASE.get(tag.lower(), tag)


def normalize_path(path):
    """Apply normalize_tag to every segment of an asagao-style path,
    keeping the optional [n] index suffix."""
    out = []
    for seg in path.split("/"):
        m = re.fullmatch(r"([^\[\]]+)(\[\d+\])?", seg)
        if m is None:
            out.append(seg)
        else:
            out.append(normalize_tag(m.group(1)) + (m.group(2) or ""))
    return "/".join(out)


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
        tag, idx = normalize_tag(m.group(1)), int(m.group(2))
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
        b = dict(b, tag=normalize_tag(b["tag"]))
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
        p = normalize_path(m["path"].lstrip("/"))
        all_paths.add(p)
        if m.get("box") is None:
            continue
        bx = m["box"]
        out[p] = {
            "path": p,
            "id": m.get("id", ""),
            "tag": normalize_tag(m["tag"]),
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
