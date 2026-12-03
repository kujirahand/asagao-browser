# チュートリアル

[English](tutorial.md)

まずは CLI で、HTML ファイルを 1 つ PDF に変換してみます。

## 1. インストールする

Linux・macOS・Windows 向けのビルド済みバイナリは [GitHub Releases ページ](https://github.com/kujirahand/asagao-browser/releases)にあります。コマンドラインから最新リリースをインストールするには、次のとおりです。

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex
```

バイナリは署名されていないため、ブラウザでダウンロードすると OS にブロックされます（Gatekeeper / SmartScreen）。これらのスクリプトでインストールすればブロックを避けられ、インストール前に SHA-256 チェックサムも検証します。ソースからビルドする場合は次のとおりです（Go と [just](https://github.com/casey/just) が必要です）。

```sh
git clone https://github.com/kujirahand/asagao-browser.git
cd asagao-browser
just build   # bin/asagao ができます
```

## 2. HTML ファイルを作る

`hello.html` という名前で、次の内容のファイルを作ります。見出し・段落・箇条書き・表と、`<style>` での見た目の指定を含む、最小の例です。

```html
<!DOCTYPE html>
<html lang="ja">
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
<h1>はじめての PDF</h1>
<p>これは asagao で作った PDF です。日本語もそのまま表示できます。</p>
<ul>
  <li>見出しと段落</li>
  <li>箇条書き</li>
  <li>表</li>
</ul>
<table>
  <tr><th>項目</th><th>内容</th></tr>
  <tr><td>ページサイズ</td><td>A4</td></tr>
  <tr><td>フォント</td><td>自動で選ばれます</td></tr>
</table>
</body>
</html>
```

## 3. PDF に変換する

```sh
asagao render -format pdf hello.html
```

同じフォルダに `hello.pdf` ができます。開いてみると、見出しが青く大きくなり、表に罫線が引かれた PDF になっているはずです。

出力先やページ設定を変えたいときは、オプションを指定します。

```sh
asagao render -o out.pdf -page-size A4 -margin 48 hello.html   # 出力先と余白を指定
asagao render -format pdf -scale 0.95 hello.html                            # 全体を 95% に縮小
asagao render -format pdf -footer "{page} / {pages}" hello.html             # フッターにページ番号
```

パイプを使って標準出力に PDF を書き出すこともできます。

```sh
cat hello.html | asagao render -format pdf -o - > hello.pdf
```

## 4. 次のステップ

- 見た目を変える: `<style>` の中身を変えます。使える HTML 要素と CSS は [reference-ja.md](reference-ja.md) に一覧があります
- 改ページする: 次のページを始めたい位置に `<page-break></page-break>` を置きます（例: `<p>Page 1</p><page-break></page-break><p>Page 2</p>`）。先頭・末尾・連続した `<page-break>` で空白ページはできません
- Go のプログラムから使う: [ライブラリガイド](library-ja.md)を見てください
- [examples/](../examples/) に日本語と英語の HTML・Markdown サンプルがあります。

## ブラウザで Web ページを開く

リポジトリのルートで `just build` を実行してブラウザをビルドします。実行ファイルの最初の引数に URL を渡すと、そのページがブラウザのウィンドウで開きます。

```sh
just build
./bin/asagao browser https://example.com
```

ローカルの HTML ファイルを開くには、URL の代わりにファイルのパスを渡します。

```sh
# Show local HTML file
./bin/asagao browser sample/sample.html
```
