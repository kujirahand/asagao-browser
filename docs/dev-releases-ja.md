# リリース — ビルドと公開の仕組み

[English version](dev-releases.md)

asagao のリリースに関する開発ノートです。何を配布するか、バイナリを
どうビルドするか、公開がどう進むか、リリースごとのチェックリストを
まとめます。ブラウザ版アーカイブ自体の梱包（アプリバンドル、
デスクトップエントリ、アイコン）の詳細は [build-ja.md](build-ja.md)
にあり、このドキュメントはリリースの手順と運用を扱います。

## リリースに含まれるもの

各リリースは2つのコマンドを、GitHub Releases の13アセットとして
配布します。

| アセット | 内容 |
|---|---|
| `asagao_<版>_<os>_<arch>` × 6 | ブラウザ版（コマンド名 `asagao`）。CGO の GUI バイナリ（Gio）で、JavaScript と WebSocket を有効化。linux/darwin/windows × amd64/arm64（Windows は `.zip`、他は `.tar.gz`） |
| `gao_<版>_<os>_<arch>` × 6 | コマンドライン版（コマンド名 `gao`）。ブラウザ窓はないが JavaScript と WebSocket は内蔵し、`gao render` / `gao query` でページのスクリプトが動く。CGO 不要 |
| `checksums.txt` | 12アーカイブ分の SHA-256 |

版文字列はビルド時に `-ldflags "-X main.version=<版>"` で埋め込むため、
`asagao version` がリリースタグを表示します。

## 2つのビルドの違いと、その理由

- `gao` は純 Go（`CGO_ENABLED=0`、タグ `asagao_js asagao_websocket`）
  なので、Linux 1台から6ターゲット全部をクロスコンパイルできます。
- `asagao` は GUI のために CGO が必要で、**クロスコンパイルできません**。
  各プラットフォームは、その OS／アーキテクチャのネイティブランナーで
  ビルドします。Windows バイナリが Linux ではなく実 Windows ランナー
  （`windows-latest` / `windows-11-arm`）で作られるのはこのためです。

ビルドの入口は `scripts/build-release.sh [版] [all|gao|browser]` に
統一され、CI とローカルの両方がこれを使います。

- `gao` モード: `gao_*` アーカイブ6件をクロスコンパイル
- `browser` モード: `asagao` をホストプラットフォーム向けにだけ
  ビルドし、アプリらしく梱包（[build-ja.md](build-ja.md) 参照）
- `all`（既定）: 両方。ローカルのリリースビルド用
  （`just release-binaries <版>`）

## リリースワークフロー

`.github/workflows/release.yml` は `v*` タグの push、または既存タグを
指定した手動実行（`workflow_dispatch`）で走ります。ジョブは3つです。

1. **gao**（ubuntu-latest）: テスト用フォントを入れ、`go test ./...`
   を実行してから、`gao_*` アーカイブ6件をビルド
2. **browser**（マトリクス、`fail-fast: false`）: プラットフォーム
   ごとにネイティブランナーで `asagao_*` アーカイブを1件ずつビルド。
   linux/amd64 は `ubuntu-24.04`、linux/arm64 は `ubuntu-24.04-arm`、
   darwin/amd64 は `macos-15-intel`、darwin/arm64 は `macos-latest`、
   windows/amd64 は `windows-latest`、windows/arm64 は
   `windows-11-arm`。Linux ランナーには X11/Wayland/GL の開発
   ライブラリを先に入れ、Windows ランナーでは `gcc --version` の
   確認だけを行います
3. **publish**: 全アーカイブを集め、`checksums.txt` を再生成し、
   タグの Release が既にあればアセットをアップロード
   （`gh release upload --clobber`）、なければ自動生成ノート付きで
   Release を作成（`gh release create --generate-notes`）

ランナーの選択には意図があり、確認なしに「最新化」しないでください。

- **Linux amd64 は `ubuntu-latest` ではなく `ubuntu-24.04` を使う。**
  Ubuntu 26.04 のイメージはパッケージが x86-64-v3 の ISA レベルで
  印付けされており、そこでリンクした CGO バイナリは
  「x86 ISA needed: x86-64-v3」を継承して古い CPU で起動できなく
  なります（Issue #433）。`build-release.sh` もこのビルドでは
  `-march=x86-64` / `GOAMD64=v1` を固定し、結果を
  `scripts/check-isa-level.sh` でゲートするため、ランナー変更で
  レベルが上がったら、壊れたバイナリを配るのではなくリリースが
  失敗します
- gao ジョブはビルド前にテストスイートを回すため、main が赤い
  だけではタグを打ってもリリースできません

## リリースノート

