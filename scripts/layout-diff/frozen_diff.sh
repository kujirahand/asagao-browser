#!/bin/sh
# Frozen-DOM layout comparison between Chrome and Asagao.
#
# Usage: frozen_diff.sh <url-or-html-file> [outdir]
#
# Environment:
#   CHROME_BIN    Chrome/Chromium binary (default: auto-detect)
#   GAO_BIN       prebuilt gao binary (default: build into outdir)
#   ASAGAO_PROXY  proxy URL for fetching and for Chrome, e.g.
#                 http://127.0.0.1:8888 (default: none)
#   THRESHOLD     diff threshold in px (default: 4)
#   TOP           root causes to list (default: 20)
#   ALL           largest individual diffs to list (default: 10)
#
# Method: docs/dev-layout-comparison.md. In short: capture Chrome's
# post-JS DOM once (--dump-dom), freeze it into a self-contained file
# (freeze.py), extract every element's border box from Chrome with an
# injected script (extract.js), take the same boxes from Asagao with
# `gao query`, and diff them (layout_diff.py). Outputs land in outdir:
# dump.html, frozen.html, chrome.json, asagao.json, diff.txt.
set -eu

TARGET=${1:?usage: frozen_diff.sh <url-or-html-file> [outdir]}
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

case "$TARGET" in
  http://*|https://*) URL=$TARGET ;;
  *) URL="" ;;
esac

if [ $# -ge 2 ] && [ -n "$2" ]; then
  OUT=$2
else
  NAME=$(printf '%s' "$TARGET" | sed -e 's|https\?://||' -e 's|[^A-Za-z0-9._-]|_|g' -e 's|_*$||')
  OUT="out/frozen-diff/$NAME"
fi
mkdir -p "$OUT"
case "$OUT" in /*) : ;; *) OUT="$(pwd)/$OUT" ;; esac

# --- Chrome binary ---------------------------------------------------
CHROME=${CHROME_BIN:-}
if [ -z "$CHROME" ]; then
  for c in google-chrome google-chrome-stable chromium chromium-browser \
           "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; do
    if command -v "$c" >/dev/null 2>&1 || [ -x "$c" ]; then CHROME=$c; break; fi
  done
fi
[ -n "$CHROME" ] || { echo "error: no Chrome/Chromium found; set CHROME_BIN" >&2; exit 2; }

PROXY_ARGS=""
if [ -n "${ASAGAO_PROXY:-}" ]; then
  PROXY_ARGS="--proxy-server=$ASAGAO_PROXY"
  # freeze.py fetches stylesheets with curl; route it the same way.
  export http_proxy=$ASAGAO_PROXY https_proxy=$ASAGAO_PROXY
  export HTTP_PROXY=$ASAGAO_PROXY HTTPS_PROXY=$ASAGAO_PROXY
fi

chrome_dump() { # $1 = input (URL or file:// URL), $2 = output file
  # shellcheck disable=SC2086
  "$CHROME" --headless=new --disable-gpu --no-sandbox --hide-scrollbars \
    --window-size=794,1123 --virtual-time-budget=5000 $PROXY_ARGS \
    --dump-dom "$1" > "$2" 2>/dev/null
}

# --- 1. Freeze -------------------------------------------------------
if [ -n "$URL" ]; then
  chrome_dump "$URL" "$OUT/dump.html"
  python3 "$DIR/freeze.py" "$OUT/dump.html" "$URL" "$OUT/frozen.html"
else
  cp "$TARGET" "$OUT/frozen.html"
fi

# --- 2. Chrome boxes -------------------------------------------------
python3 - "$OUT/frozen.html" "$DIR/extract.js" "$OUT/frozen.chrome.html" <<'PY'
import pathlib, sys
src = pathlib.Path(sys.argv[1]).read_text()
extract = pathlib.Path(sys.argv[2]).read_text()
assert "</body>" in src, "frozen HTML has no </body>"
pathlib.Path(sys.argv[3]).write_text(
    src.replace("</body>", f"<script>{extract}</script></body>", 1))
PY
chrome_dump "file://$OUT/frozen.chrome.html" "$OUT/chrome-dump.html"
python3 - "$OUT/chrome-dump.html" "$OUT/chrome.json" <<'PY'
import html, json, pathlib, re, sys
out = pathlib.Path(sys.argv[1]).read_text()
m = re.search(r'<pre id="__boxdump">(\{.*\})</pre>', out, re.S)
assert m, "no __boxdump in Chrome dump (extraction script did not run?)"
pathlib.Path(sys.argv[2]).write_text(html.unescape(m.group(1)))
PY

# --- 3. Asagao boxes ---------------------------------------------------
GAO=${GAO_BIN:-}
if [ -z "$GAO" ]; then
  GAO="$OUT/gao"
  if [ ! -x "$GAO" ]; then
    (cd "$DIR/../.." && go build -tags 'asagao_js asagao_websocket' \
      -o "$GAO" ./cmd/asagao)
  fi
fi
"$GAO" query '*' "$OUT/frozen.html" > "$OUT/asagao.json" 2>/dev/null

# --- 4. Diff -----------------------------------------------------------
python3 "$DIR/layout_diff.py" --chrome "$OUT/chrome.json" \
  --asagao "$OUT/asagao.json" --threshold "${THRESHOLD:-4}" \
  --top "${TOP:-20}" --all "${ALL:-10}" | tee "$OUT/diff.txt"
echo "frozen-diff: outputs in $OUT"
