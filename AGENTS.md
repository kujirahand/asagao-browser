# AGENTS.md

このリポジトリで作業する AI エージェント（および開発者）向けの作業ルールです。
迷ったらこのファイルに従ってください。ユーザーからその場で別の指示があった場合は、そちらを優先します。

## プロジェクト概要

- `asagao-browser` は Go で実装する実験的なブラウザです。HTML/CSS の表示、任意ビルドの JavaScript、PDF/PNG 出力に対応します。
- HTML/CSS レイアウトと PDF 出力には、同じモジュールに含まれる html2pdf-go エンジンを使います。ルートパッケージは変換 API を公開し、エンジンの内部実装は `internal/` に置きます。

## ドキュメントの二言語ルール（最重要）

ドキュメントは英語版と日本語版をペアで管理します。**片方だけを変更・追加して終えることは禁止です。**

### 対象と命名規則

| 英語版（無印） | 日本語版（`-ja`） |
|---|---|
| `README.md` | `README-ja.md` |
| `docs/<名前>.md` | `docs/<名前>-ja.md` |

- 無印が英語版、`-ja` が付いたものが日本語版です。
- 現在のペア: `README.md` / `README-ja.md`、`docs/building-a-browser.md` / `docs/building-a-browser-ja.md`、`docs/architecture.md` / `docs/architecture-ja.md`、`docs/reference.md` / `docs/reference-ja.md`、`docs/unsupported.md` / `docs/unsupported-ja.md`、`docs/tutorial.md` / `docs/tutorial-ja.md`、`docs/markdown.md` / `docs/markdown-ja.md`、`docs/library.md` / `docs/library-ja.md`、`docs/development.md` / `docs/development-ja.md`、`docs/faq.md` / `docs/faq-ja.md`（索引）とトピック別の `docs/faq-<topic>.md` / `docs/faq-<topic>-ja.md`、`docs/dev-http_requests.md` / `docs/dev-http_requests-ja.md`（開発ノート: HTTP リクエスト経路の一覧）、`docs/dev-releases.md` / `docs/dev-releases-ja.md`（開発ノート: リリースのビルドと公開の仕組み）、`docs/dev-layout-comparison.md` / `docs/dev-layout-comparison-ja.md`（開発ノート: Chrome とのレイアウト比較）、`docs/docker.md` / `docs/docker-ja.md`（Docker でのレンダリング）、`docs/build.md` / `docs/build-ja.md`（ビルド方法）、`docs/binary_size.md` / `docs/binary_size-ja.md`（バイナリサイズのメモ）、`docs/benchmark.md` / `docs/benchmark-ja.md`（Chromeとのベンチマーク比較、Issue #651）、`docs/command.md` / `docs/command-ja.md`（コマンドガイド）、`docs/driver.md` / `docs/driver-ja.md`（`gao run` のドライバ API）、`docs/selenium-webdriver.md` / `docs/selenium-webdriver-ja.md`（`gao serve` の Selenium/WebDriver ガイド）、`docs/scheme-asagao.md` / `docs/scheme-asagao-ja.md`（`asagao:` スキームの内部ページ一覧）、`docs/cdp.md` / `docs/cdp-ja.md`（`gao cdp` の Chrome DevTools Protocol サポート）、`docs/mcp.md` / `docs/mcp-ja.md`（`gao mcp` の Model Context Protocol サポート）

### ドキュメントの同時更新ルール

1. **`README.md` と `README-ja.md` は同時に更新すること。** 片方に加えた変更（チュートリアル、使い方、オプション、リンクなど）は、同じ変更の中で必ずもう片方にも反映する。
2. **`docs/*.md` と `docs/*-ja.md` は同時に作成・更新すること。** `docs/` に新しいドキュメントを作るときは、英語版と日本語版の両方を最初から作る。既存ドキュメントを直すときも両方を直す。
3. **内容は一致させること。** 英語版と日本語版で、見出し構成、記載する事実、コード例、コマンド、数値、対応表の中身が食い違ってはいけない。言語だけが違う状態を保つ。どちらか一方にしか書いていない情報があってはいけない。

## フォルダ構造と役割

