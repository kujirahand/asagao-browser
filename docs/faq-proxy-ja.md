# FAQ: プロキシサーバーを使うには？

[English version](faq-proxy.md)

プロキシが必須のネットワーク（社内・学校など）や、別のネット
ワーク出口からページの見え方を確認したい場合は、ブラウザの
設定ファイルでプロキシを指定できます。ファイルの場所は OS ごと
の個人用データフォルダで、Windows では
`%APPDATA%\asagao-browser\config.toml`、macOS と Linux では
`~/.config/asagao-browser/config.toml` です。

```toml
[proxy]
url = "http://proxy.example.com:8080"
```

環境変数 `ASAGAO_PROXY` はファイルより優先されます:

```sh
ASAGAO_PROXY="http://proxy.example.com:8080" asagao https://example.com/
```

値のルール:

- スキームは `http`、`https`、`socks5`、`socks5h` のいずれかで、
  ホストが必要です。スキームのない `"proxy.example.com:8080"`
  はエラーになります。
- プロキシ認証は URL に書けます:
  `http://user:password@proxy.example.com:8080`。パスワードが
  ログやエラーメッセージに出ることはありません。
- 直接つなぎたいホストは `no_proxy` に、カンマ区切りの通常の
  `NO_PROXY` 記法で書けます。ファイルに `no_proxy` がなければ
  環境変数 `NO_PROXY` / `no_proxy` が使われ、定義があれば
  （空文字でも）そちらが優先されます。

```toml
[proxy]
url = "http://proxy.example.com:8080"
no_proxy = "localhost, 192.168.0.0/16"
```

この設定はページとサブリソースの取得、スクリプトからの要求
（`fetch` / `XMLHttpRequest`、EventSource、WebSocket）に適用
されます。ファイルを編集したらブラウザを再起動してください。
ビューアとコマンドラインツール（`render`、`query`、`run`、
`serve`、`lint`）は同じクライアントを共有するため、すべてに
効きます。

何も設定しない場合は従来どおり直接接続し、標準の環境変数
`HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` も今までどおり効き
ます。明示した設定が不正な場合は、標準エラーに報告して直接
接続で動作します。
