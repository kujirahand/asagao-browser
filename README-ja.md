![asagao-browser](docs/logo-800.png)

# asagao-browser - Go言語で書かれたミニブラウザ

[English README](README.md)

`asagao`は、Go言語で書かれたミニブラウザです。画面で使うブラウザ **`asagao`** と、AI エージェントやスクリプトから使うヘッドレス版 **`gao`** の2つのコマンドがあります。

pure Goだから、Chromium も WebView も使いません。JSエンジンには[sobek](https://github.com/grafana/sobek)を採用しています。ただし、asagaoがすべてのHTML/CSS/JSをサポートしているわけではありません。

## asagao と gao

| コマンド | 用途 | 内容 |
|---|---|---|
| `asagao` | 人が画面で使う | GUI ブラウザ。ヘッドレスのサブコマンドも含みます |
| `gao` | AI エージェント・スクリプト・サーバー・CI で使う | ヘッドレス専用。ウィンドウを開かず、GUI ライブラリも不要です（`render` / `query` / `lint` / `run` / `serve` / `cdp`） |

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
- **スクリプト**: `gao run script.js` で、[Selenium 風の API](docs/driver-ja.md) を持つ JavaScript から操作できます。Node.js は不要です。

## 軽さ

- 配布アーカイブは `gao` が約 10MB です。
- 最近のレイアウト高速化で、GitHub のリポジトリページ（保存した静的 HTML）の描画は 9.9 秒から 1.2 秒になりました。

測定条件と Chrome との比較は [ベンチマーク](docs/benchmark-ja.md) を参照してください。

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
- [ドライバ API（gao run）](docs/driver-ja.md) / [Selenium WebDriver](docs/selenium-webdriver-ja.md) / [CDP](docs/cdp-ja.md)
- [Markdown 変換](docs/markdown-ja.md)
- [Go ライブラリ](docs/library-ja.md)
- [対応する HTML・CSS](docs/reference-ja.md) / [未対応の機能](docs/unsupported-ja.md)
- [Docker](docs/docker-ja.md) / [ビルド方法](docs/build-ja.md)
- [FAQ](docs/faq-ja.md)
- [設計](docs/architecture-ja.md) / [開発](docs/development-ja.md)
- [ベンチマーク結果](docs/benchmark-ja.md)

## ライセンス

MIT