| パス | 役割 |
|---|---|
| `html2pdf.go` | 公開 API。`Convert` / `ConvertFile` / `Options` の定義と、変換パイプラインの入口 |
| `markdown.go` | Markdown 変換の公開 API。`MarkdownToHTML` / `ConvertMarkdown` / `ConvertMarkdownFile` / `DefaultMarkdownCSS` |
| `tests/` | ルートパッケージ `html2pdf` のテスト一式（公開 API および `internal/pagesetup` / `internal/mdhtml` のテスト） |
| `cmd/asagao/` | 統合コマンドの入口。ブラウザ版はコマンド名 `asagao`、コマンドライン専用ビルドは同じソースを browser タグなし（JavaScript は含む）でビルドしてコマンド名 `gao` とする。usage・version・エラー接頭辞のコマンド名は argv[0] から決まる。サブコマンド `browser` / `render` / `lint` / `version` / `help` へ振り分け、`asagao URL|file` は browser の短縮形。引数なしの `asagao` はスタートページでブラウザを開き、`gao` は usage を出す（Issue #405）`render.go` の renderPipeline が render の出力形式と入力種別から担当パッケージ（rendercmd / htmlcmd / mdcmd）を決める。旧コマンド（html2pdf / md2pdf / asagao-render / asagao-lint / asagao-browser）は Issue #158 で廃止 |
| `internal/cli/htmlcmd/` | `asagao render` のページ分割変換（HTML 入力、`Run(args, stdout, stderr) int`）。フラグはライブラリの `Options` に対応させる |
| `internal/cli/mdcmd/` | `asagao render` のページ分割変換（Markdown 入力）。htmlcmd と同じフラグに `-css` を加えたもの |
| `internal/cli/rendercmd/` | `asagao render` のヘッドレス描画（browser タグなし。JavaScript は `asagao_js` タグで有効、`-nojs` / `-js=false` で実行時にも切れる）。ページ（ファイルまたは URL）を読み込み、スクリプトを実行して落ち着くまで待ち、png / svg / text / dom / json / structured（ページのメタデータを JSON で。`.json` 拡張子の自動判定は従来どおり json）/ markdown（本文を Markdown で）で出力する。`-i` で入力指定も可。URL の読み込みはビューアと同じ netload を使う。`dump.go` はアイテム一覧の text / JSON ダンプ |
| `internal/cli/lintcmd/` | `asagao lint`（browser タグ・JavaScript タグなし）。ファイルまたは URL（複数可）を読み、アサガオで正しく表示できない点を text / json で出力する。入力種別は拡張子（なければ内容）で HTML / CSS / SVG を判定。error が 1 件でもあれば終了コード 1、`-strict` では warning も対象、引数エラーは 2。ルール設定は `-config` またはカレントディレクトリの `.asagaolint.json`（code ごとに off / warning / error と strict を指定する JSON、`internal/lint` の Config）。URL の読み込みは rendercmd と同じ netload |
| `internal/browser/` | ビューアとヘッドレスで共有する遷移・送信の仕組み（Issue #287）。`SubmitRequest`（フォーム送信の組み立て、`ErrUnsupportedSubmit`）、`NewLoader` / `WaitSettle`、ヘッドレスの1タブ `Tab`（Navigate・世代管理・履歴・Activate・ElementBox・ScreenshotPNG） |
| `internal/driver/` | プロトコル非依存の Selenium 風ドライバ API（Issue #287 段階1）。`Driver` / `Element` / `Locator`（By.css/id/name/className/tagName/linkText/partialLinkText）/ `Wait` と `until.*`、Selenium と同名のエラー型。`jsbind/` は制御用スクリプト専用の別 jswani ランタイムへの結合（`asagao_js` タグ、ページ側ランタイムとは分離） |
| `internal/cli/runcmd/` | `gao run script.js [args...]`（Issue #287 段階1）と `gao run -e コード [引数...]`（Issue #319、繰り返し可の `-e`/`-eval` で即時実行し、位置引数は `asagao.args` になる）。利用者の JS プログラムから `internal/driver` でヘッドレス操作する。既定は一時プロファイル（終了時削除）、`-profile` 指定時のみ永続。`-visible`（Issue #305）は browser タグ時のみ有効で、操作中のタブを観察専用ウィンドウに表示する（`visible.go`、タグなしは `visible_stub.go` がエラーにする）。`Run(args, stdout, stderr) int` |
| `internal/cli/servecmd/` | `gao serve`（Issue #287 段階2）。W3C WebDriver サブセットの HTTP サーバーで、`internal/driver` の薄い皮として Selenium クライアントからリモート操作する。既定は 127.0.0.1:9515 バインド＋起動時生成トークン必須（Bearer ヘッダーか `/wd/<token>` パス）、Origin 拒否・Host 検査・CORS なし、セッションは1つまで。プロファイルの扱いは runcmd と同じ。`Run(args, stdout, stderr) int` |
| `internal/cli/cdpcmd/` | `gao cdp`（Issue #448）。Chrome DevTools Protocol (CDP) の最小セットを WebSocket で提供する。`internal/driver` の薄い皮で、servecmd と同じ作り（既定は 127.0.0.1:9222 バインド＋起動時生成トークン必須、Origin 拒否・Host 検査・CORS なし、単一タブ）。HTTP は `/json/version` / `/json/list` / `/json/new` / `/json/activate` / `/json/close`、WebSocket は `/devtools/page/<id>` と `/devtools/browser/<id>`（どちらも同じタブを操作、flatten セッション対応、sessionId はすべて同じタブへ）。認証は Bearer ヘッダー、`/cdp/<token>` パス、WebSocket のみ `?token=` クエリも可。`server.go` が HTTP/WS と認証、`methods.go` がメソッド（Browser/Target/Page/Runtime/DOM と `*.enable` / `*.disable`）、`objects.go` がページ側オブジェクトレジストリ（Runtime の objectId 往復と awaitPromise）、`cdpcmd.go` が `Run(args, stdout, stderr) int`。対応メソッドと未対応範囲は docs/cdp 参照。テストは `asagao_js` タグ付き |
| `internal/cli/mcpcmd/` | `gao mcp`（Issue #648）。AI エージェント向けの Model Context Protocol (MCP) サーバーを stdio（改行区切り JSON-RPC 2.0）で提供する。`internal/driver` と `internal/browser` の共有クエリ（`BoxGeometry` 座標）・描画（PNG/SVG）・Markdown/テキスト/構造化メタデータ抽出を使う。既定は一時プロファイル（runcmd と同じ）かつ `http://`/`https://` のみ許可（`-allow-file` でローカルファイルも許可）。`mcpcmd.go` が `Run(args, stdin, stdout, stderr) int`、`protocol.go` が JSON-RPC 2.0 / MCP ライフサイクル、`tools.go` が各ツール実装。対応ツールと設定例は docs/mcp 参照 |
| `internal/cli/querycmd/` | `asagao query`（Issue #163）。ページを rendercmd と同じ経路で読み込み（JavaScript は `asagao_js` タグ、`-nojs` で切れる）、CSS セレクタ（css.CompileSelector）に一致する要素を JSON で出力する。各要素は属性・テキスト・outerHTML・行番号・要素パスと、レイアウトの BoxGeometry（要素の border box、Issue #528）を持つ。インライン要素にも行ごとの断片の和集合（padding・border 込み、Issue #529）が付く。BoxGeometry が付かない要素（内容のない空のインライン要素など）は、Item.Source のパス突き合わせで求めた描画アイテムの和集合にフォールバックする。終了コードは一致あり 0、一致なし 1、引数エラー 2 |
| `internal/html5libtest/` | html5lib-tests（`testdata/html5lib`）の網羅テスト。全ファイルに `html5lib` ビルドタグが付き、`just test-html5lib` でだけ走る（通常の `just check` には入らない）。tree construction は asagao の dom.Document が表示用の lossy 変換なので、dom.Parse が内部で使う x/net/html のツリー（html.Node）を html5lib 形式でダンプして `#document` と比較する。lint は各ケースの `#data` を `lint.CheckHTML` に通し、`#errors` の有無と Finding の有無の一致を見る。tokenizer は `html.NewTokenizer` の出力を html5lib の JSON 形式に正規化して比較する（errors は比較しない）。既知の失敗は `baseline.txt`（`<種別>:<ファイル>#<番号> <分類>`）に記録し、実績の失敗集合との完全一致を合否とする。`UPDATE_BASELINE=1` で再生成 |
| `internal/wpttest/` | WPT（web-platform-tests）testharness のサブセット網羅テスト（Issue #858、対象は `dom/traversal`／`dom/nodes`／`dom/events`、Issue #864 で拡大、Issue #900 で `dom/ranges`／`domparsing`／`dom/collections`／`dom/lists`／`dom/abort` の計測を追加、Issue #909 で `sanitizer-api` の計測を追加、Issue #908 で `dom/observable` の計測と `.any.js`／`.window.js` の実行を追加）。全ファイルに `wpt` ビルドタグが付き、`just test-wpt`（`asagao_js` タグ併用）でだけ走る（通常の `just check` には入らない）。対象テストは `testdata/wpt` に固定コミットから vendoring し、`testharnessreport.js` だけは結果回収用シムに差し替えて completion callback 経由で subtest 合否を集める。`.any.js`／`.window.js` は `wrapper.go` が WPT サーバーと同じ window 用 HTML ラッパーを生成して実行する（worker 版は対象外）。既知の失敗は領域ごとの baseline（`baseline.txt`／`baseline-nodes.txt`／`baseline-events.txt`／`baseline-ranges.txt`／`baseline-parsing.txt`／`baseline-collections.txt`／`baseline-lists.txt`／`baseline-abort.txt`／`baseline-sanitizer.txt`／`baseline-observable.txt`、`wpt:<ファイル>#<番号> <分類>`）に記録し、実績の失敗集合との完全一致を合否とする。`UPDATE_BASELINE=1` で再生成。`served.go` の `servedFiles` に挙げたファイルだけは `http://localhost:8000` の文書として動かし、プロセス内の Transport が `testdata/wpt` から応答する（`{{GET[...]}}` 置換と `trickle(dN)` の遅延に対応、ネットワークは使わない。Issue #907）。実行中にジョブ上限（壁時計／メモリ）が発火したファイルは照合から外して `resource-limit` として記録する（Issue #888） |
| `internal/lint/` | 互換性チェック本体。`CheckHTML`（ビューアと同じ dom→css→layout 経路を warn.Collector 付きで実行）、`CheckCSS`（最小文書に対するスタイル計算）、`CheckSVG`（XML 走査と svgimg による寸法・ラスタライズ確認）が、警告を `Finding`（file / line / col / severity / code / message / count）に変換する。行は復元できる場合に最初の出現箇所を指す（SVG は要素位置、html-attribute・画像は対象要素、CSS は最初の宣言。`position.go` の resolver が doc.Sheets とソース照合で復元し、結び付かない警告は 0 = 不明）。列は未対応で常に 0。JavaScript は実行しない |
| `internal/viewer/` | アサガオブラウザ本体（`browser` タグ付きファイルが実体、`Run(args) error`。タグなしでは run_stub.go が「含まれていない」エラーを返す）。Gio ウィンドウでページを表示し、リンク遷移と履歴を持つ。`selection.go` は本文のドラッグ選択・ハイライト・クリップボードへのコピーを扱う。`source_page.go` は `view-source:` のソース表示ページを生成する。`start_page.go` は引数なし起動時のスタートページ `asagao:start` を生成する（Issue #405）。`uifont.go` は UI クローム用のシェイパーを本文と同じ解決済みフォントで構築する。`keys.go` はキーの JS 転送と、End/Home/PageUp/PageDown/Space/矢印のキーボードスクロール、`wheel.go` はホイール1ノッチを約60dpへ換算するハンドラ（Issue #469）。`safearea_darwin.go` はフルスクリーン時に上端のセーフエリア（ノッチ帯）の高さを NSScreen から取得し、その分だけ描画を下げるために使う（macOS 以外は `safearea_other.go` が 0 を返す。Issue #316）。`contextmenu.go` はページ上の右クリックメニュー（コピー／新しいタブで開く／ソース表示／情報を表示）と情報パネル、`cssSelectorForNode` などの純粋関数を持つ（Issue #784） |
| `internal/viewer/tabs.go` | タブ（Issue #399）。タブ一覧 `tabSet`（追加・削除・切り替え）、タブバーの描画と入力、タブのショートカット、各タブの遷移処理（`browserState` のメソッド）、`about:blank` の生成 |
| `internal/viewer/console.go` | デバッグメニューから開く JavaScript コンソール。現在の文書のログとエラーを保持し、その文書のセッションで入力コードを実行する。ヘッダーのハンバーガーメニューから HTML／CSS のリント・ページ情報・レベルフィルタ（エラー／警告件数はヘッダーにも表示）・ログのコピー／保存（保存は `export.go`）・ログ消去を実行できる（リントの組み立ては `lint.go`）。リソースの読み込み失敗／スキップも `noteResourceIssues`（main.go）経由で記録される |
| `internal/viewer/textsize.go` | ≡メニューの「文字サイズ…」で開く、文字サイズと行間のパネル（Issue #997）。倍率は `giobackend.Viewport.Zoom`（`css.TextZoom`）としてレイアウトへ渡し、`css.Computed.Style` がカスケード後のスタイルの写しに掛ける。全タブ共通で保存はしない |
| `internal/viewer/prepare.go` | ページの最初の表示に必要な DOM の読み取り（部品・フォーム状態・遅延画像・要素の位置）を、読み込み時の `Session.Sync` 内で済ませて `apply` に渡す（Issue #1003）。UI スレッドの `apply` は DOM を読まず、`Sync` も呼ばない（ダイアログの応答待ちとデッドロックするため） |
| `internal/viewer/modal_wait.go` | ウィンドウのイベントループとフレームの受け渡し（`frameHost`）。UI の goroutine がスクリプトを待っている間に `alert` などのダイアログが開いたら、その場で小さなイベントループを回して応答を受け取る（`Session.SetHostWait`、Issue #1004）。UI 側の待ちとダイアログの待ち合いによるデッドロックを防ぐ |
| `internal/viewer/preview.go` | 読み込み途中のページのプレビュー表示（Issue #989）。netload の `Request.OnPartial`（`internal/netload/partial.go`）から届くスナップショットをスクリプトなしでレイアウトし、完成ページが届いたら差し替える。プレビュー中はテキスト欄を読み取り専用にし、フォーム送信と保存を無視する。`preview_anchor.go` は差し替え時に読んでいる位置を保つ |
| `internal/giobackend/` | レイアウト結果を Gio のベクター描画オペレーションへ変換するバックエンド。`editable.go` はプレーンテキスト編集部品を組み立て、`geometry_cache.go` は同一スクリプトジョブ内の座標計測を再利用する。`selection.go` は選択可能な描画テキストの位置と描画行をまとめ、ヒットテスト・選択矩形・コピー文字列を提供する |
| `internal/netload/` | http/https のページとサブリソース（CSS・画像）を取得し、ローカルファイルへ書き換えてエンジンで読める形にする |
| `internal/download/` | ダウンロード判定（`IsDownload`）・保存ファイル名の決定（`Filename`、サニタイズ込み）・保存先（`DefaultDir`）・ファイル保存（`Save`、同名は連番、上限 2GiB）を担う。通信はしない純粋なパッケージ（Issue #586）。netload が主文書応答の保存に使う |
| `internal/reqguard/` | HTTP リクエストの安全弁。同一GETの in-flight 合体、429 クールダウン、同一ホスト同時実行上限を担う RoundTripper ラッパー。netload と scripting の共有クライアントが使う |
| `internal/httpcache/` | HTTP キャッシュの方針だけを担う純粋関数（RFC 9111）。保存してよいか（`Storable`）、明示的な鮮度寿命（`Lifetime`）、保存済み応答が新鮮か（`Fresh`）を判定する。保存や通信はしない |
| `internal/cachestore/` | HTTP キャッシュのディスクストア。URL の sha256 をキーに `v1/xx/<hash>.entry` へ 1 エントリ 1 ファイル（マジック・メタデータ JSON・本文・本文長）で保存する。書き込みは一時ファイル→rename で原子的、読み出し時に長さ・マジック・URL を検証し、壊れていればミス扱い。Set-Cookie と hop-by-hop ヘッダーは保存しない。容量上限（既定 256MiB）を超えたら mtime の古い順に 90% まで削除する。保存してよいかの判断はしない（`internal/httpcache` が担う） |
| `internal/scripting/` | JavaScript 実行とブラウザ API の境界。通常ビルドでは無効、`asagao_js` タグ付きでは jswani を使用する。 `module_loader_jswani.go` は ES モジュールのローダー（ParseModule / Link / Evaluate、静的 import と動的 `import()` の取得・解決・レコードキャッシュ。Issue #440）、`importmap_jswani.go` は `<script type="importmap">` の `imports` 解決（`scopes` は未対応）、`selection_jswani.go` はスクリプト用の Selection（範囲を1件保持）を提供する。`domrange_jswani.go` は完全な Range 実装（境界点モデル、DOM 変更への境界点追従の各ステップ、Issue #866）で、NodeIterator と同じく JS 側に本体を置き、Go の変更経路からは docBinding のディスパッチャ経由で呼ぶ。`namespace_jswani.go` は DOM の名前空間モデル（qualified name の検証、Attr オブジェクト、`lookupNamespaceURI` 等の名前空間ルックアップ、Issue #866）で、要素・属性の名前空間情報は `internal/dom` の `Node.NS` / `Prefix` / `AttrNS` に保持する。`domparser_jswani.go` は `DOMParser`（`text/html` は `dom.Parse`、XML 系は `dom.ParseXML`、整形式エラー時は parsererror 文書、Issue #866）と `Document.parseHTMLUnsafe` / `Document.parseHTML`（options.sanitizer によるサニタイズ、Issue #953）、およびそれらと XHR の document 応答が共有するブラウジングコンテキストなし文書の構築（script は already started、Issue #907）、`xmlserializer_jswani.go` は `XMLSerializer`（DOM Parsing の XML シリアライズアルゴリズム、名前空間 fixup と `ns<番号>` の接頭辞生成込み、Issue #907）、`piattr_jswani.go` は処理命令の疑似属性（data の PseudoAtts 解釈と属性メソッド、属性変更は characterData 変更として通知）である。`htmlinsertion_jswani.go` は HTML 挿入メソッド（`setHTML` / `appendHTML` / `prependHTML` と `beforeHTML` / `afterHTML` / `replaceWithHTML`、各 `*Unsafe` 版。安全版は options.sanitizer（なければ既定設定）でサニタイズして unsafe な内容を必ず除き、スクリプトを実行しない。Unsafe 版は sanitizer 指定時のみサニタイズする（Issue #953）。挿入は insertChild、`setHTML` の子置換は innerHTML と共有の `replaceChildrenParsed` を通す。Issue #907）を担う。`streamhtml_jswani.go` はストリーミング挿入メソッド（`streamHTML` / `streamAppendHTML` / `streamPrependHTML` と `streamBeforeHTML` / `streamAfterHTML` / `streamReplaceWithHTML`、各 `*Unsafe` 版。`WritableStream` を返し、書き込みのたびに蓄積した入力を htmlInserter の parse で全体パースし直して、前回描画したノードと共通部分を保ったまま差分を反映する。サニタイズとスクリプトの規則は HTML 挿入メソッドと同じ。Issue #972）を担う。`framebridge_jswani.go` はフレームのサブセッションと親セッションの間の値共有ブリッジ（parent / top プロキシ、値の翻訳と前方呼び出し、Issue #881）、`fullyactive_jswani.go` は文書の fully active 判定と配送時のリスナースキップ（Issue #881）を担う。`anim_jswani.go` は CSS transition / animation のイベント生成（computed style の差分検出とセッション時計での発火、legacy な webkit 接頭辞リスナーの配送規則は events_jswani.go 側、Issue #896）を担う。`sanitizer_jswani.go` は Sanitizer API の `Sanitizer` インターフェース（設定の Go モデル `sanitizerConfig`、辞書の変換・canonicalize・妥当性検証、`get()` と各 modifier、`removeUnsafe`、組み込みの safe default / safe baseline 設定。後段のサニタイズ用に `sanitizerConfigFrom` で Sanitizer・辞書・"default" から設定のコピーを得る。Issue #953）を担う。`sanitize_jswani.go` はサニタイズの実行（パース済みツリーへの設定の適用。要素の除去／unwrap、属性・コメント・処理命令・javascript: URL の除去、除去で隣接したテキストの結合、options からの設定取得と安全版の removeUnsafe。Issue #953）で、`Document.parseHTML` / `parseHTMLUnsafe` と HTML 挿入メソッドが使う。`observable_jswani.go` は WICG Observable API（`Observable` / `Subscriber` / `EventTarget.prototype.when`。NodeIterator と同じく本体は JS 側に置き、signal・例外報告・リスナー・fully active 判定を Go の host オブジェクトで渡す。Issue #1011）、`abortsignal_jswani.go` は AbortSignal の状態（オブジェクト自身がシンボルで保持）と abort アルゴリズム・依存シグナル（`AbortSignal.any`）を担う。`trustedtypes_jswani.go` は Trusted Types（`trustedTypes` ファクトリ、ポリシー、TrustedHTML 等の文字列型と `TrustedHTMLParserOptions`、および `setHTML` 系・`Document.parseHTML` / `parseHTMLUnsafe`・レガシーシンク（innerHTML / outerHTML / insertAdjacentHTML / createContextualFragment）との連携。強制の有無は文書の `require-trusted-types-for 'script'` CSP meta で判定する。Issue #958）を担う。`just check-deps` は通常ビルドに jswani が入らないことを確認する。Canvas 2D（Issue #224）は `canvas2d_jswani.go`（状態・パス構築・テキスト・画像・ピクセル。ビットマップ描画エンジンで jswani 非依存）、`canvas2d_paint_jswani.go`（塗りの供給元・グラデーション・パターン・クリップ・影・合成の描画パイプライン）、`canvas_jswani.go`（getContext / ImageData / OffscreenCanvas などの JS 結合）、`canvas_path2d_jswani.go`（Path2D と SVG パス文字列の解析）で、描いたビットマップはジョブ終了時に PNG の data URI として `dom.CanvasBitmapAttr` 属性へ公開し、layout が `<img>` 相当として描く |
| `internal/history/` | 起動をまたいで残す閲覧履歴の保存領域（Issue #999）。`config.toml` と同じフォルダの `history.json`（0600、原子的・デバウンス付き保存、他プロセスの保存分とマージ）。件数の上限は `config.toml` の `[history] max_entries`（既定 1000、0 で記録しない）。ビューアの履歴ページ `asagao:history` が表示する。戻る・進むの履歴は `internal/nav` |
| `internal/nav/` | ブラウザのナビゲーション履歴を管理する |
| `internal/locale/` | Windows のユーザー表示言語を取得し、ビューアと JavaScript の言語判定に提供する |
| `internal/dom/` | HTML のパースと文書ツリーの構築。`canvas.go` は `<canvas>` の寸法（`CanvasSize`。既定 300×150）と、scripting が公開するビットマップ属性名（`CanvasBitmapAttr`。`Serialize` は出力しない）を持つ。`xml.go` は DOMParser 用の XML パーサー（`ParseXML`。名前空間解決・DOCTYPE／内部実体・CDATA・処理命令を保持し、整形式エラーは error を返す。結果は `Document.DocChildren` に文書レベルの子を順序どおり保持する）。`boguspi.go` は `<?...>` bogus comment 由来の処理命令の data を原文どおり復元する（x/net/html のトークナイザがコメント内の文字参照を展開してしまうため、原文を走査して対応付けする。Issue #866） |
| `internal/form/` | フォーム送信の entry list 構築と符号化（urlencoded / text/plain / multipart）。送信（ネットワーク）はしない。`state.go` は checkbox / radio のチェック状態モデル（`State`。初期状態は checked 属性、`Click` で反転／グループ排他、`Edits` で変更分だけを返す）で、ビューアから独立している。`range.go` は `input[type=range]` の値ロジック（`RangeSpec` による min / max / step の解釈、`Sanitize` のクランプとスナップ、`RangeValue` の既定値）で、layout・scripting・ビューアが共有する |
| `internal/svgimg/` | SVG 画像の検出・固有サイズ決定（width/height/viewBox）・ラスタライズ（oksvg/rasterx）。`<img>` と背景画像の読み込みで layout・render・raster・giobackend が使う |
| `internal/webstorage/` | Web Storage（localStorage / sessionStorage）の保存領域。オリジンごとの挿入順マップ（`Area`、上限 5MiB）を持ち、local は JSON ファイルへデバウンス付きで原子的に保存（0600）、session はメモリのみ。JS との結合は `internal/scripting` 側。IndexedDB のディスク保存は `internal/scripting/indexeddb_disk_jswani.go` が担当する |
| `internal/css/` | CSS のパース、セレクタ照合、カスケード、計算済みスタイルの生成。`supported.go` は警告用の対応一覧 |
| `internal/warn/` | 警告の集計とソート |
| `warn.go` | 警告の公開 API と収集処理 |
| `internal/layout/warn.go` | 最終レイアウトのグリフ欠落検査 |
| `internal/text/` | フォントの読み込み・選択・計測、文字列の折り返しと禁則処理。`emoji.go` は sbix のビットマップ（Apple Color Emoji）を読み、`emoji_colr.go` は COLR/CPAL v0 のレイヤー（Windows の Segoe UI Emoji）をラスタライズし、`emoji_cbdt.go` は CBDT/CBLC のビットマップ（Linux の Noto Color Emoji）を読む（画面表示と PNG 出力で使用）。`fontscan.go` はファミリー索引用に、フォントファイル全体を読まずに各フェイスの name / OS/2 だけを読む（Issue #635） |
| `internal/layout/` | ボックス生成、ブロック／テーブルレイアウト、ページ分割（ページネーション） |
| `internal/cliio/` | CLI 用の標準入力判定と入出力ジョブの計画 |
| `internal/clog/` | 色付きコンソールロガー（Issue #456）。Error=赤・Warn=黄・Info=無色・Debug=灰。出力先が端末（`*os.File` の ModeCharDevice）のときだけ色を付け、`NO_COLOR` と `TERM=dumb` で無効。Windows では仮想端末処理（VT）が有効、または有効化できたときだけ色を付ける（OS 依存部は `terminal_unix.go` / `terminal_windows.go`）。`JSConsoleHandler` は JS console の振り分け（error は常時、他は verbose 時）を render / query で共通化する。`New(w, color)` は色を明示、`NewAuto(w)` は自動判定。パイプやバッファへの出力は fmt.Fprintf と同一 |
| `internal/fontcfg/` | CLI 用のフォントフォルダ収集（`-font-dirs` → 環境変数 `HTML2PDF_FONT_DIRS` → OS 既定）。ライブラリは使わない |
| `internal/appconfig/` | ホスト（ビューアと CLI）用の `config.toml` 読み取り。パス解決と `[browser] user_agent` の取得、`ASAGAO_USER_AGENT` 環境変数との優先順位解決（Issue #393）。ライブラリは使わない |
| `internal/privnet/` | Private Network Access ガード（Issue #251）。公開オリジンのページからプライベート/ループバック宛リクエストを禁止し、ローカルページと config.toml の `[security] allow_private_network` 許可リストを例外とする。宛先は名前解決後の IP で判定（DNS rebinding 対策）。netload と scripting の両方から使われるため appconfig には依存せず、設定パス規則は appconfig.Path と同じものを複製している |
| `internal/proxycfg/` | プロキシ設定の解決と Transport 生成（Issue #369）。`ASAGAO_PROXY` 環境変数 ＞ `config.toml` の `[proxy] url` / `no_proxy`。未設定時は `http.DefaultTransport` をそのまま返す。netload と scripting の両方から使われるため appconfig には依存せず、設定パス規則は appconfig.Path と同じものを複製している |
| `internal/fontdefaults/` | OS × 言語の既定フォント表。`defaults.json`（`go:embed`、`profiles[os][lang][generic]` の候補リストと `fallbackFonts` / `packages`）を `Parse` で検証し、`Resolve` が `[fonts]` → os+lang → lang → os → global → fallback の順に汎用名ごとのファミリーを決める。`GenericKeys` が許可する汎用名の唯一の定義。標準ライブラリのみに依存し、`internal/text` / `internal/syslocale` は import しない。ビューアが `giobackend.Renderer.SetFontDefaults` 経由で使う |
| `internal/fontfetch/` | `internal/fontdefaults` のフォールバックフォントパッケージ（`defaults.json` の `download`）の取得・検証・展開・管理（Issue #340）。保存先は `os.UserCacheDir()/asagao-browser/fonts/<package-id>/`（`ASAGAO_CACHE_DIR` には従わない。ルート 0700・ファイル 0600）。取得元は defaults.json の固定 URL＋SHA-256 のみ（https 限定、リダイレクトも https で 5 回まで、全体 120 秒、プロキシは `ProxyFromEnvironment`。netload / cookie / reqguard は通さない）。サイズ上限（`Download.Size`＋絶対 64MiB）と全体 SHA-256 を流しながら検証し、一時ファイル→一時ディレクトリへ展開→全ファイルの SHA-256 検証→rename で原子的に配置、失敗時は `.tmp-*` を残さない。zip は `Files` に列挙された名前だけを zip エントリの base name で照合して JSON のキー名で書き出し（パス脱出・シンボリックリンク不可）。`<root>/.lock`（O_EXCL、10 分超は奪取、保持中は `ErrLocked`）で排他し、`state.json` に試行時刻・エラー・SHA-256・整合性失敗かを記録。`ShouldFetch` は検証済みなら false、同じ SHA-256 の整合性失敗なら false（ハッシュ更新時のみ再試行）、一時的失敗は 24 時間後に再試行。壊れた導入済みパッケージは削除して未導入扱い。標準ライブラリと `internal/fontdefaults` のみに依存。`Fetcher.Fetch` / `InstalledDir` / `InstalledDirs` / `ShouldFetch`、`ErrLocked` / `ErrIntegrity` |
| `internal/syslocale/` | UI 言語の判定。`Detect`（明示指定 → `LC_ALL` / `LC_CTYPE` / `LANG` → OS API）、`Normalize`（BCP 47 風タグへの正規化）、`Key`（表引き用キー）。ビューアの `config.toml` `[locale] language` と `internal/text` の言語判定が使う |
| `internal/filex/` | 文書が参照するローカルファイル（画像・スタイルシート・フレーム文書）を読む唯一の入口。既定では `BaseDir` の内側に閉じ込め（`os.OpenRoot`）、通常ファイルのみ・サイズ上限つきで読む。`AllowExternalFiles` で外部参照を許可する |
| `internal/raster/` | レイアウト結果を PNG 画像にラスタライズする（`-format png` / `ConvertPNG`）。PDF 経路とは独立 |
| `internal/svgout/` | レイアウト結果（`layout.Page` の Item 列）を SVG 文字列へ変換する（ページごとに 1 つ）。文字は `<text>` またはグリフのアウトライン（`<path>`）、画像は data URI 埋め込み（入力 SVG 画像は PNG にラスタライズ）。`Debug` で各アイテムを `data-item-index` / `data-item-type` 付きの `<g>` で包む。`internal/raster` の SVG 版で、`html2pdf.ConvertSVG` と `asagao render` が使う |
| `internal/datauri/` | `data:` URI のデコード（base64／パーセントエンコード）。`layout` と `render` が画像ソースとして使う（`Decode`、image 以外のメディアタイプは拒否）。`DecodeAny` はメディアタイプを問わず、`XMLHttpRequest` の `data:` URL 応答に使う（Issue #907） |
| `internal/pagesetup/` | ページサイズ・余白の解決とヘッダー／フッター帯の描画（`html2pdf.Options` のページ設定ロジック） |
| `internal/mdhtml/` | Markdown からレンダリング用 HTML 文書への変換（`<pre>` の空白保持やタスクリスト変換を含む） |
| `internal/htmlmd/` | HTML 文書（DOM）から GitHub Flavored Markdown への変換（Issue #649、`internal/mdhtml` の逆方向。変換は決定的で、class や id による本文推測はしない） |
| `internal/pagemeta/` | DOM から構造化メタデータ（title・meta・Open Graph・Twitter・links・JSON-LD）を固定スキーマの `Meta` として抽出する（Issue #649）。ツリーだけを読み、レイアウトも通信もしない。JSON-LD は `ScriptsInTree` で doc.Scripts かツリーかを切り替える。`asagao render -format structured` が使う |
| `internal/render/` | レイアウト結果を `internal/pdf` 経由で描画する |
| `internal/pdf/` | PDF の書き出し。オブジェクト、コンテンツストリーム、フォント（Type3 サブセット埋め込み）・画像の埋め込み |
| `docs/` | 設計ドキュメント。二言語ペアで置く（上記ルール参照）。`architecture` は設計とパイプライン、`reference` は対応する HTML 要素・CSS の仕様一覧、`markdown` は Markdown 変換（asagao render）の解説 |
| `examples/` | サンプル文書と使用例。`basic/` は最小の Go 使用例、`*.html` は変換サンプル（住所録、領収書、フォント見本など）、`sample.md` は Markdown 変換用のダミー Markdown 文書 |
| `sample/` | ブラウザで開くサンプル HTML と画像 |
| `assets/icon/` | アプリのアイコン（Issue #405）。デザイン原稿 `asagao.svg` と生成済みの `asagao.png`（Linux用）／`asagao.ico`（Windows用）／`asagao.icns`（macOS用）。生成は `scripts/make-icons.py`（Pillow）。Windows の埋め込みリソースは `cmd/asagao/resource_windows_{amd64,arm64}.syso`（rsrc で `.ico` から生成、アイコン変更時に再生成する） |
| `assets/linux/` | Linux 用のデスクトップエントリ `asagao.desktop`。ブラウザ版アーカイブにアイコンと一緒に同梱され、install.sh が `~/.local/share` へ配置する |
| `testdata/` | テスト・サンプル生成用の入力 HTML と素材（請求書 `invoice.html`、印影のダミー画像など）。`Dockerfile` は Issue #434 検証用イメージ（DejaVu のみ、`just docker-test` が `-f testdata/Dockerfile` でビルド） |
| `fonts/` | `just fonts` で取得する IPAex フォントの置き場。`README.md` 以外は git 管理対象外 |
| `out/` | 生成したサンプル PDF の出力先。git 管理対象外 |
| `bin/` | `just make` で生成する CLI バイナリの出力先。git 管理対象外 |
| `scripts/` | 開発・リリース用のシェルスクリプト。`build-release.sh [version] [all|gao|browser]` は、gao モードではコマンドライン専用ビルド（コマンド名 `gao`、JavaScript・WebSocket 有効、ブラウザなし）を 6 ターゲット（linux/darwin/windows × amd64/arm64）向けにクロスコンパイルし、browser モードではブラウザ版の asagao（コマンド名 `asagao`）を CGO の GUI バイナリのためクロスコンパイルせずホストプラットフォーム向けにネイティブビルドして、いずれもアーカイブ（`gao_*` / `asagao_*`）と `checksums.txt` を `dist/` に出力する（all が既定で両方）。ブラウザ版のリリースも JavaScript・WebSocket を有効にする。`install.sh`（Linux/macOS）と `install.ps1`（Windows）は、curl／irm 経由で最新リリースのブラウザビルド（`asagao_*` アーカイブ）を取得・SHA-256 検証・インストールする利用者向けインストーラで、`--uninstall`（install.ps1 は `-Uninstall`）でインストールしたものを削除し、`--purge` / `-Purge` を付けると利用者ごとの `asagao-browser` の設定・キャッシュも消す（Issue #798）。`release-windows.ps1` は Windows ネイティブ（CGO）でブラウザ版をビルドして指定バージョンの GitHub Release へアップロードし checksums.txt の該当行も更新する開発者向けスクリプトで、`just release-windows <version>` から呼ぶ。`make-app-bundle.sh <binary> <icns> <version> <output.app>` は macOS のアプリバンドルを組み立てる（Issue #405、build-release.sh の darwin 向けから呼ぶ）。`make-icons.py` はアイコンの PNG／ICO／ICNS を再生成する。`check-isa-level.sh <binary>` は x86-64 ELF の「x86 ISA needed」が baseline を超えていないことを確認するゲートで、`build-release.sh` の Linux amd64 ブラウザ版ビルドから呼ばれる（Issue #433）。`docker-test.sh` は Issue #434 検証用コンテナ内での確認スクリプトで、`just docker-test`（`testdata/Dockerfile`）から呼ばれる。`benchmark/` は Chrome (headless) とのメモリ・処理時間・バイナリサイズの比較ベンチマーク（`benchmark.py` と `fixtures/`、docs/benchmark 参照、Issue #651）。`layout-diff/` は Chrome とのレイアウト比較（Frozen DOM ジオメトリ差分、docs/dev-layout-comparison 参照）の一式で、`just frozen-diff <URL|ファイル>` から `frozen_diff.sh` が凍結・両エンジンの box 採取・差分までを通す |
| `.github/workflows/` | CI／リリース自動化。`test.yml` は PR と main への push で `just test` を実行する（フォント依存テストが空回りしないよう、Noto CJK・DejaVu・Liberation を入れてから実行）。`release.yml` は `v*` タグの push（または手動実行）で、CLI 成果物を ubuntu-latest でクロスコンパイルし、ブラウザ成果物を各プラットフォームのネイティブランナー（linux/darwin/windows × amd64/arm64 のマトリクス）でビルドして、publish ジョブが全アーカイブと `checksums.txt` を GitHub Release に添付する |
| `dist/` | リリース用アーカイブの出力先。git 管理対象外 |
| `justfile` | 開発用タスクランナーの定義（`test` / `check` / `build` / `build-asagao` / `build-gao` / `build_nojs` / `build-app` / `vet-browser` / `fonts` / `docker-test` など） |
| `Dockerfile` / `.dockerignore` | 実用の Docker イメージ定義（docs/docker 参照）。マルチステージで `gao`（ヘッドレス、JavaScript・WebSocket 有効）をビルドし、Noto CJK / Noto / DejaVu / Liberation を同梱した debian:bookworm-slim に載せる。ENTRYPOINT は `gao`、作業ディレクトリは `/work`。Issue #434 検証用イメージは `testdata/Dockerfile`。`.dockerignore` はローカル取得した IPAex フォントをイメージへ入れない |
| `README.md` / `README-ja.md` | 利用者向けの入口ドキュメント（英語／日本語）。必ず同時に更新する |
| `AGENTS.md` | 本ファイル。エージェント向け作業ルール |
| `LICENSE` | MIT ライセンス |

