#!/usr/bin/env python3
"""Freeze a Chrome --dump-dom snapshot into a self-contained HTML file.

- inlines <link rel=stylesheet> as <style> (fetched over HTTP), rewriting
  url(...) references to absolute URLs
- absolutizes relative href/src attributes against the page URL
- drops <script> elements (the dump is already the post-JS DOM; scripts
  must not run again and diverge the two engines)

Usage: freeze.py <dump.html> <page-url> <out.html>
"""
import re
import subprocess
import sys
from urllib.parse import urljoin


def fetch(url: str) -> str:
    out = subprocess.run(["curl", "-sL", "-m", "30", url],
                         capture_output=True, text=True)
    if out.returncode != 0:
        raise SystemExit(f"fetch failed: {url}: {out.stderr}")
    return out.stdout


def absolutize_css(css: str, css_url: str) -> str:
    def rep(m):
        ref = m.group(2).strip('\'"')
        if ref.startswith(("data:", "http:", "https:", "#")):
            return m.group(0)
        return f"url({urljoin(css_url, ref)})"
    return re.sub(r"url\(\s*(['\"]?)([^)'\"]+)\1\s*\)", rep, css)


def main() -> None:
    dump_path, page_url, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
    src = open(dump_path).read()

    src = re.sub(r"<script\b[^>]*>.*?</script>", "", src, flags=re.S | re.I)
    src = re.sub(r"<script\b[^>]*/>", "", src, flags=re.I)

    def inline_link(m):
        tag = m.group(0)
        if 'rel="stylesheet"' not in tag and "rel='stylesheet'" not in tag:
            return tag
        hm = re.search(r'href="([^"]+)"', tag) or re.search(r"href='([^']+)'", tag)
        if not hm:
            return tag
        css_url = urljoin(page_url, hm.group(1))
        css = absolutize_css(fetch(css_url), css_url)
        return f'<style data-frozen-from="{css_url}">\n{css}\n</style>'

    src = re.sub(r"<link[^>]*>", inline_link, src)

    def abs_attr(m):
        attr, ref = m.group(1), m.group(2)
        if ref.startswith(("data:", "http:", "https:", "#", "mailto:", "file:")):
            return m.group(0)
        return f'{attr}="{urljoin(page_url, ref)}"'

    src = re.sub(r'(src|href)="([^"]+)"', abs_attr, src)
    open(out_path, "w").write(src)
    print(f"frozen: {out_path} ({len(src)} bytes)")


if __name__ == "__main__":
    main()
