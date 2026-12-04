![asagao-browser](docs/logo-800.png)

# asagao-browser

[English README](README.md)

asagaoは、Go言語で書かれたミニブラウザです。 HTML・Markdown・SVGの表示に対応しています。

単なるWebブラウザとしても使えますが、任意のページを画像やPDFとして出力できます。

CSSクエリを指定することで、スクレイピングもできます。ほかにlinterとしても使えます。

pure Goだから、Chromium も WebView も使いません。 JSエンジン自体にも[goja](https://github.com/dop251/goja)を採用しています。

配布サイズ(gzip)は15MB以下です。 (Chromiumは170MB以上) ただし、asagaoがすべてのHTML/CSS/JSをサポートしているわけではありません。

## 現在の状態

動くもの:

- HTML/CSS/JSのレンダリングとスクリプト。
- HTMLパーサとlinterの信頼性: ブラウザ各社が使う共通テストスイート
  html5lib-tests / Web Platform Tests（Issue #166）で検証しており、
  全10,766件中、ツリー構築は94.5%（1,864/1,973件）、
  トークナイザは86.1%（5,871/6,820件）、linterは76.7%
  （1,514/1,973件）が一致します。残りの不一致は既知の失敗として
  ベースラインに記録し、新しい不一致が出たらテストが落ちる仕組みの
  ため、信頼度はかなり高くなっています（`just test-html5lib` で実行）。
- Markdownファイルを直接表示できます。
- フォームからGET/POSTの投稿。
- ベクター描画: 文字はグリフのアウトラインで描くので、ウィンドウの大きさによらずくっきり表示されます
- マウスホイールでのスクロール
- 本文をドラッグで選択し、Ctrl+C または Cmd+C でプレーンテキストとしてコピーできます。
  ダブルクリックで単語、トリプルクリックで表示行、Ctrl+A または Cmd+A で本文全体を選択できます。
  表示領域の端までドラッグすると選択を続けながらスクロールします。
  Esc キーを押すか、空白部分をクリックすると選択を解除します。
- クリックできるリンク: リンク先のページへ実際に遷移し
  （ローカル・Web どちらも）、ページ内 `#フラグメント` リンクは
    対象位置へジャンプ、Alt+Left で履歴を戻ります
- ネットワーク通信: http/https のページを、スタイルシートと画像
  ごと取得して表示します（SVG 画像はラスタライズして表示）
- クッキー（再起動後も保持）と、ディスク上の HTTP キャッシュ
- フォーム: 文字入力、チェックボックス、ラジオボタン、ドロップ
  ダウン、送信（multipart 含む）
- JavaScript は任意ビルドとして対応（下記）: DOM の読み書き
  （`innerHTML` 含む）、click / submit イベント、タイマー
  （`setTimeout` / `setInterval`）、動的に挿入されたスクリプト、
  `XMLHttpRequest` と `fetch`、`location`、Web Storage
  （`localStorage` はオリジンごとに永続化、`sessionStorage` は
  起動中のみ）、Web Crypto の基本部分（`getRandomValues`、
  `randomUUID`、`subtle.digest`）
- ツールバー: 「←」戻るボタン、「↻」更新ボタン、URL 入力欄（Enter
  で移動。ホスト名だけなら https:// を補います）、「☆/★」ブックマーク
  ボタン、「≡」メニュー（ブックマーク、履歴 > 一覧表示・戻る・進む・
  ページを更新、設定、保存 > PDFで保存・PNGで保存・テキストで保存、
  デバッグ > ソースコードを表示・コンソール）。ウィンドウのタイトルにはページの
  `<title>` または保存結果を表示します。保存するたびに `~/Downloads`
  に新しいフォルダを作成し、表示中の文書を1つの PDF、A4 の各ページに
  つき1枚の PNG、またはプレーンテキスト（`page.txt`）として保存します。
- デバッグ > コンソールには、開く前に出たものも含め、現在のページの直近の
  JavaScript メッセージとエラーが表示されます。JavaScript を入力して Enter キーを
  押すか「実行」をクリックすると、現在のページ内で実行され、結果が表示されます。
- 日本語の表示。日本語入力（IME）は Gio の Editor ウィジェットで
  変換・確定まで確認済みです（アドレスバーとフォームで使用）

まだないもの:

- JavaScript の一部: `digest` 以外の SubtleCrypto の大半、
  `Request` / `Response` / `Headers` コンストラクタ、
  `blob()` / `formData()` のボディ読み取り
- インラインの `<svg>` 要素（画像ファイルとしての SVG は表示可）
- 描画の対応範囲は html2pdf-go エンジンに準じます。未対応の要素やCSS もまだあります
- 未実装の HTML タグ・CSS プロパティ・JS オブジェクトの詳しい一覧は [docs/unsupported-ja.md](docs/unsupported-ja.md) を参照してください

## ビルドして動かす方法

必要なもの:

- Go（バージョンは `go.mod` を参照）
- Linux では、Gio が必要とする X11 / Wayland の開発ライブラリ
- 日本語のページを読む場合は日本語フォント（エンジンはシステムの
  フォントを使います）

```sh
go build -tags 'novulkan browser' -o asagao ./cmd/asagao
```

これで単一の `asagao` コマンドができます。サブコマンドは
`asagao browser`（ビューアのウィンドウ）、`asagao render`（ヘッドレス
描画と PDF 変換）、`asagao lint`（互換性チェック）、`asagao query`
（CSS セレクタに一致する要素を JSON で抽出）の4つです。

`novulkan` タグを付けると Vulkan ヘッダーなしでビルドでき、
代わりに OpenGL で描画します。`browser` タグは GUI 本体の印です。
既定のビルドからは外してあるので、通常の `go test ./...` は
GUI のプラットフォームライブラリなしで実行できます。

`asagao_js` タグを付けると、JavaScript（goja エンジン）入りの
ビューアになります。2026-12-03 に linux/amd64、Go 1.27.3 で
計測したサイズは次のとおりです。

| ビルド | バイナリ | strip 後 | strip + gzip |
| --- | ---: | ---: | ---: |
| JavaScript なし | 22.8 MB | 16.3 MB | 6.6 MB |
| JavaScript あり | 36.3 MB | 26.3 MB | 10.0 MB |
| 差分 | +13.5 MB | +10.0 MB | +3.4 MB |

エンジンだけで約13MB増えるため、既定ではなくビルド時に選ぶ
任意タグのままにしています。

`just build` と両方のリリースバイナリ（`asagao` と `gao`）で
`WebSocket` が有効になります。`go build` を直接使う場合は、
`asagao_js` と `asagao_websocket` の両方をビルドタグに加えてください。

## 実行

```sh
./asagao browser sample/sample.html
./asagao browser https://example.com/
./asagao sample/sample.html                     # asagao browser の短縮形
```

引数にはローカルの HTML ファイルか http/https の URL を指定します。
`asagao` の第1引数が `http://` / `https://` で始まる場合、実在する
ファイルの場合、`.html` / `.htm` / `.md` で終わる場合は、開くページ
として扱います。

`asagao browser` には `browser` タグ付きのビルドが必要です。タグなしの
ビルド（たとえば素のチェックアウトでの `go build ./cmd/asagao`）でも
`render` と `lint` は使え、`asagao browser` はブラウザモードがこの
ビルドに含まれていないと表示します。

## ヘッドレス描画（asagao render）

`asagao render` は、ウィンドウを開かずにページを読み込み、JavaScript を
実行し、落ち着くまで待ってから結果を書き出します。スクリプトで組み立てる
ページが実際にどう見えるかを、スクリプトや AI エージェントから確認する
ために使います。ローダー、スクリプトエンジン、レイアウトはビューアと
共通ですが、GUI ライブラリも `browser` タグも要りません。

```sh
go build -tags asagao_js -o bin/asagao ./cmd/asagao
```

`just build` でも一緒にビルドされます。JavaScript の実行には `asagao_js`
タグが必要です。タグなしでも動きますが、HTML そのままの状態で描画します
（標準エラーに `JS: disabled`、有効なら `JS: enabled` と出ます）。`-nojs`
を付けると、JavaScript 入りのビルドでもスクリプトを実行せず、落ち着く
までの待ちもしません。`-js`（既定）はその反対です。

```sh
asagao render page.html                         # page.png（2 倍スケール）
asagao render -i page.html                      # -i は位置引数と同じ
asagao render https://example.com/ -o out.png
asagao render page.html -o out.svg              # 文字列ごとに <text>
asagao render page.html -format svg -svg-text outline -o out.svg
asagao render page.html -format text -o -       # アイテム一覧を標準出力へ
asagao render page.html -format json -debug     # 詳細付きの page.json
asagao render page.html -format dom -o -        # スクリプト実行後の DOM
asagao render page.html -nojs -o out.png        # スクリプトを実行しない
asagao render -script 'document.title = "x"' page.html   # 自分のJSをページで実行
asagao render -script-file setup.js page.html   # ファイルからも指定できる
```

- 入力はローカルファイルか http/https の URL です。URL はビューアと同じ
  ローダー（永続クッキーと HTTP キャッシュ）で読み込み、ダウンロードに
  失敗したサブリソースは標準エラーに `RESOURCE FAILED <url>` と出します。
  クッキー、キャッシュ、Web Storage はビューアと共有で、ページからは
  ビューアと同じプロファイルに読み書きすることになります。
- `-format` は `png`（既定）、`svg`、`text`、`dom`、`json` です。省略時は
  `-o` の拡張子で決まります（`.svg`、`.txt`、`.html`、`.json`）。`-o` を
  省略すると入力名から決まる名前（`page.png`、`page.svg`、`page.txt`、
  `page.json`、`page.dom.html`）になり、`-o -` は標準出力へ書きます。
  複数ページ（png、svg）は `name-1.png`、`name-2.png`、… に書き出し、
  標準出力には出せません。
- ページをパースしたあと、スクリプトエンジンを 50ms ごとに確認し、
  `-settle`（既定 300ms）の間スクリプトのジョブ（タイマー、イベント、
  fetch のコールバック）が一度も動かなければ完了とみなします。
  `-timeout`（既定 10 秒）を過ぎてもスクリプトが動き続けていれば、警告を
  出してその時点の状態で描画します。そのため、`-settle` より遅く発火する
  タイマーは取りこぼします。そういうページでは `-settle` を長くしてください。
- `-script <code>` と `-script-file <path>` は、ページが落ち着いた後・
  描画の前に、自分の JavaScript をページの文脈で実行します。出力には
  その変更が反映されます。どちらも繰り返し指定でき、指定順に実行します。
  最後のスクリプトの戻り値は標準エラーに `SCRIPT RESULT <値>` と出します。
  スクリプトエラーでは終了コード 1 で止まり、対象スクリプト名も出します。
  注入コードは利用者自身のもので、ページのスクリプトと同じ権限
  （DOM・fetch 等。goja にはファイルアクセスはありません）で動きます。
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
- API の全一覧は [docs/driver-ja.md](docs/driver-ja.md) にあります。実行できるサンプルは `examples/drive/` にあります。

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
- 既定は localhost のみ（それ以外へは `-allow-remote`＋警告が必要）。すべての要求にトークンが必要で、同時セッションは1つだけ。要素参照は Selenium と同じくページ読み込みで古くなります。詳細は [docs/driver-ja.md](docs/driver-ja.md) にあります。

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

## ライセンス

MIT
