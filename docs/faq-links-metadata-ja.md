# FAQ: リンク・しおり・文書情報を付けたいときは？

[English version](faq-links-metadata.md)

## クリックできるリンク

通常のアンカーがそのまま PDF のリンクになります。追加の作業は
要りません。

```html
<a href="https://example.com/docs">Documentation</a>
<a href="#details">Jump to details</a>
...
<h2 id="details">Details</h2>
```

外部 URL はリーダーのブラウザで開き、`#フラグメント` は同じ文書
内のその `id` を持つ要素へジャンプします。埋め込まれたフレーム
文書の中の `id` も対象です。リンクは PNG 出力にも（見える文字
として）描かれます。もちろん PNG にリンク注釈はありません。

## しおり（PDF のアウトライン）

見出し `h1`–`h6` が、レベルで入れ子になった PDF のしおりツリー
に自動でなります。止める場合は `-bookmarks=false`（または
`Options.NoBookmarks`）です。

## タイトル・著者などの文書情報

PDF の文書情報は文書自体から埋められ、フラグがそれを上書き
します。

```sh
asagao render -format pdf -title "Monthly Report" -author "A. Example" \
  -subject "Sales" in.html
```

- タイトル: `<title>` 要素、なければ `-title` / `Options.Title`。
  明示したフラグが `<title>` に勝ちます。
- `-author` / `-subject` は `Options.Author` / `Options.Subject`
  に対応し、ライブラリには `Options.Keywords` もあります。
- Producer 文字列は自動で設定されます。作成日時は埋め込まれない
  ため、同じ入力を2回変換すると同じバイト列になります。

関連: [対応リファレンス](reference-ja.md) の5章と11章。
