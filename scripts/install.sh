#!/bin/sh
# Install the latest (or a given) asagao release for Linux / macOS.
# This installs the browser build (the asagao_* archives): the binary
# includes the Gio browser and JavaScript, so `asagao browser` works.
#
#   curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- v0.1.0
#
# Uninstall (Issue #798): remove what this script installed. Settings,
# cookies, bookmarks and caches are kept unless --purge is also given.
#
#   curl -fsSL .../install.sh | sh -s -- --uninstall
#   curl -fsSL .../install.sh | sh -s -- --uninstall --purge
#
# Environment:
#   ASAGAO_VERSION      version tag to install (default: latest)
#   ASAGAO_INSTALL_DIR  install directory (default: $HOME/.local/bin)
#   ASAGAO_APP_DIR      where Asagao.app goes on macOS (default: ~/Applications)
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

mode=install
purge=0
version_arg=""
for arg in "$@"; do
	case "$arg" in
	--uninstall) mode=uninstall ;;
	--purge) purge=1 ;;
	-*) err "unknown option: $arg" ;;
	*) version_arg="$arg" ;;
	esac
done
if [ "$purge" = 1 ] && [ "$mode" != uninstall ]; then
	err "--purge can only be used together with --uninstall"
fi

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) err "unsupported OS: $(uname -s) (Windows users should use install.ps1)" ;;
esac

# The install directory; the uninstaller looks in the same place.
dir="${ASAGAO_INSTALL_DIR:-${HTML2PDF_INSTALL_DIR:-$HOME/.local/bin}}"

# remove_file PATH: delete a file (or symlink) if it exists and say so.
# Anything else at PATH, such as a directory, is left alone.
remove_file() {
	if [ -L "$1" ] || [ -f "$1" ]; then
		rm -f "$1" || err "cannot remove $1"
		echo "install.sh: removed $1"
		removed=1
	elif [ -e "$1" ]; then
		echo "install.sh: $1 is not a file, so it was left alone" >&2
	fi
}

# remove_dir PATH: delete a directory tree if it exists and say so.
remove_dir() {
	if [ -L "$1" ]; then
		rm -f "$1" || err "cannot remove $1"
		echo "install.sh: removed $1"
		removed=1
	elif [ -d "$1" ]; then
		rm -rf "$1" || err "cannot remove $1"
		echo "install.sh: removed $1"
		removed=1
	fi
}

