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

日本語フォントがインストールされていない場合、アサガオはラテン文字のフォントに
フォールバックして起動するため、英語のページは表示できますが、日本語のテキストは
欠落グリフ（豆腐）になります。日本語を表示するには、Noto Sans CJK や IPAex などの
日本語フォントをインストールしてください。ユーザーのフォントフォルダ
`~/.local/share/fonts` と `~/.fonts` も検索対象です。ブラウザで表示したページに
フォントで描けない文字があった場合、ウィンドウを閉じた後にその旨を標準
エラーに出力します。その通知には、表示できなかった文字の種類が、コードポイントと
文字そのもの（例: `U+3042 'あ'`）で併記されます。種類が多い場合は最初の10個までを
表示し、残りは `... and N more` のように件数だけを示します。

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

## OS と言語ごとの既定フォント

よくある場合は `[fonts]` を書かなくても構いません。ブラウザは、OS × 言語の
既定値を持つ組み込みの表から、汎用名ごとに既定のファミリーを選びます
（たとえば日本語では Windows は Yu Gothic、macOS は Hiragino Sans、Linux は
Noto Sans CJK JP）。候補のうち、最初にインストールされているものを使います。
`[fonts]` の割当は常に表より優先されます。候補がどれもインストールされて
いなければ、標準エラーに通知して自動選択を使います。環境変数
`ASAGAO_FONT_DEBUG=1` を設定すると、汎用名ごとに選ばれたファミリーとその
理由を出力します。ブラウザでは、ページが指定したフォントがどれもインストール
されていない場合、ベースフォントより先に言語の既定ファミリー（`default`）を
使います。

### 言語を指定する

言語は、次の順で決まります。`config.toml` の `[locale] language`、環境変数
`LC_ALL`・`LC_CTYPE`・`LANG`、OS の設定です。明示的に指定すると、ほかより
優先されます。

```toml
[locale]
language = "ja-JP"
```

`ja-JP`、`en-US`、`zh-Hans-CN`、`zh-Hant-TW`、`ko-KR` のような BCP 47 形式の
タグを使います。Windows で MSYS などが `LANG` を設定していると、環境変数が
OS の表示言語より優先されてしまいます。そのようなときに
`[locale] language` で上書きできます。表にない言語は OS の汎用の既定値を使い、
`config.toml` で指定した場合は標準エラーに報告します。

この言語は、HTTP リクエストの `Accept-Language` ヘッダーと、JavaScript の
`navigator.language`・`navigator.languages` の値にも使われます。`ja-JP` の
ヘッダーは `ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7` になります。指定した言語、
その基礎言語、フォールバックの英語の順です（言語がすでに英語の場合は英語を
重ねません）。

### 開発者向け: 表の編集

表はリポジトリの `internal/fontdefaults/defaults.json` です。`go:embed` で
プログラムに埋め込まれるため、インストール後に書き換えるファイルでは
ありません。変更は再ビルドで反映されます。自分の環境だけ変えたい場合は、
代わりに `config.toml` の `[fonts]` を使ってください。

- `profiles[<os>][<lang>][<generic>]` は候補のファミリー名のリストで、先頭から
  試します。`<os>` は Go の `GOOS` の値（`windows`・`darwin`・`linux`）、または
  任意の OS を表す `*` です。`<lang>` は `ja`・`en`・`zh-Hans`・`zh-Hant` などの
  言語キー、または任意の言語を表す `*` です。`<generic>` は上に挙げたキーの
  いずれかです。候補リストは空にできず、重複も不可です。
- 汎用名ごとの検索順は、`[fonts]`、`[os][lang]`、`["*"][lang]`、`[os]["*"]`、
  `["*"]["*"]` です。言語タグは末尾のサブタグを落としながら探します
  （`zh-Hant-HK` → `zh-Hant` → `zh`）。`profiles["*"]["*"]` は必須です。
- 言語を追加するには、必要な OS（と `"*"`）の下に `<lang>` を追加します。OS を
  追加するには新しい `<os>` を追加します。未知の OS 名も許可されます。
- `fallbackFonts[<lang>]` は、各段の候補が見つからなかったときに続けて試す
  パッケージ ID のリストです。`packages[<id>]` は `families`（汎用名ごとの名前）、
  `license`、`licenseFile`、`homepage`、必要なら `download`（https の `url`、
  `sha256`、`size`、`file` または `zip` の `format`、zip では各ファイルの
  `sha256` を持つ `files`）を定義します。
- 編集したら `go test ./internal/fontdefaults/` で検証し、ブラウザを再ビルド
  してください。

## フォールバックフォントの自動ダウンロード（ブラウザのみ）

ブラウザ（`asagao`）に適したフォントがないとき、フォールバックフォントの
パッケージを 1 つ、バックグラウンドでダウンロードできます。`gao`、コマンド
ライン、Go ライブラリは何もダウンロードしません。

**実行される条件。** 起動時に次のどちらかに当てはまるときです。

- システムフォントの読み込みに失敗し、内蔵の Go フォントで動いている。
- 検出した言語で、`sans-serif` または `default` に、表の自前の候補から
  インストール済みのフォントが見つからなかった（フォールバックパッケージ経由で
  しか決まらなかった、または割り当てがなかった）。

かつ、その言語のパッケージがまだダウンロードされていないことが条件です。
ダウンロードするのは検出した言語のパッケージだけです（日本語なら IPAex）。
ブラウザはダウンロードの完了を待たないので、オフラインでも起動は遅くなりません。

**何をダウンロードするか。** `defaults.json` に記録された、そのパッケージの
固定 URL と SHA-256 です。https のみで、配置前に検証します。日本語では IPAex
フォントで、ライセンスファイルもフォントの隣に保存します。

**保存先。** `os.UserCacheDir()/asagao-browser/fonts/<パッケージ>/` です。

| OS | フォルダ |
|---|---|
| Linux | `~/.cache/asagao-browser/fonts/`（`$XDG_CACHE_HOME` があればそちら） |
| macOS | `~/Library/Caches/asagao-browser/fonts/` |
| Windows | `%LocalAppData%\asagao-browser\fonts\` |

**反映されるとき。** 次回の起動からです。成功するとダウンロードしたこと
と再起動後に反映されることを示す 1 行を stderr に出し、失敗したときも 1 行
出します。ダウンロード済みのパッケージは、OS のフォントフォルダの後に
検索されます。

フォールバックフォントをダウンロードしている間は、ブラウザのウィンドウ上部に
通知バーが表示されます。ダウンロードが完了すると、再起動が必要であることを
知らせる通知に変わります。失敗したときは、次回起動時に再試行することを知らせます。

**無効にする。** `config.toml` に次のように書きます。

```toml
[fallback-fonts]
download = "off"   # "auto"（既定）または "off"
```

それ以外の値は stderr に報告し、`"off"` として扱います。

**削除する。** パッケージのフォルダ（例: `~/.cache/asagao-browser/fonts/ipaex`）
を削除します。`download = "off"` にしていなければ、後の起動で再びダウンロード
されます。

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
