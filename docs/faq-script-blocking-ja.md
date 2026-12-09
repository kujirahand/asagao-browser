# FAQ: 計測・広告系スクリプトの読み込みを止められますか？

[English](faq-script-blocking.md)

はい、自分で有効にすれば止められます。アサガオは、計測・広告系として知られたドメインのブロックリストに載っているホストへの `<script src>` の取得を省略できます。ブロックは**既定ではオフ**で、設定がなければ全てのスクリプトがこれまでどおり取得されます。

止めるのはスクリプトの取得だけです。画像やスタイルシートなどの他のリソースは、リストに載っているドメインからでも常に取得されます。ページが実行時に挿入するスクリプトは対象外で、リストが効くのはページの HTML に書かれたスクリプトだけです。

## 有効にする

ブラウザの設定ファイルに `block_tracking_scripts` を書きます。ファイルは OS ごとの個人データフォルダにあります。Windows は `%APPDATA%\asagao-browser\config.toml`、macOS と Linux は `~/.config/asagao-browser/config.toml` です。

```toml
[browser]
block_tracking_scripts = true
```

これで組み込みリストが有効になります: google-analytics.com、googletagmanager.com、doubleclick.net、googlesyndication.com、facebook.net、analytics.twitter.com、scorecardresearch.com、hotjar.com、clarity.ms、amazon-adsystem.com、bat.bing.com。ホストがリストのドメインと完全一致するか、そのサブドメインのときに一致します。リストは意図的に小さく、汎用 CDN やホスティングのドメインは含みません（ページのライブラリ配信にも使われるためです）。

設定ファイルを編集したらブラウザを再起動してください。

## 自分のドメインを追加する

追加のドメインは `blocked_script_domains` に書きます。1件でも書けば、`block_tracking_scripts` がなくてもそのドメインについてはブロックが有効になります。

```toml
[browser]
blocked_script_domains = ["tracker.example.com"]
```

項目はホスト名だけを書き、一致規則（完全一致またはサブドメイン）は組み込みリストと同じです。

## 止められたスクリプトはどうなるか

ファイルは取得されません。要素は元の `src` のままページに残り、ダウンロードに失敗したスクリプトと全く同じ扱いになります。そのため、そのスクリプトに依存するページは動きが変わることがあります（有効化のトレードオフです）。`-verbose` では止めたスクリプトが1件ずつログに出て、止めた URL の一覧は読み込んだ文書にも保持され、ツールから確認できます。
