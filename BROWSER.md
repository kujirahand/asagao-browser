# asagao-browser 実験メモ

html2pdf-go のレイアウトエンジンを描画核にした自作ブラウザの実験リポジトリです。
プラットフォーム層には Gio（gioui.org）を採用しました（2026-12-02 決定）。

## 構成について

Go の internal パッケージ規則のため、ブラウザ側のコードは html2pdf-go と
同一モジュール内に置く必要があります。そのためこのリポジトリは
html2pdf-go を土台（フォーク形）にし、その上にブラウザ実験コードを
追加する構成にしています。エンジン側の更新は upstream として
kujirahand/html2pdf-go を取り込む想定です。

将来 html2pdf-go 側にレイアウト結果の公開 API ができれば、
このリポジトリは UI だけの小さな構成に分離できます。

## ブラウザ実験コード

| パス | 内容 |
|---|---|
| `internal/giobackend/` | layout.Page の Item 列を Gio のベクター描画（op.CallOp）に翻訳するバックエンド。テキストはフォントのアウトラインを clip.Path 化して描く |
| `cmd/gio-viewer/` | 実験用ビューア。ページ表示・ホイールスクロール・リンククリック（外部は clicked.log に記録、文書内 #id はジャンプ） |
| `sample/sample.html` | テスト用ページ（リンク・角丸・画像入り、データはすべて架空） |

## 実行方法

```
go build -tags novulkan -o gio-viewer ./cmd/gio-viewer
./gio-viewer sample/sample.html
```

## 現状（2026-12-02）

- ベクター描画での表示：確認済み（文字・角丸・画像・表・下線リンク）
- 外部リンクのクリック検出：確認済み
- 文書内リンクのスクロールジャンプ：確認済み（#sec2 へ移動、#top で先頭へ復帰）
- 日本語入力（IME）：Gio の Editor で変換・確定まで別途確認済み

## 見つけた課題

- `<hr>` がレイアウト結果に一切現れない（html2pdf-go エンジン側の未対応。
  Gio バックエンドの問題ではない）。罫線が要る場合は当面 div の border 等で代替。
