# 開発

[English](development.md)

## Debian のセットアップ

64 ビットの Raspberry Pi OS を含む Debian（amd64 または arm64）では、通常ユーザーで `scripts/dev-install-debian.sh` を実行します。32 ビット版 OS は対象外です。`sudo apt-get` でコンパイラ、GUI 開発ライブラリ、テスト用フォントを導入し、`go.mod` の Go と固定バージョンの `just` を `~/.local` に導入します。ダウンロードしたリリースのチェックサムを検証します。`~/.local/bin` に `go`、`gofmt`、`just` という通常ファイルがある場合は上書きせずに終了します。例えば `export PATH="$HOME/.local/bin:$PATH"` で `~/.local/bin` を `PATH` に追加してから、`just check` を実行してください。

## 開発タスク

タスクランナー [just](https://github.com/casey/just) を使います。`just` だけでレシピ一覧を表示します。

```sh
just test                  # go test ./... を実行
just check                 # vet、test、依存確認を実行
just make                  # IPAex フォントを必要に応じて取得し、asagao コマンドをビルド
just build                 # JavaScript 有効の asagao コマンドを bin/asagao にビルド
just build_nojs            # JavaScript なしの asagao コマンドを bin/asagao にビルド
just vet-browser           # ブラウザを vet（GUI のプラットフォームライブラリが必要）
just fonts                 # IPAex フォントを fonts/ に取得（取得済みなら何もしない）
just release-binaries v0.1.0 # 指定したバージョンのリリースアーカイブを生成
just clean                 # out/ と dist/ の生成物を削除
```
