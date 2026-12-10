![asagao-browser](docs/logo-800.png)

# asagao-browser - Go言語で書かれたミニブラウザ

[English README](README.md)

`asagao`は、Go言語で書かれたミニブラウザです。 HTML・Markdown・SVGの表示に対応しています。

単なるWebブラウザとしても使えますが、任意のページを画像やPDFとして出力するのに便利です。CSSクエリを指定することで、スクレイピングもできます。ほかにlinterとしても使えます。

pure Goだから、Chromium も WebView も使いません。 JSエンジン自体にも[sobek](https://github.com/grafana/sobek)を採用しています。
配布サイズ(gzip)は20MB以下です。 (Chromiumは170MB以上) ただし、asagaoがすべてのHTML/CSS/JSをサポートしているわけではありません。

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
- [Chrome DevTools Protocol (CDP)](docs/cdp-ja.md) の最小セットにも対応。`gao cdp` を起動すると、CDP クライアントから WebSocket 経由で操作できます（ページ遷移・JavaScript 評価・DOM 検索・スクリーンショット）。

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
