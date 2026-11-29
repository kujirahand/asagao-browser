# FAQ: ページを改行したいときは？

[English version](faq-page-breaks.md)

## ここで新しいページを始めたい

`<page-break>` 要素を使うか、新しいページの先頭になるブロックに
CSS の `page-break-before: always` を指定します。

```html
<page-break></page-break>
<h2>第2章</h2>
```

```css
h2 { page-break-before: always; }
```

`break-before: page` も別名として使えます。`left` と `right` は
`always` と同じ動作です（左・右ページの選択はしません）。文書の
先頭ブロックでの改ページでは、空白の1ページ目は作られません。

要素の*後ろ*で改ページしたい場合は `page-break-after: always` を
使います（`<page-break>` 要素はまさにこれです）。

## ボックスを1ページに収めたい

```css
figure, .card { page-break-inside: avoid; }
```

ボックスが1ページには収まるが現在のページの残りには収まらない
とき、ボックス全体が次のページへ移ります。1ページより高い
ボックスはその場で分割されるため、無限ループや空白ページには
なりません。

## 見出しを直後の本文と離したくない

見出し `h1`–`h6` は最初からそうなっています。組み込みの
スタイルシートで `page-break-after: avoid` と
`page-break-inside: avoid` が付いています。見出しが連続する
場合も、直後の最初のブロックと一緒に移動します。

見出しのこの規則を解除したり、自分のブロックに適用したりする
には:

```css
h2 { page-break-after: auto; }        /* 見出しの規則を解除 */
.toc-title { page-break-after: avoid; }
```

## 注意

- 改ページのプロパティは、表のセルの内側、インライン要素、表の
  行では無視されます。
- `page-break-before: avoid` はブロック同士をくっつけるものでは
  なく、強制改ページを取り消すだけです。
- `widows` / `orphans` は未対応です。

関連: [対応リファレンス](reference-ja.md) の7・8章。
