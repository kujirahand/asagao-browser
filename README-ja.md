![asagao-browser](docs/logo-800.png)

# アサガオ — Goだけで実装した配布20MB以下のミニブラウザ

[English README](README.md)

**Chromium も WebView も使わない、Pure Go のブラウザエンジン。閲覧・
スクリーンショット・PDF 出力・スクレイピングが、gzip で 20MB以下の
ひとつのバイナリでできます。**

`asagao` は独自の描画エンジンで HTML・Markdown・SVG を表示します。
画面で使うブラウザ **`asagao`** と、AI エージェントやスクリプトから使う
ヘッドレス版 **`gao`** の 2 つのコマンドがあります。
JavaScript は Pure Go 製の JSエンジン [jswani](https://github.com/kujirahand/jswani-go)
で動きます（sobek をフォークし、本プロジェクト向けに別リポジトリで
開発しています）。配布サイズは gzip で 20MB以下、Chromium の
ダウンロードは 170MB以上です。

![asagao でページを開いたところ](docs/asagao-preview.png)

## クイックスタート

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh

# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex

# Go言語がインストールしてあるなら(但しコマンドラインのみ)
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest

# アプリでページを開く
asagao browser https://example.com

# ウィンドウを開かずに PNG に書き出す
asagao render https://example.com -o out.png
```

インストール方法の詳細は、下の「インストールの方法」をご覧ください。

## asagao と gao

| コマンド | 用途 | 内容 |
|---|---|---|
| `asagao` | 人が画面で使う | GUI ブラウザ。ヘッドレスのサブコマンドも含みます |
| `gao` | AI エージェント・スクリプト・サーバー・CI で使う | ヘッドレス専用。ウィンドウを開かず、GUI ライブラリも不要です（`render` / `query` / `lint` / `run` / `serve` / `cdp` / `mcp`） |

## 何に使えるか

- **ブラウザとして** — アプリ版にはタブ・ブックマーク・履歴つき。
macOS / Linux / Windows で動きます。
- **ページの書き出しに** — `asagao render` は JS 実行後のページを
PNG / PDF / SVG / テキスト / DOM / JSON / Markdown / `structured`
で書き出せます。
- **スクレイピングと自動化に** — `asagao query` は CSSセレクタで要素
を座標つきで抽出。WebDriver サーバー（`gao serve`、`gao` は
コマンドライン専用ビルドの名前）と CDP の主要な一部に対応し、
基本的な Puppeteer / Playwright スクリプトから操作できます
（対応範囲はドキュメント参照）。スクリプトや AIエージェントから
「ページが実際にどう見えるか」を確認できます。
- **互換チェックに** — `asagao lint` は、文法が正しいかだけでなく、
asagao で正しく表示できるかも判定します。
- **日本語ページもそのまま** — 適切な日本語フォントが無い環境では、
ブラウザ版がフォールバック用フォントを自動でダウンロードできます
（ネット接続が必要）。日本語ページも文字化けせずに表示できます。

## gao: HTML/Markdown/SVG を、読める形・見える形に変換

```text
入力: HTML / CSS / JavaScript / SVG / Markdown （ファイル または URL）
         ↓  gao render
出力: HTML / Markdown / PNG / SVG / JSON / PDF
```

- **AI が Web ページを Markdown で読めます。** スクリプトを実行した後の本文だけを取り出せます。
- **HTML や Markdown を PNG / PDF にできます。** ページの見た目の確認や、帳票の出力に使えます。

```sh
gao render -format markdown -o - https://example.com/   # 本文を Markdown で読む
gao render -o shot.png https://example.com/             # スクリーンショット
gao render -o report.pdf report.md                      # Markdown を PDF に
gao render -format structured -o - page.html            # title・OpenGraph・JSON-LD などを JSON で
gao query 'h1' page.html                                # CSS セレクタで要素を JSON 抽出
gao lint page.html                                      # 正しく表示できない点を検査
```

`-format dom` はスクリプト実行後の HTML、`-format json` は描画アイテムの一覧です。なお PDF 出力では JavaScript を実行しません。

## ヘッドレスブラウザとして自動操作する

`gao` は、ブラウザの自動操作の標準的な仕組みに対応しています（いずれも一部の機能のみ）。

- **WebDriver**: `gao serve` を起動すると、[Selenium クライアントから操作](docs/selenium-webdriver-ja.md)できます。
- **Chrome DevTools Protocol (CDP)**: `gao cdp` を起動すると、[CDP クライアントから操作](docs/cdp-ja.md)できます（ページ遷移・JavaScript 評価・DOM 検索・スクリーンショット）。
- **Model Context Protocol (MCP)**: `gao mcp` を起動すると、[AI エージェントから stdio 経由で操作](docs/mcp-ja.md)できます（ページ遷移・クリック・入力・座標付き CSS 検索・Markdown/テキスト抽出・PNG/SVG スクリーンショット）。
- **スクリプト**: `gao run script.js` で、[Selenium 風の API](docs/driver-ja.md) を持つ JavaScript から操作できます。Node.js は不要です。

## 数字で見る asagao

- 配布アーカイブは `gao` が約 **10MB** です（GUI ブラウザ版は gzip で **20MB 以下**）。
- [html5lib-tests](https://github.com/html5lib/html5lib-tests)：
ツリー構築テストの **94.5%**、トークナイザテストの **86.1%** に合格。
- 凍結した GitHub ページのレイアウト処理時間が **29.5秒→0.20秒** に
短縮（[#658](https://github.com/kujirahand/asagao-browser/issues/658) /
[#676](https://github.com/kujirahand/asagao-browser/pull/676)）。
ページ全体の読み込み時間ではなくレイアウト処理だけの数字で、
描画結果は変わっていません。保存した GitHub リポジトリページ全体の描画も
**9.9秒→1.2秒** になりました。

測定条件と Chrome との比較は [ベンチマーク](docs/benchmark-ja.md) を参照してください。

## できないこと（今のところ）

すべてのサイトが表示できるわけではありません。重い JavaScript に
依存するページや、サーバー側のボット対策が厳しいサイトは正しく表示
できないことがあります。詳しくは [docs/unsupported-ja.md](docs/unsupported-ja.md)
をご覧ください。この差を埋めていくことが、このプロジェクトの目標です。

## インストールの方法

ターミナル(WindowsならPowerShell、macOS/Linuxならターミナル)を起動して、下記のコマンドを実行するだけです。

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh

# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex

# Go言語がインストールしてあるなら(但しコマンドラインのみ)
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest
```

上のスクリプトでインストールされるのは `asagao` です。`gao` は [リリースページ](https://github.com/kujirahand/asagao-browser/releases/latest) の `gao_*` アーカイブを展開して使います。Markdown・structured 出力と `gao cdp` は v0.0.5 には含まれていないため、次のリリースまではソースから `go build -tags 'asagao_js asagao_websocket' -o gao ./cmd/asagao` でビルドしてください。

具体的な使い方は、[チュートリアル](docs/tutorial-ja.md)をご覧ください。

## アプリ版を『簡易ブラウザ』として使う

上のインストールではアプリ版も一緒に入るので、ターミナルなしでブラウジングできます。

- **macOS**: `~/Applications` の `Asagao.app` を、Launchpad やアプリケーションフォルダから開きます。
- **Linux**: アプリランチャーに、アイコン付きの「Asagao」が登録されます。
- **Windows**: `%LOCALAPPDATA%\Programs\asagao` の `asagao.exe`（アイコン付き）をダブルクリックします。

起動するとスタートページが開きます。あとはアドレスバーに URL を入力して、タブ・ブックマーク・履歴など、普通のブラウザと同じように使えます。

ただし注意：asagao は独自のミニエンジンでページを描画するため、閲覧できるサイトには制限があります。重い JavaScript に依存するページや、サーバー側のボット対策が厳しいサイトは、正しく表示できないことがあります。

## 現在の状態

- そこそこのHTML/CSS/JSのレンダリングが可能です。
- Markdown/SVGファイルを直接指定してグラフィカルに表示できます。
- ブラウザ各社が使う共通テストスイート「html5lib-tests」でそこそこの成績(ツリー構築は94.5%・トークナイザは86.1%・linterは76.7%)が出ています。
- フォームからGET/POSTを投稿したり、Webアプリを動かしたり。クッキーやフォームに対応。

## ブラウザの起動

```sh
asagao                                  # スタートページを開く
asagao browser sample/sample.html       # ローカルファイルを開く
asagao https://kujirahand.com/          # Webページを開く
```

## マニュアル

- [チュートリアル](docs/tutorial-ja.md)
- [コマンドガイド](docs/command-ja.md)
- [ドライバ API（gao run）](docs/driver-ja.md) / [Selenium WebDriver](docs/selenium-webdriver-ja.md) / [CDP](docs/cdp-ja.md) / [MCP](docs/mcp-ja.md)
- [Markdown 変換](docs/markdown-ja.md)
- [Go ライブラリ](docs/library-ja.md)
- [対応する HTML・CSS](docs/reference-ja.md) / [未対応の機能](docs/unsupported-ja.md)
- [Docker](docs/docker-ja.md) / [ビルド方法](docs/build-ja.md)
- [FAQ](docs/faq-ja.md)
- [設計](docs/architecture-ja.md) / [開発](docs/development-ja.md)
- [ベンチマーク結果](docs/benchmark-ja.md)

## ライセンス

MIT
