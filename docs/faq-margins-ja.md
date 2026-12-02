# FAQ: ページの余白を設定したいときは？

[English version](faq-margins.md)

既定の余白は **0** です。余白を指定しないと、内容は用紙の端まで
描かれます。

## CLI で指定する

単位はポイントです（72 pt = 1 インチ、約 25.4 mm）。

```sh
asagao render -format pdf -margin 36 in.html                 # 四辺すべて
asagao render -format pdf -margin 36 -margin-left 72 in.html # 左だけ広く
```

`-margin-top`、`-margin-right`、`-margin-bottom`、`-margin-left`
は、それぞれの辺だけ `-margin` を上書きします。

## CSS で指定する

```css
@page { margin: 20mm; }
@page { margin: 20mm 15mm; margin-left: 25mm; }
```

名前のない `@page` 規則の `margin` ショートハンドと四辺の
ロングハンドが読まれます。パーセントは無視されます。

## Go から指定する

```go
opts := html2pdf.Options{Margin: 36, MarginLeft: 72}
```

`Options.MarginTop` / `MarginRight` / `MarginBottom` /
`MarginLeft` が、CLI と同じように辺ごとに `Options.Margin` を
上書きします。

## 優先順位と 0 の意味

明示した CLI / `Options` が `@page` に勝ち、`@page` が既定の 0 に
勝ちます。値 0 は「未指定」を意味し、より優先順位の低い値を
上書きしません。つまり `-margin 36` のときに1辺だけ 0 へ戻す
ことはできず、`-margin 0` では `@page` の余白も消えません。
ヘッダー・フッターを置く場所は、上下の余白で確保してください
（ヘッダー・フッターの FAQ を参照）。

関連: [対応リファレンス](reference-ja.md) の8章と11章。
