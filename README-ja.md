# asagao-browser

pure Go で書かれた小さなブラウザ。

[English README](README.md)

asagao-browser は、[html2pdf-go](https://github.com/kujirahand/html2pdf-go)
のレイアウトエンジンを土台にした実験的なブラウザです。
エンジンが HTML 文書をレイアウトし、その結果を
[Gio](https://gioui.org) でベクター描画します。
Chromium も WebView も使わず、描画に C ライブラリも使いません。
パースからピクセルまで、すべて Go です。

## 現在の状態

動くもの:

- ベクター描画: 文字はグリフのアウトラインで描くので、ウィンドウの
  大きさによらずくっきり表示されます
- マウスホイールでのスクロール
- クリックできるリンク: 外部リンクは `clicked.log` に記録され、
  ページ内 `#フラグメント` リンクは対象位置へジャンプします
- 日本語の表示。日本語入力（IME）は Gio の Editor ウィジェットで
  変換・確定まで確認済みです（アドレスバーに使う予定）

まだないもの:

- ネットワーク通信 — 開けるのはローカルの HTML ファイルだけです
- JavaScript
- フォームと、ページ内での文字入力
- 描画の対応範囲は html2pdf-go エンジンに準じます。未対応の要素や
  CSS もまだあります

## ビルド

必要なもの:

- Go（バージョンは `go.mod` を参照）
- Linux では、Gio が必要とする X11 / Wayland の開発ライブラリ
- 日本語のページを読む場合は日本語フォント（エンジンはシステムの
  フォントを使います）

```sh
go build -tags novulkan -o asagao-browser ./cmd/gio-viewer
```

`novulkan` タグを付けると Vulkan ヘッダーなしでビルドでき、
代わりに OpenGL で描画します。

## 実行

```sh
./asagao-browser sample/sample.html
```

引数にはローカルの HTML ファイルを指定します。クリックした外部リンクは、
作業ディレクトリの `clicked.log` に追記されます。

## 仕組み

- HTML/CSS のレイアウトエンジンは html2pdf-go で、このリポジトリの
  土台として含んでいます（Go の `internal` パッケージ規則のため、
  ブラウザ側のコードはエンジンと同じモジュールに置く必要があります。
  エンジンの更新は upstream から取り込みます）。将来 html2pdf-go に
  レイアウト結果の公開 API ができれば、このリポジトリは UI だけの
  小さな構成に分離できます。
- `internal/giobackend` が、レイアウト済みのページ（文字・箱・線・画像）を
  Gio の描画オペレーションに翻訳します。
- `cmd/gio-viewer` がビューア本体です。ページ表示、スクロール、
  リンククリックの処理を担当します。

## ライセンス

MIT
