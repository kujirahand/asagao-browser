# Go ライブラリとしての使い方

[English](library.md)

## 1. はじめに

```sh
go get github.com/kujirahand/asagao-browser
```

モジュール名は `asagao-browser` ですが、ルートパッケージの名前は `html2pdf` です。

```go
package main

import (
	"bytes"
	"log"
	"os"

	html2pdf "github.com/kujirahand/asagao-browser"
)

func main() {
	var buf bytes.Buffer
	src := []byte("<h1>Hello</h1><p>こんにちは</p>")
	if err := html2pdf.Convert(src, &buf, &html2pdf.Options{PageSize: "A4"}); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("out.pdf", buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
```

どの変換関数でも `Options` は `nil` でかまいません（既定値で変換します）。`Options` の全フィールドは [reference-ja.md](reference-ja.md) を参照してください。動く最小例はリポジトリの `examples/basic/` にもあります。

## 2. HTML の変換

`html2pdf.Convert` は HTML のバイト列を受け取り、PDF を `io.Writer` に書き出します。ファイル同士の変換には `html2pdf.ConvertFile(htmlPath, pdfPath, opts)` があります。変換が成功したときだけ出力ファイルを書き、`BaseDir` の既定値は HTML ファイルのあるフォルダになります（呼び出し元の `Options` は変更しません）。

```go
// HTML ファイルから PDF ファイルへ
err := html2pdf.ConvertFile("input.html", "out.pdf", nil)
```

PDF の代わりに PNG 画像が欲しいときは `html2pdf.ConvertPNG(src, opts, scale)` を使います。ページごとの PNG を返します。各ページは 72dpi のポイントサイズの `scale` 倍で描画されます（0 以下なら 2、つまり 144dpi）。`html2pdf.ConvertSVG(src, opts)` も同様に、ページごとの SVG 文書を返します。文字は `<text>` 要素で書きます。

## 3. Markdown の変換

`ConvertMarkdown` は [goldmark](https://github.com/yuin/goldmark) で Markdown を HTML にし、同じエンジンに渡します（Markdown → HTML → PDF）。`ConvertMarkdownPNG(src, opts, scale)` はその PNG 版で、ページごとの PNG を返します。

```go
// Markdown のバイト列から PDF のバイト列へ
err := html2pdf.ConvertMarkdown(src, &buf, &html2pdf.Options{PageSize: "A4", MarkdownCSS: "h1 { color: #205090; }"})

// Markdown ファイルから PDF ファイルへ（BaseDir の既定値は Markdown ファイルのあるフォルダ）
err = html2pdf.ConvertMarkdownFile("input.md", "out.pdf", nil)

// 既定のスタイルシートを埋め込んだ HTML 文書だけを得る
htmlDoc, err := html2pdf.MarkdownToHTML(src)
```

`Options.MarkdownCSS` は既定のスタイルシート（`DefaultMarkdownCSS`）の後ろに追加されます。画像の相対パスは Markdown ファイルのあるフォルダを基準に解決されます。`Options.Title` が空で文書自体にタイトルがなければ、最初の見出しが PDF のタイトルとして使われます。対応する Markdown と制限は [markdown-ja.md](markdown-ja.md) を参照してください。

## 4. 知っておきたいオプション

- `BaseDir` と `AllowExternalFiles`: 既定では、文書が読めるファイル（画像・スタイルシート・フレーム文書）は `BaseDir` の内側にあるものだけです。フォルダの外を指す絶対パスや `..`、`//host/share` のようなネットワークパスは拒否されます。**メモリ上の文書を変換する `Convert` などでは、`BaseDir` が空だとローカルファイルを一切読めません。** `ConvertFile` と `ConvertMarkdownFile` は、既定で変換元ファイルのあるフォルダが `BaseDir` になります。信頼できる文書では、`Options.AllowExternalFiles` でこの制限を解除できます。
- `Scale`: 内容の縮小・拡大率です（0 以下なら 1.0）。wkhtmltopdf の zoom / smart shrinking や Chrome の printToPDF の `scale` に相当する調整機能で、実寸ではわずかに次のページへ溢れる文書を収めたいときに使います。
- ページまわり: `PageSize`（`"A4"`、`"A5"`、`"B5"`、`"Letter"` など。空なら文書の `@page`、それも無ければ A4）で足りなければ `PageWidth` / `PageHeight`（ポイント）と `Landscape` で指定できます。余白は `Margin` と辺ごとの `MarginTop` / `MarginRight` / `MarginBottom` / `MarginLeft`、余白帯へのヘッダー・フッターは `Header` / `Footer`（1 行テンプレート）で指定します。表の見出し行を次ページへ繰り返したくないときは `NoRepeatThead` を使います。
- メタデータ: `Title` / `Author` / `Subject` は HTML 側のメタデータを上書きします。見出ししおりが不要なら `NoBookmarks` を指定します。
- フォント: `FontDirs` に挙げたフォルダだけをフォント探索に使います（空なら OS の標準フォルダ）。特定のフォントファイルを使いたいときは `FontFile`（通常）/ `FontFileBold`（太字）/ `FontFileItalic` / `FontFileBoldItalic` を指定します。実際に使われたフォントは `OnFontUse` コールバックで `FontUse`（`Family` / `Bold` / `Italic` / `Path`）として、フェイスごとに重複なく受け取れます。

## 5. 警告を受け取る

対応していない CSS プロパティや値、読み込めなかった画像などは、既定では黙って無視されます。`Options.OnWarning` を設定すると、変換の最後（エラー時も含む）に、集計済みの `Warning`（`Kind` / `Key` / `Message` / `Count`）を呼び出し元の goroutine で受け取れます。`Kind` の値は `WarningKindCSSProperty`、`WarningKindCSSValue`、`WarningKindImageDecode` などの定数と比べられます。

```go
opts := &html2pdf.Options{
	OnWarning: func(w html2pdf.Warning) {
		log.Println(w.String()) // 例: "warning: ... (3 times)"
	},
}
err := html2pdf.Convert(src, &buf, opts)
```
