# ビルドの方法

## ビルドして動かす方法

必要なもの:

- Go（バージョンは `go.mod` を参照）
- Linux では、Gio が必要とする X11 / Wayland の開発ライブラリ
- 日本語のページを読む場合は日本語フォント（エンジンはシステムのフォントを使います）
- Gioを含んだビルドを行うには`CGO`環境が必要です

```sh
go build -tags 'novulkan browser' -o asagao ./cmd/asagao
```

これで単一の `asagao` コマンドができます。サブコマンドは
`asagao browser`（ビューアのウィンドウ）、`asagao render`（ヘッドレス
描画と PDF 変換）、`asagao lint`（互換性チェック）、`asagao query`
（CSS セレクタに一致する要素を JSON で抽出）の4つです。

`novulkan` タグを付けると Vulkan ヘッダーなしでビルドでき、代わりに OpenGL で描画します。`browser` タグは GUI 本体の印です。
既定のビルドからは外してあるので、通常の `go test ./...` はGUI のプラットフォームライブラリなしで実行できます。

`asagao_js` タグを付けると、JavaScript（jswani エンジン）入りのビューアになります。

コマンド`asagao browser`を実行するには `browser` タグ付きのビルドが必要です。タグなしの
ビルド（たとえば素のチェックアウトでの `go build ./cmd/asagao`）でも
`render` と `lint` は使え、`asagao browser` はブラウザモードがこの
ビルドに含まれていないと表示します。

なお、`just build` では `bin/asagao` と `bin/gao` の両方（JavaScript・WebSocket 有効）をビルドします（個別に作る場合は `just build-asagao` / `just build-gao`）。JavaScript の実行には `asagao_js`タグが必要です。タグなしでも動きますが、HTML そのままの状態で描画します
（標準エラーに `JS: disabled`、有効なら `JS: enabled` と出ます）。`-nojs`を付けると、JavaScript 入りのビルドでもスクリプトを実行せず、落ち着くまでの待ちもしません。`-js`（既定）はその反対です。

## リリースのパッケージング：アイコンとアプリバンドル

`scripts/build-release.sh` はブラウザ版をアプリらしくパッケージします。

- Windows：アイコンは実行ファイルに埋め込まれます。リソースは
  `cmd/asagao` の `.syso` ファイルで、`assets/icon/asagao.ico` から
  `rsrc` ツールで生成したものです
  （`rsrc -ico assets/icon/asagao.ico -o cmd/asagao/resource_windows_amd64.syso -arch amd64`、
  arm64 用は同じコマンドで `-arch arm64`）。アイコンを変えたら
  再生成してください。
- macOS：アーカイブに入る実行ファイルは `Asagao.app` だけです
  （ほかに README と LICENSE が入ります）。
  `scripts/make-app-bundle.sh` が組み立てます（バイナリ、
  `assets/icon/asagao.icns`、生成する `Info.plist`）。
  `scripts/install.sh` は `~/Applications` へ配置し、
  `~/.local/bin/asagao` を `Asagao.app/Contents/MacOS/asagao` への
  シンボリックリンクとして作ります。
- Linux：アーカイブには `assets/icon/asagao.png` と
  `assets/linux/asagao.desktop` が入ります。`scripts/install.sh` は
  それらを `~/.local/share` の下へ配置します（アイコンは
  `icons/hicolor/512x512/apps`、エントリは `applications` で、
  `Exec` はインストール先のバイナリを指します）。

アイコンのデザインの原稿は `assets/icon/asagao.svg` です。
`scripts/make-icons.py`（Pillow）が同じデザインを描き直して
PNG・ICO・ICNS の各ファイルを書き出します。

リリース一式ではなく手元でアプリの形にビルドしたいときは
`just build-app`（バージョン指定も可：`just build-app v0.1.0`）が
同じアプリらしい形で `bin/` へ出力します。macOS では
`bin/Asagao.app`、Linux では `bin/asagao` とアイコン・desktop
ファイル、Windows ではアイコン埋め込み済みの `bin/asagao.exe`
になります。

### Linux amd64: x86-64 ベースライン

Linux amd64 のブラウザバイナリは、すべての x86-64 CPU で動く
（`x86-64` ベースライン）ようにビルドします。CGO バイナリの ELF の
「x86 ISA needed」注記は、ビルド環境のツールチェインのスタートアップ
オブジェクトに付けられた ISA レベルを引き継ぎます。そのため
x86-64-v3 向けにビルドされたディストリビューションのバリアント
（amd64v3 バリアントが既定の Ubuntu 26.04 クラウドイメージ等）で
ビルドすると、バイナリが x86-64-v3 必須とマークされ、古い CPU では
glibc ローダが起動を拒否します（Issue #433）。これを防ぐため、
リリースワークフローでは Linux amd64 のブラウザを Ubuntu 24.04 で
ビルドし、`scripts/build-release.sh` が C オブジェクトを
`-march=x86-64` でコンパイルし（Go 側は `GOAMD64=v1` に固定）、出来上がったバイナリの ISA needed が
ベースラインを超えていたら `scripts/check-isa-level.sh` が
リリースビルドを失敗させます。

## Docker で DejaVu のみの環境を検証する（Issue #434）

リポジトリのルートにある `Dockerfile` は実用イメージで、フォントを
同梱して `gao render` を実行します（[Docker ガイド](docker-ja.md)
参照）。検証用イメージは `testdata/Dockerfile` に移動し、
`just docker-test` は `-f testdata/Dockerfile` を付けてビルドします。
これは、フォントが DejaVu
ファミリー（`fonts-dejavu-core`）だけで日本語フォントが一切ない
Linux イメージをビルドし、ヘッドレス版コマンドをあらかじめ
ビルドしておきます。イメージを実行すると
`scripts/docker-test.sh` が走り、英語ページが
`no usable font found` にならずに描画できること、日本語ページが
エラーではなく欠落グリフ（豆腐）の警告付きで描画できること、
DejaVu が `~/.local/share/fonts` にだけある場合でも描画できる
ことを確認します。

```sh
just docker-test
# 以下と等価です:
docker build -f testdata/Dockerfile -t asagao-browser:docker-test .
docker run --rm asagao-browser:docker-test
```

Docker が入っていない場合は代わりに Podman を使います。追加で
URL を1つ渡すと（`just docker-test https://example.com/`）その
ページの描画も確認しますが、ネットワーク接続が必要です。引数なし
の既定の実行はローカルのテストページだけで完結し、オフラインで
動作します。
