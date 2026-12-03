#!/bin/sh
# Install Debian build dependencies system-wide and Go/just for the current user.
set -eu

repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
go_version=$(awk '$1 == "go" { print $2; exit }' "$repo_dir/go.mod")
just_version=1.59.0

# Use the userland architecture: a 64-bit Pi kernel may run a 32-bit OS.
arch=$(dpkg --print-architecture)
case $arch in
    amd64) go_arch=amd64; just_arch=x86_64 ;;
    arm64) go_arch=arm64; just_arch=aarch64 ;;
    *) echo "Unsupported Debian architecture: $arch (a 64-bit OS is required)" >&2; exit 1 ;;
esac
[ -n "$go_version" ] || { echo "Cannot determine Go version from go.mod" >&2; exit 1; }

if [ "$(id -u)" -eq 0 ]; then
    echo "Run this script as your normal user; it uses sudo for apt." >&2
    exit 1
fi

# Check before installing packages or replacing anything in ~/.local/bin.
bin_dir=${HOME}/.local/bin
for name in go gofmt just; do
    if [ -e "$bin_dir/$name" ] && [ ! -L "$bin_dir/$name" ]; then
        echo "Refusing to replace existing file: $bin_dir/$name" >&2
        exit 1
    fi
done

sudo apt-get update
sudo apt-get install -y --no-install-recommends \
    ca-certificates curl git build-essential pkg-config unzip python3 \
    libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev \
    libwayland-dev libegl-dev libgles-dev libxcursor-dev \
    libffi-dev libvulkan-dev fonts-noto-cjk fonts-dejavu-core fonts-liberation

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM
mkdir -p "$bin_dir" "$HOME/.local/opt"

go_archive="go${go_version}.linux-${go_arch}.tar.gz"
go_url="https://go.dev/dl/$go_archive"
curl -fsSL --retry 3 -o "$tmp_dir/$go_archive" "$go_url"
curl -fsSL --retry 3 -o "$tmp_dir/go-releases.json" "https://go.dev/dl/?mode=json&include=all"
go_expected=$(python3 -c 'import json, sys
releases = json.load(open(sys.argv[1], encoding="utf-8"))
print(next((f["sha256"] for r in releases for f in r.get("files", []) if f["filename"] == sys.argv[2]), ""))' "$tmp_dir/go-releases.json" "$go_archive")
go_actual=$(sha256sum "$tmp_dir/$go_archive" | awk '{print $1}')
[ -n "$go_expected" ] && [ "$go_expected" = "$go_actual" ] || { echo "Go checksum mismatch" >&2; exit 1; }

go_dir="$HOME/.local/opt/go-$go_version-$arch"
if [ ! -x "$go_dir/bin/go" ]; then
    if [ -e "$go_dir" ]; then
        echo "Incomplete Go installation exists at $go_dir; remove it before retrying." >&2
        exit 1
    fi
    tar -xzf "$tmp_dir/$go_archive" -C "$tmp_dir"
    mv "$tmp_dir/go" "$go_dir"
fi

just_archive="just-$just_version-$just_arch-unknown-linux-musl.tar.gz"
just_url="https://github.com/casey/just/releases/download/$just_version"
curl -fsSL --retry 3 -o "$tmp_dir/$just_archive" "$just_url/$just_archive"
curl -fsSL --retry 3 -o "$tmp_dir/SHA256SUMS" "$just_url/SHA256SUMS"
just_expected=$(awk -v f="$just_archive" '$2 == f { print $1; exit }' "$tmp_dir/SHA256SUMS")
just_actual=$(sha256sum "$tmp_dir/$just_archive" | awk '{print $1}')
[ -n "$just_expected" ] && [ "$just_expected" = "$just_actual" ] || { echo "just checksum mismatch" >&2; exit 1; }
just_dir="$HOME/.local/opt/just-$just_version-$arch"
mkdir -p "$just_dir"
tar -xzf "$tmp_dir/$just_archive" -C "$just_dir" just
ln -sfn "$go_dir/bin/go" "$bin_dir/go"
ln -sfn "$go_dir/bin/gofmt" "$bin_dir/gofmt"
ln -sfn "$just_dir/just" "$bin_dir/just"

printf '\nInstalled Go %s and just %s in %s.\n' "$go_version" "$just_version" "$bin_dir"
printf 'Add this directory to PATH if needed: export PATH="$HOME/.local/bin:$PATH"\n'
printf 'Then run: just check\n'
