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

`asagao_js` タグを付けると、JavaScript（goja エンジン）入りのビューアになります。

コマンド`asagao browser`を実行するには `browser` タグ付きのビルドが必要です。タグなしの
ビルド（たとえば素のチェックアウトでの `go build ./cmd/asagao`）でも
`render` と `lint` は使え、`asagao browser` はブラウザモードがこの
ビルドに含まれていないと表示します。

なお、`just build` でも一緒にビルドされます。JavaScript の実行には `asagao_js`タグが必要です。タグなしでも動きますが、HTML そのままの状態で描画します
（標準エラーに `JS: disabled`、有効なら `JS: enabled` と出ます）。`-nojs`を付けると、JavaScript 入りのビルドでもスクリプトを実行せず、落ち着くまでの待ちもしません。`-js`（既定）はその反対です。
