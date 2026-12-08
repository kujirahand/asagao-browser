# Docker でレンダリングする

## 概要

リポジトリのルートにある `Dockerfile` は、アサガオの `render` 専用のヘッドレスイメージ（`gao` コマンド）をビルドします。GUI はありません。ホストに Go もフォントも必要なく、フォントはイメージに同梱されているので、どのマシンでも再現性のある出力が得られます。

## イメージのビルド

```sh
docker build -t asagao-browser .
```

## ローカルの HTML をレンダリングする

カレントディレクトリを `/work`（イメージの作業ディレクトリ）にマウントします。`ENTRYPOINT` が `gao` なので、サブコマンドから書きます。

```sh
docker run --rm -v "$PWD:/work" asagao-browser render page.html -o page.png
```

そのほかの出力形式:

```sh
# SVG
docker run --rm -v "$PWD:/work" asagao-browser render page.html -o page.svg

# PDF（ページ分割）
docker run --rm -v "$PWD:/work" asagao-browser render -paged -format pdf page.html -o page.pdf

# プレーンテキストを標準出力へ
docker run --rm -v "$PWD:/work" asagao-browser render -format text page.html -o -
```

## URL をレンダリングする

```sh
docker run --rm -v "$PWD:/work" asagao-browser render https://example.com/ -o example.png
```

## 同梱フォント

| パッケージ | カバー範囲 |
|---|---|
| `fonts-noto-cjk` | 日本語・中国語・韓国語（CJK） |
| `fonts-noto-core` | 広範な Unicode（ラテン、ギリシャ、キリル、ほか多数の文字体系） |
| `fonts-noto-color-emoji` | カラー絵文字 |
| `fonts-dejavu-core` | DejaVu Sans / Serif / Mono |
| `fonts-liberation` | Arial・Times New Roman・Courier New と幅互換 |

## フォントを追加する

使いたいフォントファイルをマウントし、そのディレクトリを環境変数 `HTML2PDF_FONT_DIRS` で指定します（レンダラーは、そこに列挙されたディレクトリをシステムのフォントディレクトリより先に検索します）。

```sh
docker run --rm \
  -v "$PWD:/work" \
  -v "$PWD/myfonts:/fonts:ro" \
  -e HTML2PDF_FONT_DIRS=/fonts \
  asagao-browser render page.html -o page.png
```

## 検証用イメージについて

`testdata/Dockerfile` は Issue #434 の検証専用の別イメージです。DejaVu フォントだけを含み（日本語フォントなし）、`just docker-test` で使います。このガイドで説明している実用イメージとは別物です。

## Podman

Podman でも同じ手順が使えます。`docker` を `podman` に読み替えてください。
