# FAQ

[English version](faq.md)

「＊＊したい」という目的から引ける逆引きの回答集です。各ページが、
html2pdf-go でそれを実現する最短の方法を示します。対応している
HTML・CSS・オプションの全一覧は
[対応リファレンス](reference-ja.md) を参照してください。

## レイアウトとページ

- [ページを改行したいときは？](faq-page-breaks-ja.md) — 新しいページ
  から始める、ボックスを分割しない、見出しを本文と離さない。
- [用紙サイズと向きを設定するときは？](faq-page-size-ja.md) — A4、
  A5、B5、Letter、任意のサイズ、横向き。
- [ページの余白を設定したいときは？](faq-margins-ja.md) — 全辺一括、
  辺ごとの指定、CSS の `@page`。
- [ページ番号やヘッダー・フッターを付けたいときは？](faq-header-footer-ja.md)
  — `-header` / `-footer` のテンプレートとプレースホルダ。

## コンテンツ

- [綺麗な表を作りたいときは？](faq-tables-ja.md) — 罫線、セルの
  余白、見出し行の網掛け、見出しの繰り返し、`rowspan` / `colspan`。
- [フォントを指定するには？](faq-fonts-ja.md) — インストール済み
  フォント、`-font-dirs`、フォントファイルの固定、太字と斜体。
- [画像の大きさや配置を決めたいときは？](faq-images-ja.md) —
  `width` / `height`、縦横比、背景画像。
- [リンク・しおり・文書情報を付けたいときは？](faq-links-metadata-ja.md)
  — クリックできるリンク、見出しのしおり、タイトルと著者。

## ツールの使い方

- [まとめて変換したい、標準入出力を使いたい、PNG で出したいときは？](faq-cli-ja.md)
  — 一括変換、パイプ、Markdown 入力、PNG 出力。
- [User-Agent を変更するには？](faq-user-agent-ja.md)
  — config.toml の `[browser] user_agent` 設定と
  `ASAGAO_USER_AGENT` 環境変数。
- [ダウンロードの仕組みと保存先は？](faq-downloads-ja.md)
  — config.toml の `[browser] download_dir` 設定と
  `ASAGAO_DOWNLOAD_DIR` 環境変数。
- [計測・広告系スクリプトの読み込みを止められますか？](faq-script-blocking-ja.md)
  — config.toml の `[browser] block_tracking_scripts` と
  `blocked_script_domains` 設定（任意有効化）。
- [プロキシサーバーを使うには？](faq-proxy-ja.md)
  — config.toml の `[proxy] url` 設定と
  `ASAGAO_PROXY` 環境変数。
- [ページから localhost のサーバーへ fetch できません。なぜ？](faq-private-network-ja.md)
  — Private Network Access ガード（Issue #251）と
  config.toml の `[security] allow_private_network` 設定。
- [CSS が効かない、文字が豆腐になるときは？](faq-troubleshooting-ja.md)
  — `-warn` で無視された指定を確認し、`-verbose` でフォントの
  解決を見る。
