# FAQ: ページ番号やヘッダー・フッターを付けたいときは？

[English version](faq-header-footer.md)

テンプレート文字列で指定します。全ページに、中央揃え・1行で
描かれます。PDF でも PNG でも同じです。

```sh
asagao render -format pdf -footer "{page} / {pages}" in.html
asagao render -format pdf -header "{title}" -footer "{page}" in.html
```

| プレースホルダ | 置き換わる内容 |
|---|---|
| `{page}` | 現在のページ番号 |
| `{pages}` | 総ページ数 |
| `{title}` | 文書タイトル（`<title>`、または `-title`） |
| `{date}` | 変換した日付 |
| `{file}` | 入力ファイル名（標準入力と `-e` では空） |

Go からは `Options.Header` と `Options.Footer` に同じ文字列を
渡します。

## 置く場所を確保する

ヘッダーとフッターは、ページの上下の余白の中に描かれます。
既定の余白 0 では用紙の端ぎりぎりに出て内容と重なることがある
ため、余白を設定してください。

```sh
asagao render -format pdf -margin 36 -margin-top 54 -margin-bottom 54 \
  -header "{title}" -footer "{page} / {pages}" in.html
```

## 注意

- テンプレートはプレーンテキストで、HTML は使えません。書式は
  固定です（中央揃え・1行・小さめのグレー文字）。
- 「最初のページだけタイトルを出したい」「章ごとに変えたい」
  場合は、通常のブロックとして HTML に書いてください。ヘッダー
  とフッターは全ページ共通が前提です。
- `@page` のマージンボックス（`@top-center` など）とは別物で、
  そちらは未対応です。

関連: [対応リファレンス](reference-ja.md) の11章。
