# コマンドガイド

[English](command.md)

## ブラウザウィンドウを開く（asagao）

```sh
asagao                      # スタートページでブラウザウィンドウを開く
asagao https://example.com/ # ページを直接開く
asagao browser page.html    # 明示的な形式
```

- `asagao` を引数なしで実行すると、組み込みのスタートページ
  （`asagao:start`）でブラウザウィンドウが開きます。スタートページ
  からはブックマークと履歴のページへ移動できます。スタートページは
  ビューア自身が生成するので、どの作業フォルダからでも開けます。
- `gao` ビルドはコマンドライン専用です。引数なしでは使い方を表示
  して終了コード 2 で終わります。
- ビューアの内部ページ（`asagao:start`、`asagao:bookmarks`、
  `asagao:history`）の一覧は
  [scheme-asagao-ja.md](scheme-asagao-ja.md) にあります。

## 文字サイズと行間

≡メニューの「文字サイズ…」を選ぶと、ページの文字サイズと行間を変えるパネルが開きます。

- どちらもページ本来の値の 50%〜200% を 10% 刻みで指定します。スライダーか、`+`（大きく）と `-`（小さく）のボタンで変え、「元のサイズ」で 100% に戻します。
- 拡大するのは文字だけです。`em` で指定した長さは文字に合わせて変わりますが、画像や、`px`・`rem` で指定した長さは変わりません。
- 設定はすべてのタブに効き、ブラウザを閉じると元に戻ります。PDF・PNG での保存には影響しません。

## KIOSK モード

`asagao browser-kiosk [URL|file]` でウィンドウをフルスクリーン表示し、タブバー・ツールバー・ブラウザのスクロールバーを隠します。URL やファイルを省略するとスタートページが開きます。Esc キーを押すとブラウザが終了します。通常の起動でもこのモードを使うには、ブラウザの `config.toml` に次の設定を追加します。

```toml
[browser]
mode = "kiosk"
```

## ヘッドレス描画（asagao render）

```sh
asagao render page.html                         # page.png（2 倍スケール）
asagao render -i page.html                      # -i は位置引数と同じ
asagao render https://example.com/ -o out.png
asagao render page.html -o out.svg              # 文字列ごとに <text>
asagao render page.html -format svg -svg-text outline -o out.svg
asagao render page.html -format text -o -       # アイテム一覧を標準出力へ
asagao render page.html -format json -debug     # 詳細付きの page.json
asagao render page.html -format dom -o -        # スクリプト実行後の DOM
asagao render page.html -format structured -o - # title・OpenGraph・JSON-LD などを JSON で
asagao render page.html -format markdown -o -   # ページ本文を Markdown で
asagao render page.html -nojs -o out.png        # スクリプトを実行しない
asagao render -wait-selector '.loaded' page.html # 要素が現れるまで待つ
asagao render -wait-script 'window.ready' page.html # JS 式が真になるまで待つ
asagao render -wait-ms 500 page.html            # 指定ミリ秒待つ
asagao render -script 'document.title = "x"' page.html   # 自分のJSをページで実行
asagao render -script-file setup.js page.html   # ファイルからも指定できる
```

- 入力はローカルファイルか http/https の URL です。URL はビューアと同じ
  ローダー（永続クッキーと HTTP キャッシュ）で読み込み、ダウンロードに
  失敗したサブリソースは標準エラーに `RESOURCE FAILED <url>` と出します。取得数の上限のため取得しなかった
  サブリソースは、別に `RESOURCE SKIPPED <url>` として報告します。
  クッキー、キャッシュ、Web Storage はビューアと共有で、ページからは
  ビューアと同じプロファイルに読み書きすることになります。
