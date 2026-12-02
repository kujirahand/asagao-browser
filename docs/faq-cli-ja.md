# FAQ: まとめて変換したい、標準入出力を使いたい、PNG で出したいときは？

[English version](faq-cli.md)

## 複数ファイルを一度に

```sh
asagao render -format pdf a.html b.html c.html -o outdir/
```

各入力が独立に変換されます。入力が複数のとき `-o` は既存の
ディレクトリでなければならず、各出力は入力の名前に `.pdf`
（または `.png`）の拡張子を付けたものになります。失敗した
ファイルは報告され、残りは変換を続けます。同じ出力へ書く2つの
入力や、入力そのものと重なる出力パスは、変換を始める前に
拒否されるため、一括変換が自分のソースを上書きすることは
ありません。

## パイプ

`-` が標準入力 / 標準出力を表します。

```sh
cat in.html | asagao render -format pdf - -o - > out.pdf
asagao render -format pdf in.html -o - | lp -
```

標準入力がパイプされているときは、入力を省略すると標準入力が
読まれます。ちょっとした断片なら、ファイルなしでも変換できます。

```sh
asagao render -format pdf -e '<h1>Hello</h1>' -o hello.pdf
```

## PDF ではなく PNG で

```sh
asagao render -paged -o page.png in.html        # 拡張子で形式が決まる
asagao render -paged -format png in.html
```

`-paged` なしの PNG と SVG は、ビューアと同じ 1 枚の連続したページとして
描かれます（`asagao render in.html` は `in.png` を書き出します）。ページ
分割で出力するには `-paged` が必要です。`-paged` を付けると、
PNG はページごとに1ファイル（`page-1.png`、`page-2.png`、…）を
`-png-scale` の解像度（既定は 2 = 144 dpi）で書きます。複数
ページの PNG は標準出力へは出せません。ヘッダー、フッター、
背景、表は PDF と同じに描かれます。複数入力を一度に変換する
とき、ある入力のページファイルが別の入力の出力を上書きしうる
場合は（例: `a.html` と `a-1.html` の組み合わせ）、何も書き
出さずにエラーで終了します。

## Markdown

`asagao render` は、拡張子で Markdown と判定した入力に同じフラグが使え、
加えて既定の Markdown CSS の上に自分のスタイルシートを重ねる `-css file`
も使えます。

```sh
asagao render -css style.css README.md -o README.pdf
```

関連: [チュートリアル](tutorial-ja.md) と
[対応リファレンス](reference-ja.md) の11章。
