#!/bin/sh
# Cross-compile the asagao CLI, build the asagao browser for the host platform, and package them into dist/.
# Usage: scripts/build-release.sh [version] [mode]
#   version defaults to "dev"; mode is all (default), cli or browser.
#   The release workflow runs the cli mode once and the browser mode once
#   per platform on native runners, because the browser build is a CGO
#   GUI binary and cannot be cross-compiled.
set -eu

version="${1:-dev}"
mode="${2:-all}"
case "$mode" in
all | cli | browser) ;;
*) echo "unknown mode: $mode (expected all, cli or browser)" >&2; exit 2 ;;
esac
# A tag may contain '/' (e.g. release/v1.0.0) and still match the
# workflow's v* trigger. Keep the original string for the embedded
# version, but never let it become a path separator in archive names.
filever=$(printf '%s' "$version" | tr '/' '-')
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

targets="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"
cmds="asagao"

rm -rf dist
mkdir -p dist
dist="$root/dist"

# pack_zip <stage_dir> <output.zip>: create a zip of the stage contents.
# Native Windows runners may not ship a `zip` binary; fall back to 7z and
# then to PowerShell's Compress-Archive.
pack_zip() {
	stage_dir=$1
	out=$2
	if command -v zip >/dev/null 2>&1; then
		(cd "$stage_dir" && zip -q -r "$out" .)
	elif command -v 7z >/dev/null 2>&1; then
		(cd "$stage_dir" && 7z a -tzip -bso0 -bsp0 "$out" .)
	else
		powershell -NoProfile -Command "Compress-Archive -Path '$stage_dir\*' -DestinationPath '$out' -Force"
	fi
}


if [ "$mode" != browser ]; then
for target in $targets; do
	os=${target%/*}
	arch=${target#*/}
	name="asagao_${filever}_${os}_${arch}"
	ext=""
	[ "$os" = windows ] && ext=".exe"

	stage=$(mktemp -d)
	for c in $cmds; do
		echo "build $c ($os/$arch)"
		CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
			-ldflags "-s -w -X main.version=$version" \
			-o "$stage/$c$ext" "./cmd/$c"
	done
	cp README.md README-ja.md LICENSE "$stage/"

	if [ "$os" = windows ]; then
		pack_zip "$stage" "$dist/$name.zip"
	else
		tar -C "$stage" -czf "$dist/$name.tar.gz" .
	fi
	rm -rf "$stage"
done
fi

# The browser build of asagao (cmd/asagao with the browser tag) is a CGO GUI
# binary, so unlike the CLI build it cannot be cross-compiled here; build it
# for the host platform only and package it next to the CLI archives.
if [ "$mode" != cli ]; then
hostos=$(go env GOOS)
hostarch=$(go env GOARCH)
bname="asagao-browser_${filever}_${hostos}_${hostarch}"
bext=""
[ "$hostos" = windows ] && bext=".exe"
stage=$(mktemp -d)
echo "build asagao with browser ($hostos/$hostarch)"
CGO_ENABLED=1 go build -trimpath \
	-tags 'novulkan browser asagao_js' \
	-ldflags "-s -w -X main.version=$version" \
	-o "$stage/asagao$bext" ./cmd/asagao
cp README.md README-ja.md LICENSE "$stage/"
if [ "$hostos" = windows ]; then
	pack_zip "$stage" "$dist/$bname.zip"
else
	tar -C "$stage" -czf "$dist/$bname.tar.gz" .
fi
rm -rf "$stage"
fi

cd "$dist"
# In cli/browser mode only one archive kind may exist; skip unmatched globs.
: >checksums.txt
for f in *.tar.gz *.zip; do
	[ -e "$f" ] || continue
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$f" >>checksums.txt
	else
		shasum -a 256 "$f" >>checksums.txt
	fi
done
echo "done: $dist"