- `-format` は `png`（既定）、`svg`、`text`、`dom`、`json`、`structured`、
  `markdown` です。省略時は `-o` の拡張子で決まります（`.svg`、`.txt`、
  `.html`、`.json`、`.md`、`.markdown`）。`-o` を省略すると入力名から
  決まる名前（`page.png`、`page.svg`、`page.txt`、`page.json`、
  `page.dom.html`、`page.structured.json`、`page.md`）になり、`-o -` は
  標準出力へ書きます。
  `-format structured` は、ページの title・lang・description・canonical URL・
  author・keywords・Open Graph と Twitter のタグ・その他の meta タグ・
  links（スタイルシートは除く）・JSON-LD ブロック（不正なブロックは
  `jsonLdErrors`）を1つの JSON オブジェクトにして出力します。拡張子 `.json` は
  従来どおり `json`（描画アイテム）を選び、`structured` にはならないので、
  `-format structured` で指定してください。
  `-format markdown`（別名 `md`）は、ページ本文を GitHub Flavored
  Markdown で出力します。見出し・リスト（タスクリストを含む）・表・
  リンク・画像・コードブロック・ボタンの文字を保持し、スクリプト・
  スタイル・その他のフォーム部品は落とします。本文抽出の推測はせず
  body 全体を変換しますが、描画幅で CSS により非表示
  （`display: none`、`visibility: hidden`）の内容は出力しません。
  閉じた `<details>` の中身は出力します。文字のないリンクには
  `aria-label` か `title` をラベルとして使います。リンクと画像の
  参照は、URL 入力では絶対 URL に解決し、ローダーがダウンロードした
  ものは元の URL で示します。Markdown 入力のときの既定の出力名は
  `<name>.page.md` で、入力を上書きしません。
  複数ページ（png、svg）は `name-1.png`、`name-2.png`、… に書き出し、
  標準出力には出せません。png で1枚のビットマップに収まらないほど
  背の高いページは、横帯に分割して同じ形式で複数ファイルに書き出します。
- ページをパースしたあと、スクリプトエンジンを 50ms ごとに確認し、
  実行中のジョブがなく、`-settle`（既定 300ms）の間、ドキュメントを
  変更したスクリプトのジョブ（タイマー、イベント、fetch のコールバック、
  キュー済みタスク）が一度も完了しなければ完了とみなします。何も変更
  しない周期タイマーは静穏を妨げません（Issue #757）。`-timeout`（既定 10 秒）は取得・初期
  スクリプト・静穏待ち・描画を含む全体の時間予算として働きます（Issue #706）。
  取得や描画が `-timeout` を超過した場合はエラー終了します。既定の静穏待ち
  中に期限へ達してもスクリプトが動き続けていれば、実行中のスクリプトを中断
  して警告を出し、その時点の状態で描画します。なお、`-settle` より遅く
  発火するタイマーは従来どおり取りこぼすため、そういうページでは `-settle`
  を長くしてください。
- 明示的な待機条件（`asagao query` でも使えます、Issue #650）は、
  いずれかを指定すると既定の落ち着き待ち（`-settle`）の代わりに使われます:
  - `-wait-selector <CSS>` は、指定した CSS セレクタ（`querySelector` と
    同じ文法）に一致する要素が少なくとも 1 つ現れるまで待ちます。
    JavaScript が無効なときは静的な DOM を 1 回だけ確認し、一致しなければ
    即座にエラーになります。
  - `-wait-script <JS>` は、JavaScript 式を 50ms ごとに評価し、結果が
    真（truthy）になるまで待ちます（JavaScript が必要で、`-nojs` や
    `asagao_js` タグなしビルドではエラーになり、JS 例外でも即座に中断します）。
  - `-wait-ms <ミリ秒>` は、指定したミリ秒だけ待機します。
  - `-wait-timeout <時間>` は、`-wait-selector` と `-wait-script` の
    タイムアウトを指定します（既定は `-timeout`）。既定の落ち着き待ちとは
    異なり、明示的な待機条件がタイムアウトするとエラー終了します。
  複数を組み合わせた場合は、`-wait-selector` → `-wait-script`（タイムアウトを
  共有）→ `-wait-ms` の順に評価します。
