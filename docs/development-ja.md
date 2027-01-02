# 開発

[English](development.md)

## Debian のセットアップ

64 ビットの Raspberry Pi OS を含む Debian（amd64 または arm64）では、通常ユーザーで `scripts/dev-install-debian.sh` を実行します。32 ビット版 OS は対象外です。`sudo apt-get` でコンパイラ、GUI 開発ライブラリ、テスト用フォントを導入し、`go.mod` の Go と固定バージョンの `just` を `~/.local` に導入します。ダウンロードしたリリースのチェックサムを検証します。`~/.local/bin` に `go`、`gofmt`、`just` という通常ファイルがある場合は上書きせずに終了します。例えば `export PATH="$HOME/.local/bin:$PATH"` で `~/.local/bin` を `PATH` に追加してから、`just check` を実行してください。

## 開発タスク

タスクランナー [just](https://github.com/casey/just) を使います。`just` だけでレシピ一覧を表示します。

```sh
just test                  # go test ./... を実行
just check                 # vet、test、依存確認を実行
just make                  # IPAex フォントを必要に応じて取得し、asagao と gao の両方をビルド
just build                 # asagao と gao の両方（JavaScript・WebSocket 有効）を bin/ にビルド
just build-asagao          # GUI ブラウザの asagao を bin/asagao（Windows では bin/asagao.exe）にビルド
just build-gao             # ヘッドレス CLI の gao を bin/gao（Windows では bin/gao.exe）にビルド
just build_nojs            # JavaScript なしの asagao コマンドを bin/asagao（Windows では bin/asagao.exe） にビルド
just test-html5lib         # html5lib-tests の網羅テストを実行（test / check には含まれない）
just vet-browser           # ブラウザを vet（GUI のプラットフォームライブラリが必要）
just test-race             # ブラウザのテストを競合検出付きで実行（GUI のプラットフォームライブラリが必要）
just fonts                 # IPAex フォントを fonts/ に取得（取得済みなら何もしない）
just release-binaries v0.1.0 # 指定したバージョンのリリースアーカイブを生成
just clean                 # out/ と dist/ の生成物を削除
```

## html5lib-tests

`just test-html5lib` は、`testdata/html5lib` に取り込んだ [html5lib-tests](https://github.com/html5lib/html5lib-tests)（tree construction と tokenizer）を実行します。`html5lib` ビルドタグで切り離してあるため、`go test ./...` と `just check` では走りません。テストは 3 つあります。tree construction（`internal/dom` がパースに使う x/net/html のツリーを html5lib 形式でダンプして比較）、lint（ケースがパースエラーを列挙しているときに限って `lint.CheckHTML` が指摘を返すか。`#document-fragment` や `#script-on` の条件は再現せず、入力は常に文書全体として `CheckHTML` に渡します）、tokenizer（x/net の `Tokenizer`。`errors` フィールドは比較しない）です。

既知の失敗は `internal/html5libtest/baseline.txt` に 1 行 1 件、`<種別>:<ファイル>#<番号> <分類>` の形で記録します。実績の失敗がベースラインと完全に一致したときだけ成功するので、新しい失敗も、直ったのに残っているケースも失敗になります。意図した変更のあとは、ベースラインを再生成して差分を確認してください。

```sh
UPDATE_BASELINE=1 just test-html5lib
```
