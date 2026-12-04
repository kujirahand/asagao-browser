# FAQ: フォントを指定するには？

[English version](faq-fonts.md)

## ファミリー名で指定する

```css
body { font-family: "Noto Sans CJK JP", sans-serif; }
```

ファミリーは、そのマシンにインストールされているフォントから
解決されます。何も指定しなければ日本語フォントが自動検出される
ため、日本語の文書はそのまま変換できます。macOS でシステムの
ヒラギノ角ゴシックが選ばれる場合、通常の文字には W4、太字には W6 を
使います。W4 を利用できない場合、通常の文字には W3 を使います。

## ブラウザのフォントを設定する

ブラウザは起動時に設定ファイルを読みます。設定ファイルの場所は OS ごとの
個人データフォルダで、Windows では `%APPDATA%\asagao-browser\config.toml`、
macOS と Linux では `~/.config/asagao-browser/config.toml` です。
インストール済みのフォントのファミリー名を指定します。

```toml
[fonts]
default = "Hiragino Sans"
sans-serif = "Hiragino Sans"
monospace = "Osaka-Mono"
```

`default` はページがファミリーを指定していない場合に使います。
ほかのキーは CSS の汎用ファミリーに対応します。指定できるキーは
`serif`、`sans-serif`、`monospace`、`cursive`、`fantasy`、
`system-ui`、`ui-serif`、`ui-sans-serif`、`ui-monospace`、
`ui-rounded` です。CSS のファミリーリストは先頭から解決するため、
インストール済みの明示的なファミリー名は後続の汎用名より優先されます。
省略または空の割当は自動選択されます。利用できないフォント名や
不正な設定は標準エラーに報告し、自動選択を使います。編集後は
ブラウザを再起動してください。ページ表示と PDF・PNG 保存に適用します。
コマンドライン変換と Go ライブラリはこのブラウザ設定を読みません。

## フォントのフォルダを指定する

```sh
asagao render -format pdf -font-dirs /path/to/fonts,/another/dir in.html
```

`-font-dirs` のフォルダが最初に検索され、次に環境変数
`HTML2PDF_FONT_DIRS`（同じカンマ区切り形式）、最後に OS の
フォントフォルダが検索されます。Go からは `Options.FontDirs` を
渡します。出力をマシン間で再現したいときの方法です。フォント
ファイルをプロジェクトに同梱し、そのフォルダを指定してください。

## フォントファイルを直接固定する

```sh
asagao render -format pdf -font MyFont-Regular.ttf -font-bold MyFont-Bold.ttf \
  -font-italic MyFont-Italic.ttf \
  -font-bold-italic MyFont-BoldItalic.ttf in.html
```

太字と斜体は、実ファイルがあればそれを使います。斜体ファイルの
ないファミリーでは斜体テキストは正体のまま描かれ、太字ファイル
がなければ通常のフェイスが使われます。Go では `Options.FontFile`、
`FontFileBold`、`FontFileItalic`、`FontFileBoldItalic` です。

## 実際に使われたフォントを確認する

```sh
asagao render -format pdf -verbose in.html
```

検索したディレクトリと、各スタイルに選ばれたフォントが標準
エラーに出力されます。文字が空の四角（豆腐）になる場合は、使用中
のフォントにその文字のグリフがありません。トラブルシューティング
の FAQ を参照してください。グリフは文字ごとに代替されるため、
日本語グリフを持たない欧文フォントでも、日本語のテキストは
フォールバック先のフォントで描かれます。

関連: [対応リファレンス](reference-ja.md) の7章と11章、および
[CSS が効かない、文字が豆腐になるときは？](faq-troubleshooting-ja.md)。