- `-script <code>` と `-script-file <path>` は、ページが落ち着いた後・
  描画の前に、自分の JavaScript をページの文脈で実行します。出力には
  その変更が反映されます。どちらも繰り返し指定でき、指定順に実行します。
  最後のスクリプトの戻り値は標準エラーに `SCRIPT RESULT <値>` と出します。
  スクリプトエラーでは終了コード 1 で止まり、対象スクリプト名も出します。
  注入コードは利用者自身のもので、ページのスクリプトと同じ権限
  （DOM・fetch 等。jswani にはファイルアクセスはありません）で動きます。
  どちらのフラグも JavaScript が必要で、`-nojs` や `asagao_js` タグなし
  ビルドではエラーになります。
- `-scale` は PNG のスケールです（既定 2、つまり 144 dpi）。`-svg-text` は
  `text`（既定。`<text>` 要素で、選択できますがフォントに依存します）か
  `outline`（どこでも同じ見た目になるグリフのパス）です。SVG ではカラー
  絵文字も通常のグリフとして描き、ページの背景は常に白です。
- `-debug` を付けると、SVG の各アイテムを `<g data-item-index
  data-item-type>`（文字には `data-text` も）で包み、text と JSON の一覧
  にはアイテムのフォームコントロールなどの詳細を加えます。アイテムの
  元のソース行と要素パスは、SVG では `data-src-line` と `data-node-path`、
  text 一覧では `@L<行> <パス>`、JSON では `source`（常に出力）として出ます。
  アイテムの主なプロパティ（`color` や `background-color` など）を決めた
  CSS 宣言が分かる場合は、その由来（セレクタ・シート・行）も JSON の
  `source.css` と `-debug` 時の text 一覧の `(css: ...)` に出ます。
- ページはビューアと同じく、1 枚の連続したページとしてレイアウトします。
- `-verbose`（`asagao query` でも使えます）を付けると、デバッグ情報を標準
  エラーに出します。入力・形式・出力先、メイン文書（URL・ステータス・
  サイズ）と各サブリソース（成功・失敗）の取得、JavaScript のコンソール
  メッセージすべて、settle 警告、処理時間です。`asagao query` は入力、
  取得ログ、JavaScript のコンソールメッセージ（全レベル）、処理時間を
  出します。付けない場合は `console.error` のメッセージだけを
  `console.error: <テキスト>` の形で出します。
- ページ分割の経路（PDF とページ分割の PNG/SVG）の `-verbose` はフォント
  情報が中心で、取得のデバッグログを出すのは連続経路（`asagao render` の
  png/svg/text/dom/json/structured/markdown と `asagao query`）だけです。
- `-profile`（連続経路のみ）を付けると、読み込み内訳を標準エラーに出し
  ます。全体時間に続いて、取得、HTMLパース、CSS、JS実行（静止待ちを
  含む）、レイアウト（初回のフォントセット読み込みを含む）、描画の各
  フェーズを長い順に割合付きで出し、内訳としてテキスト計測・画像デコード・
  静穏待ち（`settle`）の小計と、残りの「その他」を出します。
  最適化する前にボトルネックを見るためのものです（Issue #627、#706）。
  付けない場合は計測も出力も行いません。なおフェーズ時間は重なる
  ことがあります。ジオメトリを問い合わせるスクリプトは JS実行の
  内側でレイアウトを引き起こすため、JS の重いページでは割合の合計が
  100% を超える場合があります。
  `-profile` はフェーズの後にイベントカウンタも出します
  （`count <名前>: <回数>`、Issue #658、#706）。最終レイアウトと JS ジオメトリ
  経由のレイアウトの回数（`layout.finalPasses`、`layout.geometryPasses`）、
  ジオメトリキャッシュのヒット/ミス（`geometry.cacheHit`、
  `geometry.cacheMiss`）、レイアウトの計測ヘルパーの呼び出し回数
  （`layout.contentWidths`、`layout.scratch`、`layout.flexMeasure`、
  `layout.atomicBoxOf`、`layout.paragraphs`）、種別ごとのスクリプトジョブ
  回数・ミリ秒（`script.job.<kind>`、`script.jobMs.<kind>`）、セッションの
  `Sync`/`Close` 待ちミリ秒（`script.syncWaitMs`、`script.closeWaitMs`）、
  テキストの呼び出し回数（`text.advance`、`text.measureMiss`）、DOM ノード数
  （`dom.nodes`）です。
  テキスト計測の小計は 1 文字ごとではなく粗い単位（レイアウトの段落処理
  1 回、計測キャッシュのミス 1 回、行分割 1 回）で計ります。入れ子に
  なった場合は最も外側の単位だけを 1 回計上し、二重計上しません。
