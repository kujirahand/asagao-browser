# FAQ: ダウンロードの仕組みと保存先は？

[English](faq-downloads.md)

ZIP アーカイブ、PDF、バイナリなど、ページとして表示できないファイルへのリンクをクリックすると、アサガオはそれを描画せずにディスクへ保存します。保存後のページには、ファイル名・保存先のフォルダ・取得元の URL を示す通知が表示されます。ファイルはダウンロードフォルダに残り、一時的なのは通知ページだけです。

ファイルが保存されるのは、ブラウザのローダー経由でページを表示したときだけです。同じ読み込みコードを使っていても、ダウンロードを有効にしていない他のツールはファイルを保存しません。

## ダウンロードになるもの

- `Content-Disposition: attachment` が付いた応答。
- `download` 属性付きのリンク（`<a href="..." download>`）。サーバーがファイル名を送らない場合は、属性の値がファイル名に使われます。
- `application/zip`、`application/pdf`、`application/octet-stream` など、表示できない MIME タイプの応答。

HTML、テキスト、画像、JSON、XML（SVG や Atom などの `+xml` タイプを含む）はこれまでどおり表示されます。エラー応答（4xx / 5xx）はダウンロードされません。

## 保存先

既定では OS 標準のダウンロードフォルダです。

- Windows と macOS: ホームディレクトリの `Downloads` フォルダ。
- Linux: `XDG_DOWNLOAD_DIR` が絶対パスならそのフォルダ、そうでなければ `~/Downloads`。

フォルダがなければ作成されます。

## フォルダの変更

ブラウザの設定ファイルに `download_dir` を書きます。ファイルは OS ごとの個人データフォルダにあります。Windows は `%APPDATA%\asagao-browser\config.toml`、macOS と Linux は `~/.config/asagao-browser/config.toml` です。

```toml
[browser]
download_dir = "~/Documents/asagao-downloads"
```

環境変数 `ASAGAO_DOWNLOAD_DIR` は設定ファイルより優先されます。

```sh
ASAGAO_DOWNLOAD_DIR="$HOME/tmp/dl" asagao https://example.com/
```

先頭の `~` はホームディレクトリに展開され、相対パスはホームディレクトリ基準になります。設定ファイルを編集したらブラウザを再起動してください。

## ファイル名と上限

- 名前は `Content-Disposition`、`download` 属性、URL パスの最後の要素、最後に `download` の順で決まります。ディレクトリ部分と制御文字は取り除かれるため、サーバーがダウンロードフォルダの外へ書き込むことはできません。
- 既存のファイルは上書きされません。新しいファイルには `report (1).zip` のように番号が付きます。
- ダウンロードは 2 GiB までです。超えると失敗し、途中のファイルは残りません。
