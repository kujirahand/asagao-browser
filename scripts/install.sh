#!/bin/sh
# Install the latest (or a given) asagao release for Linux / macOS.
# This installs the browser build (asagao-browser_* archives): the binary
# includes the Gio browser and JavaScript, so `asagao browser` works.
#
#   curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- v0.1.0
#
# Environment:
#   ASAGAO_VERSION      version tag to install (default: latest)
#   ASAGAO_INSTALL_DIR  install directory (default: $HOME/.local/bin)
# The old HTML2PDF_VERSION / HTML2PDF_INSTALL_DIR names are still
# accepted as a fallback when the ASAGAO_* ones are not set.
set -eu

REPO="kujirahand/asagao-browser"

err() {
	echo "install.sh: $*" >&2
	exit 1
}

have() {
	command -v "$1" >/dev/null 2>&1
}

# fetch URL [OUTPUT]: write to OUTPUT, or to stdout when OUTPUT is omitted.
fetch() {
	if have curl; then
		if [ $# -ge 2 ]; then
			curl -fsSL -o "$2" "$1"
		else
			curl -fsSL "$1"
		fi
	elif have wget; then
		if [ $# -ge 2 ]; then
			wget -q -O "$2" "$1"
		else
			wget -q -O - "$1"
		fi
	else
		err "curl or wget is required"
	fi
}

have tar || err "tar is required"

version="${1:-${ASAGAO_VERSION:-${HTML2PDF_VERSION:-latest}}}"

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) err "unsupported OS: $(uname -s) (Windows users should use install.ps1)" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) err "unsupported architecture: $(uname -m)" ;;
esac

if [ "$version" = "latest" ]; then
	tag=$(fetch "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null |
		grep '"tag_name"' | head -n 1 |
		sed 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/') || tag=""
	if [ -z "$tag" ]; then
		# The API is rate-limited for unauthenticated callers; fall back to
		# the /releases/latest redirect, which has no such quota.
		url=""
		if have curl; then
			url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" 2>/dev/null) || url=""
		elif have wget; then
			# wget shows the redirect target in its response headers when
			# it is told not to follow redirects.
			headers=$(wget -S --max-redirect=0 -O /dev/null "https://github.com/$REPO/releases/latest" 2>&1 || true)
			url=$(printf '%s\n' "$headers" | grep -i '^[[:space:]]*Location:' | tail -n 1 | tr -d '\r' | awk '{ print $2 }')
		fi
		tag="${url##*/tag/}"
		[ "$tag" = "$url" ] && tag=""
	fi
	[ -n "$tag" ] || err "could not determine the latest release tag"
else
	tag="$version"
fi

# A tag may contain '/' (e.g. release/v1.0.0); build-release.sh replaces
# it with '-' in archive names, while the download URL keeps the raw tag.
filetag=$(printf '%s' "$tag" | tr '/' '-')
archive="asagao-browser_${filetag}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$tag"

tmp=$(mktemp -d) || err "failed to create a temporary directory"
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "install.sh: downloading $archive"
fetch "$base/$archive" "$tmp/$archive" || err "failed to download $base/$archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || err "failed to download $base/checksums.txt"

expected=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
[ -n "$expected" ] || err "$archive not found in checksums.txt"

if have sha256sum; then
	actual=$(sha256sum "$tmp/$archive" | awk '{ print $1 }')
elif have shasum; then
	actual=$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')
else
	err "sha256sum or shasum is required"
fi

if [ "$expected" != "$actual" ]; then
	err "checksum mismatch for $archive (expected $expected, got $actual); nothing was installed"
fi
echo "install.sh: checksum OK"

mkdir -p "$tmp/extract"
tar -xzf "$tmp/$archive" -C "$tmp/extract" || err "failed to extract $archive"

dir="${ASAGAO_INSTALL_DIR:-${HTML2PDF_INSTALL_DIR:-$HOME/.local/bin}}"
mkdir -p "$dir" || err "cannot create $dir"

for bin in asagao; do
	src=$(find "$tmp/extract" -type f -name "$bin" | head -n 1)
	[ -n "$src" ] || err "$bin not found in $archive"
	cp "$src" "$dir/$bin" || err "cannot write $dir/$bin"
	chmod +x "$dir/$bin"
	if [ "$os" = darwin ]; then
		xattr -d com.apple.quarantine "$dir/$bin" >/dev/null 2>&1 || true
	fi
done

echo "install.sh: installed asagao to $dir"
"$dir/asagao" version 2>/dev/null || echo "install.sh: installed $tag"

case ":$PATH:" in
*":$dir:"*) ;;
*) echo "install.sh: $dir is not in your PATH. Add it with: export PATH=\"$dir:\$PATH\"" ;;
esac
