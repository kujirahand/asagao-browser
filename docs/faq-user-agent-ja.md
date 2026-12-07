# FAQ: User-Agent を変更するには？

[English version](faq-user-agent.md)

サイトによっては、User-Agent 文字列で何を返すか（そもそも返すか）を決めているところがあります。アサガオは既定では自前の正直な User-Agent を送ります:

```
Mozilla/5.0 (compatible; asagao-browser/0.1; +https://github.com/kujirahand/asagao-browser)
```

この値はブラウザの設定ファイルで好きな文字列に置き換えられます。設定ファイルの場所は OS ごとの個人データフォルダで、Windows では `%APPDATA%\asagao-browser\config.toml`、macOS と Linux では `~/.config/asagao-browser/config.toml` です。

```toml
[browser]
user_agent = "Mozilla/5.0 (X11; Linux x86_64) CustomBrowser/1.0"
```

環境変数 `ASAGAO_USER_AGENT` はファイルより優先されます:

```sh
ASAGAO_USER_AGENT="CustomBrowser/1.0" asagao https://example.com/
```

設定した値は、ページとサブリソースの取得、`fetch` / `XMLHttpRequest` などスクリプトが送るリクエスト、`navigator.userAgent`（`navigator.appVersion` もそこから導出されます）のすべてで一貫して使われます。ファイルを編集したらブラウザを再起動してください。ビューアとコマンドラインツール（`render`、`query`、`run`、`serve`、`lint`）がこの設定を読みます。Go ライブラリは読みません。

値のルール:

- 空の値（または設定なし）の場合は上記の既定値のままになります。
- 値は印字可能な ASCII で、最大 1024 バイト、空白だけの値は不可です。制御文字（改行を含む）や非 ASCII 文字を含む値は拒否され、問題は標準エラーに報告されて既定値が使われます。

User-Agent を変えても、制限されているサイトがすべて使えるようになるわけではありません。送信元 IP アドレスや TLS 指紋など別の手段でクライアントを判定しているサイトもあり、それらは User-Agent の設定では変えられません。

言語も同じ仕組みです。すべてのリクエストには `Accept-Language` ヘッダも付き、スクリプトからは同じ設定が `navigator.language` / `navigator.languages` として見えます。言語は [フォントの FAQ](faq-fonts-ja.md) で説明している `[locale] language` 設定で、日本語を設定した場合は `Accept-Language: ja,en-US;q=0.9,en;q=0.8` を送り、`navigator.language` は `ja` になります。設定がなければ、環境変数（`LC_ALL` / `LC_CTYPE` / `LANG`）や OS から決まり、最後は英語にフォールバックします。
