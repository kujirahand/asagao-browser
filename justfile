# asagao タスクランナー（https://github.com/casey/just）

exe := if os_family() == "windows" { ".exe" } else { "" }

# 引数なしでレシピ一覧を表示
default:
    @just --list

# テスト（ブラウザ本体は browser タグで切り離してあるので、GUI の依存なしで回る）
test:
    go test ./...

# ビューアのテストを競合検出付きで実行（GUI の開発用ライブラリと cgo が必要、Issue #1003）
test-race:
    go test -race -tags 'novulkan browser asagao_js' ./internal/viewer

# html5lib-tests の網羅テスト（通常の test / check には含まれない。ベースライン更新は UPDATE_BASELINE=1）
test-html5lib:
    go test -tags html5lib ./internal/html5libtest/

# WPT testharness サブセット（DOM Traversal パイロット、Issue #858。通常の test / check には含まれない。ベースライン更新は UPDATE_BASELINE=1）
test-wpt:
    go test -tags 'wpt asagao_js' -timeout 60m ./internal/wpttest/

# フォントの実ダウンロード検証（ネットワークを使う任意テスト、Issue #340）
test-fontnet:
    go test -tags fontnet ./internal/fontfetch/

# 隔離中のテスト（Issue #555 のデッドロック、Issue #562 のヒープ依存テストが安定確認できるまで通常の test / check には含まれない）
test-quarantine:
    go test -tags quarantine -run TestTheadBackgroundEmbeddedOnce ./tests/
    go test -tags 'asagao_js quarantine' -run TestCallbackJobMemoryDeltaInterruptsOwnGrowthRealHeap ./internal/scripting/

# Chrome とのレイアウト比較（Frozen DOM ジオメトリ差分、docs/dev-layout-comparison.md）。
# 対象は URL でもローカル HTML ファイルでもよい。Chrome が必要（CHROME_BIN で指定可）。
# プロキシが要るサイトは ASAGAO_PROXY=http://127.0.0.1:8888 のように渡す。
# 出力は out/frozen-diff/<対象名>/ か、outdir を指定すればそこへ。
frozen-diff target outdir='':
    sh scripts/layout-diff/frozen_diff.sh "{{target}}" "{{outdir}}"

# asagao（ブラウザ版）と gao（コマンドライン専用版）の両方をビルド
build: build-asagao build-gao

# アサガオブラウザ本体（asagao コマンド）を全部入り（JavaScript・WebSocket 有効）でビルド
build-asagao:
    mkdir -p bin
    # asagao コマンド（browser / render / lint 等を 1 本に統合）
    go build -tags 'novulkan browser asagao_js asagao_websocket' -o bin/asagao{{exe}} ./cmd/asagao

# コマンドライン専用版（gao コマンド、browser タグなし、JavaScript・WebSocket 有効）をビルド
build-gao:
    mkdir -p bin
    go build -tags 'asagao_js asagao_websocket' -o bin/gao{{exe}} ./cmd/asagao

# WebSocket 有効ビルドの従来のタスク名
build_websocket: build

# アプリとして使える形にビルド（Issue #405）: macOS は bin/Asagao.app、Linux は bin/asagao ＋アイコンと desktop ファイル、Windows はアイコン埋め込み済みの bin/asagao.exe（例: just build-app v0.1.0）
build-app version='dev':
    #!/usr/bin/env sh
    set -eu
    mkdir -p bin
    go build -tags 'novulkan browser asagao_js asagao_websocket' -o bin/ ./cmd/asagao
    case "$(go env GOOS)" in
    darwin)
        sh scripts/make-app-bundle.sh bin/asagao assets/icon/asagao.icns {{version}} bin/Asagao.app
        echo "built bin/Asagao.app"
        ;;
    linux)
        cp assets/icon/asagao.png assets/linux/asagao.desktop bin/
        echo "built bin/asagao (with asagao.png / asagao.desktop)"
        ;;
    windows)
        echo "built bin/asagao.exe (icon embedded)"
        ;;
    *)
        echo "built bin/asagao"
        ;;
    esac

# アサガオブラウザ本体を JavaScript なしでビルド
build_nojs:
    mkdir -p bin
    go build -tags 'novulkan browser' -o bin/ ./cmd/asagao

