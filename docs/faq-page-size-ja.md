# FAQ: 用紙サイズと向きを設定するときは？

[English version](faq-page-size.md)

## CLI で指定する

```sh
asagao render -format pdf -page-size B5 in.html            # 名前で指定
asagao render -format pdf -page-width 100 -page-height 148 in.html   # ミリメートル
asagao render -format pdf -page-size A5 -landscape in.html # 幅と高さを入れ替え
```

使える名前は `A4`、`A5`、`A3`、`A6`、`B4`、`B5`、`B6`（JIS）、
`Letter`、`Legal`、`Tabloid`、`Executive` です。未知の名前は
`unknown page size` で失敗します。`-page-width` / `-page-height`
はミリメートル単位で、`-page-size` の対応する辺を上書きします。

## CSS で指定する

```css
@page { size: A5; }
@page { size: 210mm 297mm; }
@page { size: A4 landscape; }
```

読まれるのは名前のない `@page` 規則だけです。ページセレクタ
（`:left`、`:first` など）とマージンボックス（`@top-center`
など）は読み飛ばされます。

## Go から指定する

```go
opts := html2pdf.Options{PageSize: "B5", Landscape: true}
```

## 優先順位

明示した CLI フラグや `Options` が `@page` に勝ち、`@page` が
既定（A4・縦向き）に勝ちます。CLI は「ユーザーが `-page-size` を
渡した」ことと既定値を区別するため、`@page { size: A5 }` のある
文書は、自分で `-page-size` を渡さない限り本当に A5 で出力され
ます。

名刺やチケットなど、名前のない寸法は `-page-width` /
`-page-height`（または `Options.PageWidth` / `PageHeight`）が
手軽です。

関連: [対応リファレンス](reference-ja.md) の8章と11章。
