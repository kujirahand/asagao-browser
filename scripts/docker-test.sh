#!/bin/sh
# Verify Issue #434 inside the Docker image built from the Dockerfile
# at the repository root (run it via `just docker-test`).
#
# Premise of the image: /usr/share/fonts holds the DejaVu family only
# and there is no Japanese font anywhere the engine searches. In that
# environment, before the fix, every page failed with
# "text: no usable font found". This script checks, in order:
#
#   1. the premise itself (DejaVu present, nothing else is)
#   2. the unit tests for the Latin fallback and the user font dirs
#      (they must PASS, not SKIP)
#   3. an English page renders headlessly (text and PNG) with no
#      "no usable font found" error
#   4. a Japanese page also renders (PNG); through the paged PDF path
#      its characters are reported as missing glyphs (tofu), while the
#      English page reports none — the documented behaviour when
#      Fonts.Japanese is false
#   5. the same English page still renders when DejaVu exists only in
#      the user font directory (~/.local/share/fonts), with the system
#      font directory moved away (restored on exit)
#
# An optional first argument is a URL to render as an extra check
# (for example https://example.com/); it needs network access and is
# skipped when omitted, so the default run works offline.
set -eu

step() { printf '\n== %s ==\n' "$*"; }
fail() { printf 'docker-test: FAIL: %s\n' "$*" >&2; exit 1; }

GAO=${GAO:-/usr/local/bin/gao}
if [ ! -x "$GAO" ]; then
    # Running outside the prebuilt image (or with a stale binary):
    # build the headless command the same way the Dockerfile does.
    GAO=/tmp/gao-docker-test
    CGO_ENABLED=0 go build -trimpath \
        -tags 'asagao_js asagao_websocket' -o "$GAO" ./cmd/asagao
fi

