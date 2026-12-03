# FAQ: 綺麗な表を作りたいときは？

[English version](faq-tables.md)

読みやすい表の要点は、罫線、セルの余白、見出し行の網掛けです。

```html
<style>
  table { width: 100%; }
  th, td { border-bottom: 0.5pt solid #999; padding: 4pt 6pt; }
  th { background-color: #eef; text-align: left; }
  td.num { text-align: right; }
</style>
<table>
  <thead><tr><th>Item</th><th class="num">Price</th></tr></thead>
  <tbody>
    <tr><td>Apples</td><td class="num">120</td></tr>
    <tr><td>Oranges</td><td class="num">98</td></tr>
  </tbody>
</table>
```

## 罫線: border-collapse はありません

各セルが自分の罫線を描きます。`border-collapse` と
`border-spacing` は未対応のため、全セルに `border` を付けると
セル間の線が二重に見えます。確実なのは上の書き方です。セルには
下罫だけを付ける（罫線ノートのような見た目）、あるいは `table`
自体の外枠＋内側は下罫だけ、にします。

## 見出し行は自動で繰り返されます

表がページをまたぐとき、最初の `<thead>` の行が続きの各ページに
繰り返されます。不要な場合は `-repeat-thead=false`（Go では
`Options.NoRepeatThead`）で止められます。なお `<tfoot>` の行は
ソースの順序どおりに配置され、末尾へは移動しません。

## セルの結合

`colspan` と `rowspan` は HTML どおりに使えます。

```html
<td colspan="2">Total</td>
<td rowspan="3">Ships together</td>
```

`rowspan` でつながった行は、表が分割されるときに1つのブロック
として保たれます。セルへの `height` は行の高さの*最小値*として
働きます。

## 幅と縞模様

- `table` への `width` が表全体の幅を決め、最初の行のセルへの
  `width` が列幅の目安になります。
- 行を縞模様にするには、`tbody > tr:nth-child(even) { background: #f5f5f5 }` のように指定します。

関連: [対応リファレンス](reference-ja.md) の5〜7章。
