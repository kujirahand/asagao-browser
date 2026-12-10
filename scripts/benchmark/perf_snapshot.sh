#!/bin/sh
# Take a frozen snapshot of a page for repeatable layout timing (Issue #658).
#
# Fetches the raw HTML with curl and turns it into a self-contained
# frozen.html with scripts/layout-diff/freeze.py (stylesheets inlined, URLs
# made absolute, scripts removed). The result is the input for perf_bench.py.
#
# Usage: perf_snapshot.sh <page-url> [out-dir]
#
# out-dir defaults to out/perf/<host>, which is git-ignored. Do not commit
# the snapshot: it is a third-party page (GitHub etc.).
set -eu

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	echo "usage: $0 <page-url> [out-dir]" >&2
	exit 2
fi
url=$1
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
host=$(printf '%s' "$url" | sed -e 's|^[a-z]*://||' -e 's|[/?#].*$||' -e 's|[^A-Za-z0-9._-]|_|g')
out=${2:-$root/out/perf/$host}
mkdir -p "$out"

echo "fetching $url" >&2
curl -fsL -m 60 -A "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36" \
	-o "$out/raw.html" "$url"
python3 -I "$root/scripts/layout-diff/freeze.py" "$out/raw.html" "$url" "$out/frozen.html"
printf '%s\n' "$url" >"$out/url.txt"
echo "frozen snapshot: $out/frozen.html" >&2
