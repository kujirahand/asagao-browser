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
