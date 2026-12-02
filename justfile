# html2pdf-go タスクランナー（https://github.com/casey/just）

# 引数なしでレシピ一覧を表示
default:
    @just --list

# テスト（ブラウザ本体は browser タグで切り離してあるので、GUI の依存なしで回る）
test:
    go test ./...

# アサガオブラウザ本体を全部入り（JavaScript 有効）でビルド
build:
    mkdir -p bin
    # HTML→PDF変換エンジン
    go build -o bin/html2pdf ./cmd/html2pdf
    # ブラウザ
    go build -tags 'novulkan browser asagao_js' -o bin/asagao-browser ./cmd/gio-viewer
    # ヘッドレス描画コマンド（GUI なし、JavaScript 有効）
    go build -tags asagao_js -o bin/asagao-render ./cmd/asagao-render
    # 互換性 linter（JavaScript は実行しないのでタグなし）
    go build -o bin/asagao-lint ./cmd/asagao-lint

# アサガオブラウザ本体を JavaScript なしでビルド
build_nojs:
    go build -tags 'novulkan browser' -o asagao-browser ./cmd/gio-viewer

# ブラウザ本体の vet（通常の check ではタグの外にあるため、GUI のプラットフォームライブラリがある環境で別途確認する）
vet-browser:
    go vet -tags 'novulkan browser' ./cmd/gio-viewer

# go vet
vet:
    go vet ./...

# gofmt で整形
fmt:
    gofmt -w .

# goja がタグなしビルドの依存に入っていないことを確認
check-deps:
    sh scripts/check-no-goja.sh

# vet + test + 依存確認をまとめて実行
check: vet test check-deps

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

# ネイティブ CLI バイナリを bin/ に生成
make: fonts build
    echo "ok."

# 生成物 out/ と dist/ を削除
clean:
    rm -rf out dist