- `-cpuprofile ファイル`（Issue #658）を付けると、実行の Go CPU
  プロファイル（`runtime/pprof`）をそのファイルに書き出します。
  `go tool pprof ファイル` で読めます。`-profile` とは独立で、付けない
  場合は何もしません。実行中に SIGINT または SIGTERM（Ctrl-C や
  ベンチマークスクリプトのタイムアウト）を受けると、プロファイルを
  止めてファイルを残し、`-profile` 指定時は内訳も出力して、終了
  ステータス 130（SIGINT）または 143（SIGTERM）で終了します。

### 色付きのコンソール出力

エラーは赤、警告（`warning:`、`RESOURCE SKIPPED`）は黄、`-verbose` の
デバッグ行は灰色で表示し、端末で見分けやすくします。文言は変わりません。
色が付くのは出力先が端末のときだけです。`NO_COLOR`（値は何でも可）や
`TERM=dumb` で無効になり、パイプやファイルへの出力に色は付きません。
Windows では、コンソールが ANSI エスケープシーケンスを受け付けるとき
（仮想端末処理が有効、または有効にできたとき）だけ色が付きます。

ページ分割の変換でも `-paged -format svg` で SVG を書き出せます
（1 ページ 1 ファイルで `out-1.svg`、`out-2.svg`、…。1 ページだけなら
`out.svg`）。ライブラリには `html2pdf.ConvertSVG` があります。

## JavaScriptからブラウザを操作する（gao run）

`gao run script.js [引数...]` は、自分の JavaScript プログラムを実行し、Selenium 風の API でヘッドレスタブを操作できる機能です。Node.js も外部ブラウザも要りません（Issue #287）。スクリプトはページ用とは別の専用 JavaScript ランタイムで動き、ページ側のスクリプトからドライバのグローバルが見えることはありません。

```sh
gao run examples/drive/login.js https://example.test/login
gao run -e "console.log(3+5)"   # 8 と表示: ファイルなしでコードを直接実行
```

`-e コード`（別名 `-eval`、繰り返し指定可）を使うと、プログラムはファイルではなくコマンドラインから渡されます。その場合、位置引数はスクリプトファイル名ではなく `asagao.args` になります。

```js
const url = asagao.args[0];              // スクリプト名の後の引数
driver.get(url);                         // 読み込み＋スクリプトの落ち着き待ち
driver.findElement(By.name("user")).sendKeys("alice");
driver.findElement(By.css("button[type=submit]")).click();  // 起きた遷移を追って完了まで待つ
driver.wait(until.urlContains("/home"), 5000);
const el = driver.wait(until.elementLocated(By.css(".welcome")), 5000);
console.log(el.getText());
driver.saveScreenshot("home.png");
driver.quit();
```

- メソッドは同期です。エラーは JavaScript のエラーとして投げられ、`name` は Selenium と同じ種類名（`NoSuchElementError`、`StaleElementReferenceError`、`TimeoutError`、`ElementNotInteractableError`、`JavascriptError`、`UnsupportedOperationError`）になります。未捕捉のエラーは終了コード 1 で、スタックを標準エラーに出します。
- ロケータは `By.css`、`By.id`、`By.name`、`By.className`、`By.tagName`、`By.linkText`、`By.partialLinkText`（XPath は対象外）。待ちは `driver.wait(条件, timeoutMs, メッセージ?)` で、`until.*` の条件か自作の関数を渡せます。要素ハンドルは Selenium と同じく、ページ全体の読み込みが起きると古くなります。
- `driver.executeScript(src, ...args)` はページ内でコードを実行し、JSON 往復した結果を返します。`driver.navigate()` で `back()` / `forward()` / `refresh()`、`driver.manage().setTimeouts({implicit, pageLoad, script})` で待ち時間の設定（暗黙の待ちは既定 0）ができます。
- 既定では使い捨てプロファイルを使います。Cookie・HTTP キャッシュ・Web Storage は一時ディレクトリに置かれ、終了時に削除されるため、普段のプロファイルには触れません。`-profile dir` を指定するとそのディレクトリに保持します。
- API の全一覧は [driver-ja.md](driver-ja.md) にあります。実行できるサンプルは `examples/drive/` にあります。