# ブラウザ本体の vet（通常の check ではタグの外にあるため、GUI のプラットフォームライブラリがある環境で別途確認する）
vet-browser:
    go vet -tags 'novulkan browser' ./internal/viewer ./cmd/asagao

# go vet
vet:
    go vet ./...

# gofmt で整形
fmt:
    gofmt -w .

# jswani がタグなしビルドの依存に入っておらず、coder/websocket がタグなし・JavaScript のみのビルドに入っていないことを確認
check-deps:
    sh scripts/check-no-jswani.sh
    sh scripts/check-no-websocket.sh

# WebSocket 有効ビルドのテスト（asagao_js + asagao_websocket）
test-websocket:
    go test -tags 'asagao_js asagao_websocket' ./internal/scripting ./internal/cli/cdpcmd

# CDP の Playwright / Puppeteer 実クライアント E2E（Issue #707）。Node と testdata の依存（npm ci）が必要
test-cdp-e2e:
    #!/usr/bin/env sh
    set -eu
    (cd internal/cli/cdpcmd/testdata && npm ci)
    go test -tags 'asagao_js asagao_websocket' ./internal/cli/cdpcmd/ -run '^(TestNodeCDPE2E|TestNodeCDPFormE2E)$' -count=1 -v

# vet + test + 依存確認をまとめて実行
check: vet test check-deps

# Issue #434 の検証: DejaVu Sans のみ（日本語フォントなし）の Docker 環境で、英語ページが "no usable font found" にならず表示できることを確認（Docker が無ければ Podman で代替。追加で URL を1つ渡すとそのページも描画確認する）
docker-test url='':
    #!/usr/bin/env sh
    set -eu
    if command -v docker >/dev/null 2>&1; then
        engine=docker
    elif command -v podman >/dev/null 2>&1; then
        engine=podman
    else
        echo "docker-test: docker (または podman) が見つかりません。インストールしてから再実行してください" >&2
        exit 127
    fi
    "$engine" build -f testdata/Dockerfile -t asagao-browser:docker-test .
    if [ -n "{{url}}" ]; then
        "$engine" run --rm asagao-browser:docker-test sh scripts/docker-test.sh "{{url}}"
    else
        "$engine" run --rm asagao-browser:docker-test
    fi

# IPAex フォントを fonts/ に取得（既にあれば何もしない）
# ダウンロード元: https://moji.or.jp/wp-content/ipafont/IPAexfont/IPAexfont00401.zip
fonts:
    #!/usr/bin/env sh
    set -eu
    if [ -f fonts/ipaexg.ttf ] && [ -f fonts/ipaexm.ttf ]; then
        echo "fonts/: IPAex フォントは取得済みです"
    else
        mkdir -p fonts
        tmp=$(mktemp -d)
        trap 'rm -rf "$tmp"' EXIT
        curl -fsSL -o "$tmp/ipaexfont.zip" https://moji.or.jp/wp-content/ipafont/IPAexfont/IPAexfont00401.zip
        # -j: zip 内のフォルダ階層を潰して fonts/ 直下に展開
        # unzip のワイルドカードの * は / にもマッチするので、階層の有無を問わず取り出せる
        unzip -o -j "$tmp/ipaexfont.zip" '*ipaexg.ttf' '*ipaexm.ttf' '*IPA_Font_License_Agreement_v1.0.txt' '*Readme_IPAexfont00401.txt' -d fonts
    fi

# 各 OS 向けのリリース用バイナリを dist/ に生成（例: just release-binaries v0.1.0）
release-binaries version='dev':
    sh scripts/build-release.sh {{version}}

# Windows でブラウザ版をネイティブビルド（CGO 環境が必要）して、指定バージョンの GitHub Release へアップロード（例: just release-windows v0.0.1）
release-windows version:
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts/release-windows.ps1 {{version}}

# ネイティブ CLI バイナリを bin/ に生成
make: fonts build
    echo "ok."

# 実行
run: build-asagao
    bin/asagao{{exe}} browser

# 生成物 out/ と dist/ を削除
clean:
    rm -rf bin out dist
