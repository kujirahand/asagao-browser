# 開発

[English](development.md)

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