フォルダ構成は README には載せず、この表で管理します。新しいフォルダや主要ファイルを追加したら、この表を更新してください。

## 開発の進め方

- タスクは `just` を使う。`just test`（`go test ./...`）、`just check`（vet・test・依存確認）、`just build`（`asagao` と `gao` の両方を JavaScript・WebSocket 有効でビルド）、`just build-asagao`、`just build-gao`、`just build_nojs`、`just vet-browser`、`just fonts`（IPAex フォント取得）。
- 変更後は必ず `just check` を通す。ブラウザ本体の変更では `go test -tags browser ./internal/viewer`、`just test-race`、`just vet-browser` も実行し、表示に関わる変更では適切なサンプルをブラウザで開いて目視確認する。実行できない確認があれば理由を報告する。
- 対応範囲（HTML 要素・CSS）を変えたら、`docs/reference.md` と `docs/reference-ja.md` の両方に反映する。設計を変えたら `docs/architecture.md` と `docs/architecture-ja.md` の両方に反映する。

## データに関する注意

- **実在の請求書・領収書などの実データは絶対に取り込まないこと。** 本人の氏名・住所・口座・印影・金額などは入れない。
- テストやサンプルには、`testdata/` や `examples/` にあるダミー文書（構造は実物と同じでも、内容はすべて架空のもの）を使う。新しくサンプルを作るときも架空のデータで作る。
- フォントのバイナリはコミットしない（`fonts/` は `just fonts` で取得する）。

## コミット・PR

- PR は作成してよいが、マージはユーザーの承認を得てから行う。
- ドキュメントだけの変更でも、二言語ペアが揃っていることを PR の説明に書く。
