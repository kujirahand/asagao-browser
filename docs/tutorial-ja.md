# チュートリアル

[English](tutorial.md)

`asagao` コマンドは、小さな Web ブラウザと、HTML から PDF への変換器と、ページのスクレイピング道具が 1 つになったものです。このチュートリアルでは、よく使う 4 つのこと（ブラウザでページを開く、ページを PDF で保存する、画面キャプチャを取る、ページからデータを取り出す）を順に試します。

## 1. インストール

Linux / macOS / Windows 向けのビルド済みバイナリが [GitHub Releases ページ](https://github.com/kujirahand/asagao-browser/releases) にあります。コマンドラインから最新リリースをインストールするには:

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex
```

バイナリは署名されていないため、ブラウザでダウンロードすると OS にブロックされます（Gatekeeper / SmartScreen）。このスクリプトで入れるとそれを避けられ、インストール前に SHA-256 チェックサムも検証します。

知っておくべきことが 1 つあります。ビルドには 2 種類あり、上のインストーラで入るのは **ブラウザビルド**（`asagao` コマンド）です。ブラウザのウィンドウ、JavaScript、`render`、`lint`、`query` を全部含むフルビルドで、このチュートリアル全体がそのまま試せます。もう 1 つ、小さなコマンドライン専用ビルド（`gao` コマンド、同じ Releases ページの `gao_...` アーカイブ）もあり、こちらは `render`、`lint`、`query` と JavaScript を含みますがブラウザのウィンドウはなく、ヘッドレスのサーバーやスクリプト向けです。

Go がインストールされている環境なら、コマンドライン版は `go install` でも入れられます（ブラウザのウィンドウは付きません。JavaScript も使うなら `-tags asagao_js` を付けます。バイナリ名を `gao` に変えると、その名前で名乗ります）:

```sh
go install github.com/kujirahand/asagao-browser/cmd/asagao@latest
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest
```

ソースからビルドするには Go と [just](https://github.com/casey/just) が必要です（GUI 部分には環境ごとのライブラリが要ります。[開発ガイド](development-ja.md) をご覧ください）:

```sh
git clone https://github.com/kujirahand/asagao-browser.git
cd asagao-browser
just build   # フルビルドが bin/asagao（Windows では bin/asagao.exe） にできます
```

ソースビルドは `PATH` に入らないので、ソースからビルドした場合は、このチュートリアル後半の `asagao` を `./bin/asagao`（Windows では `./bin/asagao.exe`）と読み替えてください。どちらの場合も、入ったかどうか確認しましょう:

```sh
asagao version
```

## 2. ブラウザでページを開く

この節にはブラウザビルドが必要です（1 節をご覧ください）。`asagao browser` に URL を渡すと、ブラウザのウィンドウでページが開きます:

```sh
asagao browser https://example.com
```

ローカルの HTML ファイルも開けます。URL の代わりにパスを渡してください。たとえば、次の節で作る `hello.html` も同じように開けます:

```sh
asagao browser hello.html
```

リンクはクリックでき、Alt+Left で戻れます。普通のブラウザと同じです。ページはタブで開けます。Cmd/Ctrl+T で新しいタブ（`about:blank` で始まります）、Cmd/Ctrl+W で前面のタブを閉じ（最後のタブを閉じるとウィンドウも閉じます）、Ctrl+Tab / Ctrl+Shift+Tab でタブを切り替え、Cmd/Ctrl+1〜9 でタブを選び、リンクを Cmd/Ctrl+クリックすると裏の新しいタブで開きます。変換やスクレイピングの前に、アサガオ自身ではどう表示されるかを確かめる一番手早い方法でもあります。

## 3. HTML を PDF で保存する

まず、次の内容で `hello.html` というファイルを作ります。見出し、段落、リスト、表と、`<style>` 要素によるスタイルを含む最小の例です。

```html
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<style>
  body { font-size: 12pt; margin: 48px; }
  h1 { font-size: 20pt; color: #205090; }
  table { border: 1px solid #333; }
  th, td { border: 1px solid #333; padding: 4px 8px; }
</style>
</head>
<body>
<h1>My first PDF</h1>
<p>This PDF was made with asagao. Japanese text such as こんにちは works as-is, too.</p>
<ul>
  <li>Headings and paragraphs</li>
  <li>Lists</li>
  <li>Tables</li>
</ul>
<table>
  <tr><th>Item</th><th>Value</th></tr>
  <tr><td>Page size</td><td>A4</td></tr>
  <tr><td>Font</td><td>Chosen automatically</td></tr>
</table>
</body>
</html>
```

変換します:

```sh
asagao render -format pdf hello.html
```

同じフォルダに `hello.pdf` ができます。開くと、大きな青い見出しと罫線つきの表のある PDF になっているはずです。

出力ファイルやページ設定を変えるにはオプションを渡します:

```sh
asagao render -o out.pdf -page-size A4 -margin 48 hello.html   # 出力ファイルと余白（余白の単位はポイント）
asagao render -format pdf -scale 0.95 hello.html                # 全体を 95% に縮小
asagao render -format pdf -footer "{page} / {pages}" hello.html # フッターにページ番号
```

Linux と macOS では、標準入力から読み、PDF を標準出力へ書くこともできます:

```sh
cat hello.html | asagao render -format pdf -o - > hello.pdf
```

（Windows ではパイプではなく `-o hello.pdf` でファイルに書いてください。）

Web ページは、ファイルへ保存しなくても、URL から直接 PDF に変換できます:

```sh
asagao render -format pdf https://api.aoikujira.com/ip/
```

クジラ Web API の IP 情報ページの PDF として `ip.pdf` ができます。相対パスのスタイルシートや画像も一緒に取得されるため、ページの見た目のまま PDF になります。出力ファイル名は、ローカルファイルの場合と同じく `-o` で指定できます。

もう 1 つ知っておくとよいことがあります。Markdown ファイルも同じように変換できます（`asagao render -format pdf notes.md`）。

## 4. 画面キャプチャを取る

`-format pdf` を付けない `asagao render` は、ウィンドウを開かずにページを描画します（ヘッドレス）。`-format png` で、ページの見た目をそのまま保存できます。入力は URL でも構いません:

```sh
asagao render -format png https://api.aoikujira.com/ip/ -o ip.png
```

クジラ Web API の IP 情報ページの PNG が保存されます。ローカルファイルでも同じです。便利なオプションが 2 つあります:

```sh
asagao render -format png -scale 1 hello.html   # scale 1 は画面解像度、既定の 2 の方が鮮明です
asagao render -format text https://example.com   # 画像ではなく、ページをプレーンテキストで example.txt へ
```

他の形式には `svg`（描画命令としてのベクター）、`dom`（パースした文書ツリー）、`json`（描画アイテムすべてと位置）があります。詳しくは[リファレンス](reference-ja.md)をご覧ください。

## 5. ページからデータを取り出す（スクレイピング）

`asagao query` は、CSS セレクタに一致する要素を取り出して JSON で出力します。各一致について、タグ、属性、テキスト、位置が得られます。つまりスクレイピングの道具になります。ページを指定し、欲しいものを `querySelector` で使うセレクタの書き方で指定すれば（対応範囲は[リファレンス](reference-ja.md#要素の抽出asagao-query)に一覧があります）、あとは JSON を好きな道具で処理するだけです。

### 表を取り出す

3 節の `hello.html` にある表を使います。行を選ぶセレクタ 1 つで取り出せます:

```sh
asagao query "table tr" hello.html
```

```json
{
  "selector": "table tr",
  "input": "hello.html",
  "count": 3,
  "matches": [
    {"index": 0, "tag": "tr", "text": "Item Value", "html": "<tr><th>Item</th><th>Value</th></tr>", "line": 16, "path": "/html/body/table[1]/tbody[1]/tr[1]", "box": {"page": 0, "x": 55.58, "y": 111.3, "width": 130.58, "height": 12}},
    {"index": 1, "tag": "tr", "text": "Page size A4", "html": "<tr><td>Page size</td><td>A4</td></tr>", "line": 17, "path": "/html/body/table[1]/tbody[1]/tr[2]", "box": {"page": 0, "x": 43.5, "y": 130.8, "width": 79.18, "height": 12}}
  ]
}
```

（ここでは一致を 1 件省いています。`id`、`class`、その他の属性がある一致には、それらも含まれます。空のものは省略されます。）`text` フィールドは空白を畳んだ行のテキストなので、表が行のリストになって、そのまま分割して使えます。結果は `-o` でファイルに保存できます。終了コードにも注目してください。一致があれば `0`、無ければ `1` で、スクリプトから判定できます。

### 実在のページからリンクを取り出す: クジラ Web API

同じコマンドは URL でも使えます。[クジラ Web API](https://api.aoikujira.com/) は小さな公開 API の集まりで、その [IP 情報ページ](https://api.aoikujira.com/ip/) では、接続元の IP アドレスやホスト名、ブラウザを返す API が説明されています。エンドポイントの URL はページ内にリンクとして書かれているので、リンクを全部取り出してみます:

```sh
asagao query "a" https://api.aoikujira.com/ip/
```

一致の中に、エンドポイントへのリンクが 3 つ見つかります（それぞれ `attributes` に `href` が入っています）:

```
http://api.aoikujira.com/ip/xml
http://api.aoikujira.com/ip/json
http://api.aoikujira.com/ip/ini
```

覚えておきたいパターンはこれです。ページに何が含まれているか（リンク、表、見出し）を調べたり取り出したりするには `asagao query` を使い、この API のように本物の API が用意されているサイトでは、データそのものは API で取得します。ブラウザビルドとソースビルドでは、取り出しの前にページのスクリプトが実行されるので、JavaScript が組み立てる内容も取り出せます（`gao` ビルドでもスクリプトは同じように実行されます。`-nojs` で切れます）。

### JSON を `jq` で加工する

`asagao query` の JSON は、そのまま `jq` に渡せます。まず全体を見る:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq .
```

欲しい項目だけを取り出すこともできます。リンク先だけの一覧:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq -r '.matches[].attributes.href'
```

テキストとリンク先をタブ区切りの一覧にしたり、件数や最初の 1 件だけを見たりもできます:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq -r '.matches[] | [.text, .attributes.href] | @tsv'
asagao query "a" https://api.aoikujira.com/ip/ | jq '.count'
asagao query "a" https://api.aoikujira.com/ip/ | jq '.matches[0]'
```

表として読みたいときは、`jq` を使わず `-format` で形式を変える手もあります。`csv` と `tsv` は表計算ソフトや他のコマンドへ渡しやすく、`html` はブラウザで開ける表のページを出力します（既定は `json` です）:

```sh
asagao query "a" -format tsv https://api.aoikujira.com/ip/
asagao query "a" -format html -o links.html https://api.aoikujira.com/ip/
```

## 6. Docker

ホストに何もインストールしたくない場合は、イメージを一度ビルドしてコンテナの中でレンダリングします。日本語を含むフォントが同梱されています。

```sh
# リポジトリを取得
git clone https://github.com/kujirahand/asagao-browser.git
cd asagao-browser
# Dockerをビルド
docker build -t asagao-browser .
docker run --rm -v "$PWD:/work" asagao-browser render hello.html -o hello.png
```

詳しくは [Docker ガイド](docker-ja.md) をご覧ください。

## 7. 次のステップ

- 公開前にページをチェックする: `asagao lint` はアサガオで正しく表示できない点を報告し、ルール設定ファイルで CI を落とす指摘を調整できます。リファレンスの [Lint](reference-ja.md#lintasagao-lint) をご覧ください。
- 見た目を変える: `<style>` 要素の中身を編集します。使える HTML 要素と CSS は [reference-ja.md](reference-ja.md) に一覧があります。
- PDF で改ページする: 次のページを始めたい場所に `<page-break></page-break>` を置きます（例: `<p>Page 1</p><page-break></page-break><p>Page 2</p>`）。先頭・末尾・連続した `<page-break>` は空白ページを作りません。
- プログラムからブラウザを操作する: 自分の JavaScript を実行する [`gao run`](driver-ja.md) か、既存の Selenium クライアント（Python / Node.js）から [`gao serve`](selenium-webdriver-ja.md) でアサガオを操作できます。
- Go のプログラムから使う: [ライブラリガイド](library-ja.md) をご覧ください。
- [examples/](../examples/) には日本語と英語の HTML / Markdown サンプルがあります。