## Seleniumからブラウザを操作する（gao serve）

`gao serve` は W3C WebDriver プロトコルのサブセットを話す HTTP サーバーで、既存の Selenium クライアントからヘッドレスのアサガオタブをリモート操作できます。専用クライアントを書く必要はありません（Issue #287 段階2）。

```sh
gao serve   # 127.0.0.1:9515 で待ち受け、アクセストークンを標準エラーに表示
```

```python
# Python selenium を gao serve に向ける（Seleniumはヘッダーを付けられないため、
# トークンは /wd/<token> のパスプレフィックスで渡す）
from selenium import webdriver
from selenium.webdriver.common.by import By

options = webdriver.ChromeOptions()
driver = webdriver.Remote(
    command_executor="http://127.0.0.1:9515/wd/<token>", options=options)
driver.get("https://example.test/login")
driver.find_element(By.NAME, "user").send_keys("alice")
driver.find_element(By.CSS_SELECTOR, "button[type=submit]").click()
print(driver.title)
driver.quit()
```

- 実クライアントでエンドツーエンドに検証済みです。Node.js の selenium-webdriver と Python の selenium の両方で、ログインシナリオ（フォーム入力→送信→遷移先ページ到達）を通しました。
- 対応範囲: セッション、遷移、要素の検索と操作、同期 `executeScript`、スクリーンショット、ページソース、タイムアウト、Cookie。未対応: XPath、`switchTo`（アラート・フレーム・ウィンドウ）、非同期スクリプト実行。
- 既定は localhost のみ（それ以外へは `-allow-remote`＋警告が必要）。すべての要求にトークンが必要で、同時セッションは1つだけ。要素参照は Selenium と同じくページ読み込みで古くなります。詳細は [driver-ja.md](driver-ja.md) にあります。

## AI エージェントから操作する（gao mcp）

`gao mcp` は、ヘッドレスのアサガオのタブ 1 枚を stdio（改行区切りの JSON-RPC 2.0）で操作できるローカルの Model Context Protocol (MCP) サーバーです（Issue #648）。

```sh
gao mcp                        # 一時プロファイルで stdio MCP サーバーを起動
gao mcp -profile ./prof        # Cookie・キャッシュ・Web Storage を ./prof に保持
gao mcp -allow-file            # navigate / type でのローカルファイルも許可
```

- 遷移（`navigate` / `back` / `forward` / `reload`）、操作（`click` / `type` / `evaluate`）、抽出（`BoxGeometry` のレイアウト座標付き `query` / `text` / `markdown` / `page_source` / `structured`）、描画（PNG 画像または SVG テキストの `screenshot`）のツールを提供します。
- プロファイルの扱いは `gao run` と同じです（`-profile` 未指定時は終了時に削除される一時ディレクトリ）。既定では `http://` と `https://` の URL のみ受け付けます。ツール一覧とクライアント設定は [mcp-ja.md](mcp-ja.md) にあります。

## 仕組み

- HTML/CSS のレイアウトエンジンは html2pdf-go で、このリポジトリの
  土台として含んでいます（Go の `internal` パッケージ規則のため、
  ブラウザ側のコードはエンジンと同じモジュールに置く必要があります。
  エンジンの更新は upstream から取り込みます）。将来 html2pdf-go に
  レイアウト結果の公開 API ができれば、このリポジトリは UI だけの
  小さな構成に分離できます。
- `internal/giobackend` が、レイアウト済みのページ（文字・箱・線・画像）を
  Gio の描画オペレーションに翻訳します。
- `internal/viewer` がビューア本体です。ページ表示、スクロール、
  リンククリックの処理を担当します。