# xdg_dir VAR DEFAULT: the XDG base directory Go's os.UserConfigDir /
# os.UserCacheDir would use (an unset or relative value means DEFAULT).
xdg_dir() {
	case "$1" in
	/*) printf '%s' "$1" ;;
	*) printf '%s' "$2" ;;
	esac
}

# uninstall removes what an install put down (the binary — on macOS a
# symlink into Asagao.app (Issue #852) — Asagao.app itself on macOS,
# the desktop entry and icon on Linux). The browser's own data
# (config.toml, cookies, bookmarks, localStorage, the HTTP and font
# caches) lives under per-user "asagao-browser" directories; those are
# listed and kept, and removed only with --purge.
uninstall() {
	[ -n "${HOME:-}" ] || err "HOME is not set"
	removed=0
	remove_file "$dir/asagao"
	if [ "$os" = darwin ]; then
		remove_dir "${ASAGAO_APP_DIR:-$HOME/Applications}/Asagao.app"
	else
		datahome="${XDG_DATA_HOME:-$HOME/.local/share}"
		remove_file "$datahome/applications/asagao.desktop"
		remove_file "$datahome/icons/hicolor/512x512/apps/asagao.png"
	fi
	if [ "$removed" = 0 ]; then
		echo "install.sh: asagao was not found in $dir (nothing to remove)"
	fi

	# config.toml is always under ~/.config (appconfig.Path); cookies,
	# bookmarks and localStorage follow os.UserConfigDir, the caches
	# follow os.UserCacheDir.
	if [ "$os" = darwin ]; then
		confighome="$HOME/Library/Application Support"
		cachehome="$HOME/Library/Caches"
	else
		confighome=$(xdg_dir "${XDG_CONFIG_HOME:-}" "$HOME/.config")
		cachehome=$(xdg_dir "${XDG_CACHE_HOME:-}" "$HOME/.cache")
	fi
	kept=0
	seen=""
	for d in "$HOME/.config/asagao-browser" "$confighome/asagao-browser" "$cachehome/asagao-browser"; do
		case "$seen" in
		*"|$d|"*) continue ;;
		esac
		seen="$seen|$d|"
		[ -e "$d" ] || continue
		if [ "$purge" = 1 ]; then
			remove_dir "$d"
		else
			echo "install.sh: kept your settings and data in $d"
			kept=1
		fi
	done
	if [ "$kept" = 1 ]; then
		echo "install.sh: to remove them too, run the uninstall again with --purge"
	fi

	other=$(command -v asagao 2>/dev/null || true)
	if [ -n "$other" ] && [ "$other" != "$dir/asagao" ]; then
		echo "install.sh: another asagao is still on your PATH at $other (not installed by this script, so it was left alone)"
	fi
	echo "install.sh: uninstall finished"
}

if [ "$mode" = uninstall ]; then
	uninstall
	exit 0
fi

have tar || err "tar is required"

version="${version_arg:-${ASAGAO_VERSION:-${HTML2PDF_VERSION:-latest}}}"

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
archive="asagao_${filetag}_${os}_${arch}.tar.gz"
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

mkdir -p "$dir" || err "cannot create $dir"

# On macOS the archive's only executable is the one inside Asagao.app
# (Issue #852), so install the app first and point $dir/asagao at it
# with a symlink below. Unlike the old best-effort extra, a failed app
# install is fatal here: there is no other binary to fall back on.
appdir=""
if [ "$os" = darwin ] && [ -d "$tmp/extract/Asagao.app" ]; then
	appdir="${ASAGAO_APP_DIR:-$HOME/Applications}"
	# Copy to a temporary bundle first, verify it holds an executable
	# binary, and swap it in via a backup of the previous app, so a
	# failed copy or swap keeps the previously installed app usable
	# (the CLI symlink points into the app, so losing it would break
	# both the app and the command).
	newapp="$appdir/.Asagao.app.new.$$"
	oldapp="$appdir/.Asagao.app.old.$$"
	installed=0
	if mkdir -p "$appdir" && rm -rf "$newapp" "$oldapp" &&
		cp -R "$tmp/extract/Asagao.app" "$newapp" &&
		[ -f "$newapp/Contents/MacOS/asagao" ] &&
		[ -x "$newapp/Contents/MacOS/asagao" ]; then
		if [ ! -e "$appdir/Asagao.app" ] && [ ! -L "$appdir/Asagao.app" ]; then
			mv "$newapp" "$appdir/Asagao.app" && installed=1
		elif mv "$appdir/Asagao.app" "$oldapp" &&
			mv "$newapp" "$appdir/Asagao.app"; then
			rm -rf "$oldapp"
			installed=1
		elif [ -e "$oldapp" ] || [ -L "$oldapp" ]; then
			# The swap failed partway: put the previous app back.
			if [ ! -e "$appdir/Asagao.app" ] && [ ! -L "$appdir/Asagao.app" ]; then
				mv "$oldapp" "$appdir/Asagao.app" || true
			fi
		fi
	fi
	if [ "$installed" = 1 ]; then
		xattr -dr com.apple.quarantine "$appdir/Asagao.app" >/dev/null 2>&1 || true
		echo "install.sh: installed Asagao.app to $appdir"
	else
		rm -rf "$newapp" "$oldapp" 2>/dev/null || true
		err "could not install Asagao.app to $appdir"
	fi
	# The symlink target must be absolute: a relative ASAGAO_APP_DIR
	# would otherwise be resolved from $dir, not from here. CDPATH is
	# cleared and -P used so the resolution cannot be diverted or
	# printed into the captured path.
	appdir=$(CDPATH= cd -P "$appdir" && pwd -P) || err "cannot resolve $appdir"
fi

if [ -n "$appdir" ]; then
	target="$appdir/Asagao.app/Contents/MacOS/asagao"
	[ -f "$target" ] || err "Asagao.app does not contain Contents/MacOS/asagao"
	dir_abs=$(CDPATH= cd -P "$dir" && pwd -P) || err "cannot resolve $dir"
	if [ "$dir_abs/asagao" = "$target" ]; then
		# The install directory is the app's own MacOS directory, so
		# $dir/asagao already is the app binary; replacing it with a
		# symlink would delete the binary and leave a self-loop.
		echo "install.sh: $dir/asagao is the app binary itself, so no symlink is needed"
	else
		if [ -d "$dir/asagao" ] && [ ! -L "$dir/asagao" ]; then
			err "$dir/asagao is a directory, so the symlink cannot be placed there"
		fi
		# Build the link next to its destination and rename it into
		# place, so a failed link creation keeps the previous
		# $dir/asagao (a regular file or an older symlink) intact.
		tmplink="$dir/.asagao.link.$$"
		rm -f "$tmplink" || err "cannot replace $tmplink"
		ln -s "$target" "$tmplink" || err "cannot link $dir/asagao to $target"
		if [ -L "$dir/asagao" ] && [ -d "$dir/asagao" ]; then
			# A symlink to a directory: some mv implementations
			# would move the new link inside it instead of
			# replacing it, so remove just the link first.
			rm -f "$dir/asagao" || err "cannot replace $dir/asagao"
		fi
		mv -f "$tmplink" "$dir/asagao" || {
			rm -f "$tmplink" 2>/dev/null || true
			err "cannot link $dir/asagao to $target"
		}
		echo "install.sh: linked $dir/asagao -> $target"
	fi
else
	# Linux, and macOS archives from before Asagao.app existed: copy
	# the plain binary at the archive root.
	for bin in asagao; do
		src="$tmp/extract/$bin"
		if [ ! -f "$src" ]; then
			src=$(find "$tmp/extract" -type f -name "$bin" -not -path "*.app/*" | head -n 1)
		fi
		[ -n "$src" ] && [ -f "$src" ] || err "$bin not found in $archive"
		if [ -d "$dir/$bin" ] && [ ! -L "$dir/$bin" ]; then
			err "$dir/$bin is a directory, so the binary cannot be placed there"
		fi
		# Never copy through an existing symlink (e.g. one left by a
		# newer macOS install, pointing into Asagao.app): that would
		# overwrite the link target instead of replacing the link.
		rm -f "$dir/$bin" || err "cannot replace $dir/$bin"
		cp "$src" "$dir/$bin" || err "cannot write $dir/$bin"
		chmod +x "$dir/$bin"
		if [ "$os" = darwin ]; then
			xattr -d com.apple.quarantine "$dir/$bin" >/dev/null 2>&1 || true
		fi
	done
fi
# App-like extras from the browser archive (Issue #405) on Linux:
# install the icon and the desktop entry under ~/.local/share.
if [ "$os" = linux ] && [ -f "$tmp/extract/asagao.desktop" ] && [ -f "$tmp/extract/asagao.png" ]; then
	datahome="${XDG_DATA_HOME:-$HOME/.local/share}"
	icondir="$datahome/icons/hicolor/512x512/apps"
	appentrydir="$datahome/applications"
	# The Exec line quotes the binary path (Desktop Entry spec), so an
	# install directory with spaces still launches. awk replaces the
	# line wholesale, which keeps sed metacharacters in the path
	# (such as & or |) from corrupting the entry.
	escaped_dir=$(printf '%s' "$dir" | sed 's/\\/\\\\/g; s/"/\\"/g; s/\$/\\$/g; s/`/\\`/g')
	execline="Exec=\"$escaped_dir/asagao\" %u"
	if mkdir -p "$icondir" "$appentrydir" &&
		cp "$tmp/extract/asagao.png" "$icondir/asagao.png" &&
		EXEC_LINE="$execline" awk 'BEGIN { e = ENVIRON["EXEC_LINE"] } /^Exec=/ { print e; next } { print }' \
			"$tmp/extract/asagao.desktop" >"$appentrydir/asagao.desktop"; then
		echo "install.sh: installed the desktop entry to $appentrydir"
	fi
fi

echo "install.sh: installed asagao to $dir"
"$dir/asagao" version 2>/dev/null || echo "install.sh: installed $tag"

case ":$PATH:" in
*":$dir:"*) ;;
*) echo "install.sh: $dir is not in your PATH. Add it with: export PATH=\"$dir:\$PATH\"" ;;
esac
