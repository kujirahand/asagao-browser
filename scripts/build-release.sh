#!/bin/sh
# Cross-compile gao (the command-line build), build asagao (the browser
# build) for the host platform, and package them into dist/.
# Usage: scripts/build-release.sh [version] [mode]
#   version defaults to "dev"; mode is all (default), gao (alias: cli) or
#   browser. The two builds install different command names:
#     asagao_<version>_<os>_<arch>  the browser build, command `asagao`
#     gao_<version>_<os>_<arch>     the command-line build, command `gao`
#                                   (render / lint / query, with JavaScript
#                                   and WebSocket, no browser window)
#   The release workflow runs the gao mode once and the browser mode once
#   per platform on native runners, because the browser build is a CGO
#   GUI binary and cannot be cross-compiled.
#   Browser archives are packaged app-like (Issue #405): the Windows
#   binary carries an embedded icon (the .syso resources in cmd/asagao),
#   the macOS archive contains only Asagao.app as its executable
#   (Issue #852), and the Linux archive contains the icon and
#   asagao.desktop.
set -eu

version="${1:-dev}"
mode="${2:-all}"
case "$mode" in
all | gao | browser) ;;
cli) mode=gao ;;
*) echo "unknown mode: $mode (expected all, gao or browser)" >&2; exit 2 ;;
esac
# A tag may contain '/' (e.g. release/v1.0.0) and still match the
# workflow's v* trigger. Keep the original string for the embedded
# version, but never let it become a path separator in archive names.
filever=$(printf '%s' "$version" | tr '/' '-')
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

targets="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"
cmds="gao"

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
	name="gao_${filever}_${os}_${arch}"
	ext=""
	[ "$os" = windows ] && ext=".exe"

	stage=$(mktemp -d)
	for c in $cmds; do
		echo "build $c ($os/$arch)"
		# The gao build is cmd/asagao without the browser tag (so the
		# browser window is a stub), with JavaScript and WebSocket.
		# Package it under the command name gao.
		CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
			-tags 'asagao_js asagao_websocket' \
			-ldflags "-s -w -X main.version=$version" \
			-o "$stage/$c$ext" ./cmd/asagao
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
# binary, so unlike the gao build it cannot be cross-compiled here; build it
# for the host platform only and package it next to the gao archives.
if [ "$mode" != gao ]; then
hostos=$(go env GOOS)
hostarch=$(go env GOARCH)
bname="asagao_${filever}_${hostos}_${hostarch}"
bext=""
[ "$hostos" = windows ] && bext=".exe"
stage=$(mktemp -d)
echo "build asagao with browser ($hostos/$hostarch)"
# Issue #433: keep the Linux amd64 browser binary runnable on any
# x86-64 CPU. The C side of the CGO build must not be compiled for a
# higher ISA level than the baseline, whatever the host compiler's
# default is, so pin -march=x86-64 for the C objects and GOAMD64=v1
# for the Go objects (an ambient GOAMD64 from the environment or
# `go env -w` must not leak in: the gate below only sees the ELF
# note, not the instructions actually emitted). The ELF "x86 ISA
# needed" note also inherits the level marked on the toolchain's own
# startup objects, which compiler flags cannot change;
# check-isa-level.sh below gates the packaged binary on that note
# staying at the baseline.
if [ "$hostos" = linux ] && [ "$hostarch" = amd64 ]; then
	CGO_CFLAGS="${CGO_CFLAGS:-} -march=x86-64"
	GOAMD64=v1
	export CGO_CFLAGS GOAMD64
fi
CGO_ENABLED=1 go build -trimpath \
	-tags 'novulkan browser asagao_js asagao_websocket' \
	-ldflags "-s -w -X main.version=$version" \
	-o "$stage/asagao$bext" ./cmd/asagao
if [ "$hostos" = linux ] && [ "$hostarch" = amd64 ]; then
	sh scripts/check-isa-level.sh "$stage/asagao$bext"
fi
cp README.md README-ja.md LICENSE "$stage/"
# App-like packaging (Issue #405). The Windows binary needs nothing
# extra: its icon is embedded at build time from the .syso resources
# in cmd/asagao. macOS gets an Asagao.app bundle as the archive's only
# executable (Issue #852: the plain binary is removed below, so the
# archive holds only the READMEs, LICENSE and Asagao.app), and Linux
# gets the icon and a desktop entry that install.sh places under
# ~/.local/share.
case "$hostos" in
darwin)
	sh scripts/make-app-bundle.sh "$stage/asagao" assets/icon/asagao.icns "$version" "$stage/Asagao.app"
	rm -f "$stage/asagao$bext"
	;;
linux)
	cp assets/icon/asagao.png assets/linux/asagao.desktop "$stage/"
	;;
esac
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
