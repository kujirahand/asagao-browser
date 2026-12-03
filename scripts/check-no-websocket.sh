#!/bin/sh
# coder/websocket がタグなしビルドと JavaScript のみのビルドの依存に入っていないことを確認する。
set -eu

cd "$(dirname "$0")/.."

for tags in "" "asagao_js"; do
    deps=$(go list -tags "$tags" -deps ./...)
    if printf '%s\n' "$deps" | grep -i 'coder/websocket'; then
        echo "check-no-websocket: coder/websocket が依存に含まれています（tags='$tags'）" >&2
        exit 1
    fi
done
echo "check-no-websocket: OK"