ワークフローは GitHub の自動生成ノート（マージ済み PR の一覧）で
Release を作ります。v0.0.2 と v0.0.3 では、その後に手作業で
キュレーションした二言語ノートへ `gh release edit` で差し替え
ました。

- 英語版の後に日本語版を置き、内容は一致させます
- 構成は、要約1段落、**Highlights** / 主な変更、**Install** /
  インストール
- ノート内のインストールコマンドは、そのリリース自身の版数を
  名指しします（例: `install.sh | sh -s -- v0.0.3`、
  `go install .../cmd/asagao@v0.0.3`）。ノートはそのリリースの
  記録だからです。後述の README の書き方（版数を固定しない）とは
  逆の扱いになります

## 利用者側のインストール

- `scripts/install.sh`（macOS/Linux）と `scripts/install.ps1`
  （Windows）は、利用者のプラットフォーム向けの `asagao_*`
  アーカイブをダウンロードし、`checksums.txt` と SHA-256 を
  照合してからインストールします。版数を指定しなければ、GitHub
  API で最新リリースを解決し、API がレート制限に当たった場合は
  `/releases/latest` のリダイレクトへフォールバックします。
  版数は引数または環境変数 `ASAGAO_VERSION` で固定できます
- 同じスクリプトに `--uninstall`（`install.ps1` では `-Uninstall`。
  `irm | iex` では引数を渡せないため、スクリプトブロックとして
  実行します）を付けるとアンインストールします。消すのは
  インストールが置いたもの（本体、macOS の `Asagao.app`、Linux の
  デスクトップエントリとアイコン）だけで、利用者ごとの
  `asagao-browser` の設定・キャッシュのフォルダは `--purge` /
  `-Purge` を付けたときだけ消します（Issue #798）
- README のインストール節は**版数を渡さない**ため、常に最新版が
  入り、古くなりません（PR #446。それまでは `v0.0.2` 固定で、
  リリースのたびに書き換えが必要でした）
- `go install github.com/kujirahand/asagao-browser/cmd/asagao@latest`
  はコマンドライン版のみを入れます。なお、リリース直後しばらくは
  Go モジュールプロキシが `@latest` に前版を返し続けることが
  あります（v0.0.3 で実測: 数分間 v0.0.2 が返り、その後 v0.0.3 に
  なりました）。これはプロキシのキャッシュで、リリースの失敗では
  ありません。心配なときは
  `https://proxy.golang.org/github.com/kujirahand/asagao-browser/@latest`
  を確認してください

## 次回リリースのチェックリスト

1. 版数を決める（これまでのタグ: `v0.0.1`、`v0.0.2`、`v0.0.3`）
2. `main` がグリーンで、リリースに入れるものが全部揃っていることを
   確認する。前タグからのコミット数（`git rev-list --count v<前版>..main`）
   をノート用に控える
3. `main` の先端に **annotated タグ**を作って push する:
   `git tag -a v0.0.4 -m "asagao v0.0.4"`（綴りに注意。v0.0.2 の
   タグメッセージは「asago」になっています）、続けて
   `git push origin v0.0.4`。タグ push でリリースワークフローが
   始まります
4. ワークフローの実行を最後まで見届ける（gao／browser の全ジョブと
   publish が成功）。Node.js 20 非推奨のアノテーションは無害です
5. 公開された Release を確認する: アセット13件、`checksums.txt` が
   12行あること
6. 自動生成ノートを二言語のキュレーション版に差し替え（上記参照）、
   読み戻して確認する
7. インストールのスモークテスト: 版数なしで `install.sh` を実行し、
   新版が入り `asagao version` が新版を表示することを確認する
8. リリース用 Issue（v0.0.3 では Issue #445）に Release の URL を
   コメントする。Issue を閉じるかはメンテナの判断

Windows 向けの手動経路として `just release-windows <版>`
（`scripts/release-windows.ps1`）もあり、Windows 実機でブラウザ版を
ネイティブビルドして既存の Release へアップロードします。通常は
ワークフローで不要ですが、Windows ビルドだけを手で作り直す場合に
使えます。

## リリース履歴

| 版 | 日付 (UTC) | 前版からのコミット数 | 備考 |
|---|---|---|---|
| v0.0.1 | 2026-12-03 | — | 最初の公開リリース。`asagao` / `gao` の命名確定に伴い、同日中にアセット名を差し替え |
| v0.0.2 | 2026-12-04 | 227 | モジュール名を `github.com/kujirahand/asagao-browser` へ変更（`go install` 対応）、Canvas 2D、`position`、フォント基盤 |
| v0.0.3 | 2026-12-06 | 166 | タブ、KIOSK モード、スタートページ、MutationObserver / IntersectionObserver、プライベートネットワーク遮断、ISA baseline 修正（#433）。ワークフロー run 47591479341 が全ジョブ成功、Issue #445 で管理 |