work=$(mktemp -d)
# Step 5 moves the system fonts aside; always put them back. The
# contents are moved rather than the directory itself, so the script
# also works when /usr/share/fonts is a mount point.
restore_fonts() {
    if [ -d "$work/system-fonts-bak" ]; then
        mkdir -p /usr/share/fonts
        for e in "$work/system-fonts-bak"/*; do
            if [ -e "$e" ]; then
                mv "$e" /usr/share/fonts/
            fi
        done
    fi
    return 0
}
cleanup() { restore_fonts || true; rm -rf "$work" || true; }
trap cleanup EXIT INT TERM

# ---------------------------------------------------------------- premise
step "1. premise: DejaVu Sans only, no Japanese font"
[ -f /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf ] \
    || fail "DejaVuSans.ttf not found under /usr/share/fonts/truetype/dejavu"
[ -f /usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf ] \
    || fail "DejaVuSans-Bold.ttf not found under /usr/share/fonts/truetype/dejavu"
fontfiles=$(find /usr/share/fonts /usr/local/share/fonts \
    "$HOME/.local/share/fonts" "$HOME/.fonts" \
    -type f \( -iname '*.ttf' -o -iname '*.ttc' -o -iname '*.otf' \) \
    2>/dev/null | sort || true)
printf '%s\n' "$fontfiles"
[ -n "$fontfiles" ] || fail "no font files found at all"
bad=$(printf '%s\n' "$fontfiles" | grep -v '/DejaVu' || true)
[ -z "$bad" ] || fail "non-DejaVu font present, premise broken: $bad"

# ------------------------------------------------------------ unit tests
step "2. unit tests: Latin fallback + user font dirs (must PASS, not SKIP)"
unitlog=$work/unit.log
go test ./internal/text/ -count=1 -v \
    -run 'TestLoadFontsFallsBackToLatinOnlyFont|TestDefaultFontDirsIncludeUserDirs' \
    >"$unitlog" 2>&1 || { cat "$unitlog"; fail "go test ./internal/text/ failed"; }
cat "$unitlog"
for t in TestLoadFontsFallsBackToLatinOnlyFont TestDefaultFontDirsIncludeUserDirs; do
    grep -q -- "--- PASS: $t" "$unitlog" || fail "$t did not PASS (skipped or missing)"
done

# ------------------------------------------------------------- fixtures
cat >"$work/en.html" <<'HTML'
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>English page</title></head>
<body><h1>Hello, Asagao</h1><p>This page is written in English only.</p></body></html>
HTML
cat >"$work/ja.html" <<'HTML'
<!DOCTYPE html>
<html lang="ja"><head><meta charset="utf-8"><title>Japanese page</title></head>
<body><h1>こんにちは</h1><p>これは日本語のページです。</p></body></html>
HTML

render_text() { # $1=input $2=prefix
    "$GAO" render -format text -o - "$1" >"$work/$2.txt" 2>"$work/$2.err" \
        || { cat "$work/$2.err"; fail "render (text) failed for $1"; }
    if grep -q "no usable font found" "$work/$2.err"; then
        cat "$work/$2.err"
        fail "render reported 'no usable font found' for $1"
    fi
}

# ------------------------------------------------------- English renders
step "3. English page renders with DejaVu Sans only"
render_text "$work/en.html" en
grep -q "Hello, Asagao" "$work/en.txt" || { cat "$work/en.txt"; fail "English text output lacks the page text"; }
"$GAO" render -format png -o "$work/en.png" "$work/en.html" 2>"$work/en-png.err" \
    || { cat "$work/en-png.err"; fail "render (png) failed for the English page"; }
[ -s "$work/en.png" ] || fail "English PNG output is empty"
[ "$(head -c 4 "$work/en.png" | od -An -tx1 | tr -d ' \n')" = "89504e47" ] \
    || fail "English PNG output does not start with the PNG magic"
echo "English page: text and PNG rendered, no 'no usable font found'"

# ------------------------------------------------- Japanese page / tofu
step "4. Japanese page renders as tofu (missing-glyph warning), not an error"
render_text "$work/ja.html" ja
"$GAO" render -format png -o "$work/ja.png" "$work/ja.html" 2>"$work/ja-png.err" \
    || { cat "$work/ja-png.err"; fail "render (png) failed for the Japanese page"; }
[ -s "$work/ja.png" ] || fail "Japanese PNG output is empty"
# The paged PDF path reports layout warnings with -warn; Japanese text
# must surface as missing glyphs there, English text must not.
"$GAO" render -paged -warn -format pdf -o "$work/ja.pdf" "$work/ja.html" 2>"$work/ja-pdf.err" \
    || { cat "$work/ja-pdf.err"; fail "render (pdf) failed for the Japanese page"; }
grep -q "missing glyph" "$work/ja-pdf.err" \
    || { cat "$work/ja-pdf.err"; fail "Japanese PDF reported no missing-glyph warning (tofu not detected)"; }
"$GAO" render -paged -warn -format pdf -o "$work/en.pdf" "$work/en.html" 2>"$work/en-pdf.err" \
    || { cat "$work/en-pdf.err"; fail "render (pdf) failed for the English page"; }
if grep -q "missing glyph" "$work/en-pdf.err"; then
    cat "$work/en-pdf.err"
    fail "English PDF unexpectedly reported missing glyphs"
fi
echo "Japanese page: rendered; missing-glyph (tofu) warning confirmed, English page has none"

# ------------------------------------------------- user font dir only
step "5. DejaVu only in ~/.local/share/fonts still renders"
mkdir -p "$HOME/.local/share/fonts"
cp /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf \
   /usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf \
   "$HOME/.local/share/fonts/"
mkdir -p "$work/system-fonts-bak"
for e in /usr/share/fonts/*; do
    if [ -e "$e" ]; then
        mv "$e" "$work/system-fonts-bak/"
    fi
done
# The system font directories must now yield no font files at all.
leftover=$(find /usr/share/fonts -type f \( -iname '*.ttf' -o -iname '*.ttc' -o -iname '*.otf' \) 2>/dev/null || true)
[ -z "$leftover" ] || fail "system fonts still visible after moving them aside: $leftover"
render_text "$work/en.html" userdir
grep -q "Hello, Asagao" "$work/userdir.txt" || fail "user-font-dir render lacks the page text"
restore_fonts
echo "user font directory: English page rendered from ~/.local/share/fonts alone"

# ------------------------------------------------------------ extra URL
if [ "${1:-}" != "" ]; then
    step "extra: rendering $1"
    "$GAO" render -format text -o - "$1" >"$work/url.txt" 2>"$work/url.err" \
        || { cat "$work/url.err"; fail "render failed for $1"; }
    if grep -q "no usable font found" "$work/url.err"; then
        cat "$work/url.err"
        fail "render reported 'no usable font found' for $1"
    fi
    head -c 200 "$work/url.txt"; echo
fi

step "docker-test: PASS (Issue #434)"
echo "- DejaVu Sans only: English page renders (no 'no usable font found')"
echo "- Japanese page renders as tofu with a missing-glyph warning"
echo "- ~/.local/share/fonts alone is enough to render"
