#!/bin/sh
# goja がタグなしビルドの依存に入っていないことを確認する。
set -eu

cd "$(dirname "$0")/.."

deps=$(go list -deps ./...)
if printf '%s\n' "$deps" | grep -i goja; then
    echo "check-no-goja: goja がタグなしビルドの依存に含まれています" >&2
    exit 1
fi
echo "check-no-goja: OK"
