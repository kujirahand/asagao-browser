# Model Context Protocol（`gao mcp`）

[English](mcp.md)

`gao mcp` は、ヘッドレスのアサガオのタブ 1 枚を stdio（改行区切りの JSON-RPC 2.0）で操作できるローカルの [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) サーバーです（Issue #648）。`gao run` / `gao serve` / `gao cdp` と同じドライバ（`internal/driver`）と、`gao query` と同じレイアウト座標（`BoxGeometry`）を使っており、AI エージェントからページ遷移・操作・Markdown や可視テキストの取得・要素座標の抽出・PNG / SVG の描画結果の取得ができます。

```sh
gao mcp [-profile DIR] [-timeout D] [-settle D] [-allow-file]
```

| フラグ | 意味 |
|---|---|
| `-profile` | Cookie・HTTP キャッシュ・Web Storage のプロファイルディレクトリ。既定は一時ディレクトリで、終了時に削除します（`gao run` と同じ）。 |
| `-timeout` | 読み込み後にスクリプトが落ち着くのを待つ最大時間（既定 `10s`）。 |
| `-settle` | この時間だけスクリプトのジョブが走らなければ落ち着いたとみなします（既定 `300ms`）。 |
| `-allow-file` | `navigate` でローカルファイル（`file://` やファイルパス）を開くこと、および `type` で `<input type="file">` にファイルを選ぶことを許可します。既定は無効（`http://` と `https://` のみ）。 |

JavaScript を使うには `asagao_js` タグ付きのビルドが必要です（リリース版の `gao` と `asagao` には含まれます）。含まないビルドでは、ページはスクリプトを実行せずに描画され、`evaluate` はツールエラーを返します。

## トランスポートとプロトコル

- **トランスポート**: stdio（stdin / stdout で 1 行につき 1 つの JSON-RPC 2.0 オブジェクト）。診断メッセージ・警告・ローダーのログはすべて stderr へ出し、stdout には JSON-RPC のフレームだけを出力します。
- **対応プロトコルバージョン**: `2025-06-18`、`2025-03-26`、`2024-11-05`。
- **ライフサイクル**: `initialize`、`notifications/initialized`、`notifications/cancelled`、`ping`、`tools/list`、`tools/call`。
- **エラーの返し方**: プロトコルレベルのエラー（不正な JSON、未知のメソッド、未知のツール名）は JSON-RPC エラー（`-32700`、`-32600`、`-32601`、`-32602`）を返します。ツール実行の失敗（要素が見つからない、遷移失敗、JS 例外、`file://` の拒否など）は `"isError": true` のツール結果として返すため、AI エージェントが理由を読んで立て直せます。
- **終了処理**: stdin の EOF、`SIGINT`、`SIGTERM` で安全に終了し、Cookie と Web Storage を書き出して、`-profile` 未指定時は一時プロファイルを削除します。

## セキュリティ

- ローカルの stdio のみで動作し、ネットワークポートは開きません。
- 既定では `navigate` は `http://` と `https://` の URL のみを受け付け、`type` は `<input type="file">` を拒否します。プロンプトインジェクションを含む Web ページからエージェント経由でローカルファイルを読まれるのを防ぐためです。ローカルの HTML を調べたりファイルをアップロードしたいときだけ `-allow-file` を付けてください。
- 既定では Cookie・HTTP キャッシュ・Web Storage は終了時に削除される一時ディレクトリに置くため、利用者自身のブラウザプロファイルは変更しません。

## 対応ツール

| ツール | 引数 | 結果 |
|---|---|---|
| `navigate` | `url`（必須） | URL を読み込み、スクリプトが落ち着くまで待って `{url, title}` を JSON テキストで返します。 |
| `back` | — | 履歴を 1 つ戻り、`{url, title}` を返します。 |
| `forward` | — | 履歴を 1 つ進み、`{url, title}` を返します。 |
| `reload` | — | 現在のページを再読み込み（HTTP キャッシュを迂回）し、`{url, title}` を返します。 |
| `click` | `selector`（必須）、`index`（任意、既定 `0`） | 一致する要素をクリックし、クリックイベントの発火とリンク遷移・フォーム送信を実行します。`{clicked, url, title}` を返します。 |
| `type` | `selector`（必須）、`text`（必須）、`clear`（任意）、`submit`（任意）、`index`（任意、既定 `0`） | input や textarea に文字を入力します。必要に応じて入力前にクリア（`clear: true`）や Enter 送信（`submit: true`）ができます。`{typed, url, title}` を返します。 |
| `query` | `selector`（必須）、`limit`（任意） | CSS セレクタに一致する要素を検索し、`{selector, url, count, total, matches}` を JSON テキストで返します。各要素には `index`、`tag`、`id`、`class`、`attributes`、`text`、`html`、`htmlTruncated`、`line`、`path` に加え、`BoxGeometry` のレイアウト座標 `box`（ポイント単位の `{page, x, y, width, height}`）が付きます。描画されない要素では `box` を省略します。 |
| `screenshot` | `format`（既定 `"png"` または `"svg"`）、`scale`（任意、既定 `2`、最大 `8`）、`svg_text`（既定 `"text"` または `"outline"`）、`debug`（任意 bool） | `png` は MCP の画像コンテンツ（`type: "image"`、`mimeType: "image/png"`、base64 データ）を返します。`svg` は描画した SVG 文字列をテキストコンテンツで返します（`debug: true` で `data-item-index` / `data-node-path` 属性を付与）。 |
| `text` | `selector`（任意） | ページ本文（または `selector` に一致する最初の要素）の可視テキストを返します。`script`、`style`、`hidden`、`display: none`、`visibility: hidden` は除外します。 |
| `markdown` | — | ページ本文を GitHub Flavored Markdown に変換して返します（`gao render -format markdown` と同じ変換器）。CSS の非表示を反映し、表示中の DOM は書き換えません。 |
| `page_source` | — | スクリプト実行後のシリアライズ済み DOM HTML を返します。 |
| `structured` | — | ページの構造化メタデータ（title・lang・description・canonical URL・Open Graph・Twitter カード・links・JSON-LD）を JSON テキストで返します。 |
| `evaluate` | `script`（必須） | 現在のページ内で JavaScript 式または関数本体（`return` 可）を実行し、結果を JSON で返します。JavaScript 有効ビルド（`asagao_js`）が必要です。 |

## MCP クライアントからの接続設定

MCP ホスト（Claude Desktop、Claude Code、Cursor など）で `gao mcp` を起動するよう設定します。

```json
{
  "mcpServers": {
    "asagao": {
      "command": "gao",
      "args": ["mcp"]
    }
  }
}
```

セッションをまたいで Cookie やストレージを保持したい場合や、ローカルの HTML ファイルを開きたい場合は `args` にフラグを追加します。

```json
{
  "mcpServers": {
    "asagao": {
      "command": "gao",
      "args": ["mcp", "-profile", "/path/to/profile", "-allow-file"]
    }
  }
}
```

## シェルからの動作確認

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"cli","version":"0.1"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://example.com/"}}}' \
  '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"query","arguments":{"selector":"h1"}}}' \
  | gao mcp
```

## 未対応の範囲

- 複数タブ・複数ウィンドウ（`gao mcp` 1 プロセスにつきタブ 1 枚）。
- MCP の resources・prompts・subscriptions、および Streamable HTTP / SSE トランスポート（stdio の tools のみ）。
- XPath セレクタ（`query`・`click`・`type`・`text` は CSS セレクタを使用）。
- ブラウザダイアログ（`alert` / `confirm` / `prompt`）と子フレームの切り替え。
