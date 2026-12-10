![asagao-browser](docs/logo-800.png)

# アサガオ — Goだけで実装した配布20MB以下のミニブラウザ

[English README](README.md)

**Chromium も WebView も使わない、Pure Go のブラウザエンジン。閲覧・
スクリーンショット・PDF 出力・スクレイピングが、gzip で 20MB以下の
ひとつのバイナリでできます。**

`asagao` は独自の描画エンジンで HTML・Markdown・SVG を表示します。
JavaScript は Pure Go 製の JSエンジン [sobek](https://github.com/grafana/sobek)
で動きます（sobek 自体は本プロジェクトの自作ではありません）。配布
サイズは gzip で 20MB以下、Chromium のダウンロードは 170MB以上です。

![asagao でページを開いたところ](docs/screenshot-wikipedia-ja.png)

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

## 数字で見る asagao

- [html5lib-tests](https://github.com/html5lib/html5lib-tests)：
ツリー構築テストの **94.5%**、トークナイザテストの **86.1%** に合格。
- 凍結した GitHub ページのレイアウト処理時間が **29.5秒→0.20秒** に
短縮（[#658](https://github.com/kujirahand/asagao-browser/issues/658) /
[#676](https://github.com/kujirahand/asagao-browser/pull/676)）。
ページ全体の読み込み時間ではなくレイアウト処理だけの数字で、
描画結果は変わっていません。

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

具体的な使い方は、[チュートリアル](https://github.com/kujirahand/asagao-browser/blob/main/docs/tutorial-ja.md)をご覧ください。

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
- Selenium WebDriverによる[自動操作](docs/selenium-webdriver-ja.md)に対応。

なお、未実装の HTML タグ・CSS プロパティ・JS オブジェクトの詳しい一覧は [docs/unsupported-ja.md](docs/unsupported-ja.md) を参照してください

## 実行

下記のようなコマンドを実行してブラウザを起動できます。

```sh
# ローカルファイル sample/sample.html を開く
./asagao browser sample/sample.html
# Webページを開く
./asagao browser https://kujirahand.com/
```

引数にはローカルの HTML ファイルか http/https の URL を指定します。
`asagao` の第1引数が `http://` / `https://` で始まる場合、実在する
ファイルの場合、`.html` / `.htm` / `.md` で終わる場合は、開くページ
として扱います。

## ヘッドレス描画（asagao render）

`asagao render` は、ウィンドウを開かずにページを読み込み、JavaScript を実行し、落ち着くまで待ってから結果を書き出します。
スクリプトで組み立てるページが実際にどう見えるかを、スクリプトや AI エージェントから確認するために使います。

```sh
go build -tags asagao_js -o bin/asagao ./cmd/asagao
```

`asagao render` と `asagao query` に `-verbose` を付けると、デバッグ情報（取得状況、JavaScript のコンソールメッセージ、まとめ）を標準エラーに出します。エラーと警告は、標準エラーが端末のときだけ色付き（赤／黄）になります。`NO_COLOR` や `TERM=dumb` で色を無効にでき、パイプへの出力に色は付きません。

描画の使用例、ブラウザの自動操作、仕組みについては [コマンドガイド](docs/command-ja.md) を参照してください。

## ライセンス

MIT
