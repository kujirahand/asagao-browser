# JavaScriptからアサガオを操作する（`gao run`）

Issue #287 の段階1です。`gao run script.js [引数...]` は、利用者が書いた JavaScript プログラムを専用の制御ランタイムで実行し、Selenium 風 API でヘッドレスのアサガオタブを操作できるようにします。Node.js もサーバープロセスも通信プロトコルもありません。スクリプトとブラウザは同一プロセスにあり、スクリプトのランタイムはページのランタイムとは厳密に分離されています（ページ側のスクリプトからは、ここで説明するグローバルは一切見えません）。

```sh
gao run [-timeout 10s] [-settle 300ms] [-profile dir] script.js [引数...]
gao run [-timeout 10s] [-settle 300ms] [-profile dir] -e コード [引数...]
```

- `-e コード`（別名 `-eval`、Issue #319）は、スクリプトファイルの代わりに指定したコードをそのまま実行します。ちょっとしたワンライナー向けです:

  ```sh
  gao run -e "console.log(3+5)"   # 8 と表示される
  ```

  繰り返し指定でき、指定した順に同じランタイムで実行され、途中で失敗したら残りは実行されません。`-e` 使用時は、位置引数はすべてスクリプト引数（`asagao.args`）になり、スクリプトファイル名としては扱われません。フラグは最初の位置引数より前に書いてください（Go のフラグ解析はそこで止まります）。
- `-timeout` / `-settle` は、各読み込みの後のスクリプト落ち着き待ちです（`gao render` と同じ意味）。
- `-profile dir` は Cookie・HTTP キャッシュ・Web Storage を `dir` に保持します。指定しない場合は一時プロファイルを使い、終了時に削除します。普段のプロファイルが読まれたり書かれたりすることはありません。
- 終了コードは、成功 0、スクリプトや遷移の失敗 1（未捕捉の例外はスタックを標準エラーに出します）、引数エラー 2 です。
- GUI ビルドでも同じサブコマンドを `asagao run script.js` として使えます（両バイナリは同じソースからビルドされます）。どちらでも実行はヘッドレスで、窓は開きません（窓を出しながらの操作には対応していません。Issue #305 参照）。

## Promise

Issue #305 以降、driver と要素の全メソッドは selenium-webdriver と同じく Promise を返します。操作はメソッドを呼んだ時点で実行され、返る Promise は結果で解決済み（またはエラーで拒否済み）です。スクリプトは全体を `await` で書き、トップレベル `await` も使えます（スクリプトは async 関数でラップして実行されます）。`await` なしで呼んでも操作自体は実行されますが、失敗は未処理の rejection になるだけでスクリプトは止まりません。必ず `await` するか `.catch(...)` を付けてください。

## グローバル

| グローバル | 意味 |
| --- | --- |
| `driver` | 下記の、あらかじめ用意された Driver オブジェクト |
| `Builder` | `new Builder().build()` で、自分の新しいタブを持つ別の Driver を作る（プロファイルは共有） |
| `By` | ロケータのコンストラクタ |
| `until` | 待ち条件のコンストラクタ |
| `Key` | 特殊キー（段階1では `Key.ENTER`） |
| `asagao.args` | スクリプト名の後の引数（文字列の配列） |
| `asagao.readFile(path)` | ファイルの内容を UTF-8 文字列で返す Promise |
| `asagao.writeFile(path, text)` | `text` を UTF-8 でファイルに書く Promise |
| `console.log/info/warn/error` | 標準出力（`log`、`info`）または標準エラーへの出力 |

`require` はなく、プロセス実行も提供しません。`asagao.readFile` / `asagao.writeFile`（と `driver.saveScreenshot(path)`）のパスは、`gao run` プロセスのカレントディレクトリ基準です。制御スクリプトは起動したユーザーの全権限で動きます。信頼できるスクリプトだけを実行してください。

## Driver

以下のメソッドはすべて Promise を返します。表は解決値の意味です。`Builder` で作った driver も、自分のタブに対して同じメソッドを持ちます。作った driver は各自 `quit()` してください（あらかじめ用意された `driver` と、quit されなかった driver は終了時に自動で閉じられます）。

| メソッド | 意味 |
| --- | --- |
| `driver.get(url)` | http(s) URL、`file:` URL、ローカルファイルパスを読み込み、ページのスクリプトが落ち着くまで待つ（スクリプトが要求した遷移も追う）。ページ読み込みタイムアウトを超えてもスクリプトが動き続けている場合は `TimeoutError` で拒否される |
| `driver.getCurrentUrl()` | 現在の URL（フラグメントと同一文書内の変更を含む） |
| `driver.getTitle()` | 文書のタイトル |
| `driver.getPageSource()` | 現在の DOM を HTML にシリアライズしたもの |
| `driver.navigate()` | `back()`、`forward()`、`refresh()` を持つオブジェクト |
| `driver.findElement(by)` | 最初に一致する要素。無ければ `NoSuchElementError` で拒否される |
| `driver.findElements(by)` | 一致する全要素（空配列のこともある） |
| `driver.wait(cond, timeoutMs, message?)` | 条件（`until.*` の値、または `driver` を引数に呼ばれる関数。関数は `async` でもよい）を、真値を返すまでポーリングし、その値を結果として返す。超過すると `TimeoutError` で拒否される |
| `driver.executeScript(src, ...args)` | ページ内で `src` を実行する（`return` 可）。引数と結果は JSON で往復するため、関数や DOM ノードは `null` になる |
| `driver.takeScreenshot()` | ページの PNG を base64 文字列で返す |
| `driver.saveScreenshot(path)` | ページを PNG ファイルに書く |
| `driver.manage().setTimeouts({implicit, pageLoad, script})` | 待ち時間をミリ秒で設定。省略したキーは変更しない。暗黙の待ちは既定 0 |
| `driver.manage().getTimeouts()` | 現在の待ち時間 |
| `driver.quit()` | タブを閉じる（終了時にも自動で呼ばれる） |

## ロケータ（`By`）

`By.css(sel)`（エンジンのセレクタ subset）、`By.id(x)`、`By.name(x)`、`By.className(x)`、`By.tagName(x)`、`By.linkText(x)`（正規化テキストが `x` と一致するアンカー）、`By.partialLinkText(x)`。段階1に `By.xpath` はありません。`By.css` か `executeScript` で代替してください。

## 要素

以下のメソッドは、Driver と同じくすべて Promise を返します。

| メソッド | 意味 |
| --- | --- |
| `click()` | クリックを配送し（checkbox/radio は先に切り替え）、既定動作（送信ボタンは送信、リンクは遷移。`<label>` またはその内側のクリックは、対象の checkbox/radio を切り替えるか送信ボタンを押す。ただし label 内のリンクをクリックしたときはリンクが優先）を実行して、起きた遷移の読み込み完了まで待つ |
| `sendKeys(text)` | テキスト入力や textarea に追記し、`input`/`change` を配送する。`Key.ENTER` は暗黙送信する |
| `clear()` | テキスト入力や textarea を空にする |
| `submit()` | 所属フォームを送信者なしで送信する |
| `getText()` | 正規化したテキスト |
| `getAttribute(name)` | 属性値。無ければ `null` |
| `getProperty(name)` | ライブプロパティ。段階1では `value` と `checked` |
| `getTagName()` | タグ名 |
| `isDisplayed()` | レイアウトがその要素の矩形を生んだかどうか |
| `isEnabled()` / `isSelected()` | 無効でないか / チェック状態または option の選択状態 |
| `getRect()` | `{x, y, width, height}`（ポイント単位） |
| `findElement(by)` / `findElements(by)` | 子孫から探す |

要素ハンドルは、ある文書世代のノードへの参照です。ページ全体の読み込み（遷移・リロード）の後や、ノードが削除された後に使うと `StaleElementReferenceError` で拒否されます。同一文書内の変更（`history.pushState`、フラグメント移動）では古くなりません。

## 待ち（`until`）

`until.elementLocated(by)`、`until.elementIsVisible(el)`、`until.elementTextContains(el, text)`、`until.titleIs(s)`、`until.titleContains(s)`、`until.urlIs(s)`、`until.urlContains(s)`、`until.stalenessOf(el)`。条件は 50ms 間隔でポーリングします。条件の中で起きた `NoSuchElementError` と `StaleElementReferenceError` は、Selenium と同じく「まだ」と扱います。

## エラー

エラーは、JavaScript の `Error` オブジェクトを理由とする拒否済み Promise としてスクリプトへ届きます。`name` は次のいずれかです: `NoSuchElementError`、`StaleElementReferenceError`、`TimeoutError`、`ElementNotInteractableError`、`JavascriptError`、`UnsupportedOperationError`、`InvalidSelectorError`。トップレベルで未処理の rejection は、未捕捉の例外と同じく終了コード 1 で実行を終えます。

## 移行ノート（Issue #305 より前のスクリプト）

段階1の API は同期的でした。Promise API では次の点が壊れます:

- 結果を使う箇所には `await`（または `.then(...)`）を付けてください: `const el = await driver.findElement(By.id("x")); await el.sendKeys("...")`。`driver.findElement(...).sendKeys(...)` のようなチェーンは、Promise に要素のメソッドが無いため動きません。
- `await` した呼び出しの前後の `try`/`catch` は従来どおり使え、`.catch(e => ...)` も使えます。
- `await` なしでも操作は実行されますが、結果は Promise です（`driver.getTitle()` はタイトルではなく Promise として表示されます）。失敗してもスクリプトは止まりません。
- `driver.wait` へ渡す関数条件は `async` にでき、内部で driver の呼び出しを `await` できます。同期の条件も動き続けますが、受け取る driver は Promise を返すため、手元にある値しか判定できません。
- `driver.get`（と `navigate().back()/forward()/refresh()`）は、ページ読み込みタイムアウト内にスクリプトが落ち着かない場合に `TimeoutError` で拒否されるようになりました。従来は警告して続行していました。

## 実行を見る（`-visible`）

```sh
asagao run -visible script.js
```

`-visible` を付けると、スクリプトが操作しているページをリアルタイムに表示するウィンドウを開きます。ブラウザ版（`asagao`）が必要です。CGO なしの `gao` コマンドにはウィンドウがなく、エラーで終了します。

- ウィンドウは観察専用です。ページ内のクリックや入力は転送されないので、ページを操作できるのはスクリプトだけです。マウスホイールと ↑ / ↓ / PageUp / PageDown / Home / End キーでスクロールはできます。
- 表示されるのは初期 driver のタブだけです。`Builder` で作った追加 driver のタブはヘッドレスのままです。
- ウィンドウは1秒に2回ほど更新され、タイトルはページのタイトルと URL に追従します。
- ウィンドウを閉じると実行が打ち切られ、終了コードは 1 になります。スクリプトが終わるとウィンドウも閉じ、スクリプトの終了コードが使われます。

## 注意と制限（段階1）

- フォームの値の正は DOM です。ページ自身のスクリプトが `input.value` に書いた値が、そのまま送信内容になり、`sendKeys` も同じ場所に書きます。
- `alert` / `confirm` / `prompt` はページエンジンの固定の挙動のまま（`alert` はログのみ、`confirm` は `false`、`prompt` は `null` を返す）で、`switchTo().alert()` はありません。フレーム、複数ウィンドウ・タブには対応しません。`target=_blank` のリンクは、遷移する場合に同じタブで開きます。
- 1プロセスで扱えるプロファイルは1つです。スクリプト用 HTTP クライアントと Web Storage の保存先はエンジン全体でプロセス共有です（ビューアや `gao render` と同じ既存の構成）。並行実行はプロセスを分けてください。
- WebDriver 互換サーバー（`gao serve`、Issue #287 の段階2）は次の節で説明します。同じ Go API（`internal/driver`）の上に被せる2つ目の薄い層です。

実行できるサンプル: `examples/drive/login.js` と `examples/drive/screenshot.js`。

## WebDriverサーバー（`gao serve`）

Issue #287 の段階2です。`gao serve` は W3C WebDriver プロトコルのサブセットを話す HTTP サーバーで、標準の Selenium クライアント（Node.js の selenium-webdriver、Python の selenium など）からヘッドレスのアサガオのタブをリモート操作できます:

```sh
gao serve [-addr 127.0.0.1] [-port 9515] [-allow-remote] [-token TOKEN] \
          [-profile dir] [-timeout 10s] [-settle 300ms]
```

- 既定ポート 9515 は ChromeDriver の慣例で、クライアントのサンプルは URL を変えるだけで動きます。
- GUI ビルドでも同じサブコマンドを `asagao serve` として使えます（両バイナリは同じソースからビルドされます）。どちらでもサーバーはヘッドレスです。
- `-profile`、`-timeout`、`-settle` の意味は `gao run` と同じです。サーバーは SIGINT か SIGTERM まで動き続けます。
- 起動時にアクセストークンを標準エラーへ表示します。すべてのリクエストに、`Authorization: Bearer <token>` ヘッダーか、`/wd/<token>` という URL パスプレフィックスのどちらかでトークンを付ける必要があります:

  ```js
  // selenium-webdriver（Node.js）はヘッダーを付けられないため、
  // パスプレフィックス形式を使います:
  const driver = await new Builder()
    .usingServer('http://127.0.0.1:9515/wd/<token>')
    .withCapabilities({ browserName: 'asagao' })
    .build();
  ```

  ```python
  # Python selenium も同じ考え方です:
  driver = webdriver.Remote(
      command_executor='http://127.0.0.1:9515/wd/<token>',
      options=options)
  ```

- `-token` でトークンを固定できます（生成されません）。パスワードとして扱ってください。

### セキュリティモデル

このサーバーは、到達できる相手にブラウザの完全な操作権を渡すため、既定で厳しく締めています:

- バインドは 127.0.0.1 のみです。他のアドレスへのバインドには `-allow-remote` が必要で、警告を表示します。その場合の防御はトークンだけです。
- `Origin` ヘッダー付きのリクエストは拒否し、`Host` ヘッダーはループバック（またはバインドホスト）と待ち受けポートを指すものだけを受け付け（DNS リバインディング対策）、CORS ヘッダーは一切出しません。
- セッションは同時に1つだけです。2つ目の New Session は、最初のセッションを削除するまで `session not created` エラーで拒否します。

### エンドポイント

下記の W3C サブセットのコマンドをすべて実装しています。エラーは W3C 形式（`{"value": {"error": ..., "message": ..., "stacktrace": ...}}`）と対応する HTTP ステータスで返します。ドライバのエラー名は `no such element`、`stale element reference`、`element not interactable`、`invalid selector`、`invalid argument`、`invalid cookie domain`、`javascript error`、`timeout`、`unsupported operation`、`no such window`、`invalid session id`、`session not created`、`unknown command` / `unknown error` に対応します。

| コマンド | エンドポイント |
| --- | --- |
| New Session / Delete Session | `POST /session`、`DELETE /session/{id}` |
| Status | `GET /status` |
| Navigate To / Get Current URL | `POST` / `GET /session/{id}/url` |
| Get Title | `GET /session/{id}/title` |
| Back / Forward / Refresh | `POST /session/{id}/back`、`/forward`、`/refresh` |
| Find Element / Find Elements | `POST /session/{id}/element`、`/elements` |
| Find Element(s) From Element | `POST /session/{id}/element/{eid}/element`、`/elements` |
| Element Click / Clear / Send Keys | `POST /session/{id}/element/{eid}/click`、`/clear`、`/value` |
| Get Element Text / Tag Name | `GET /session/{id}/element/{eid}/text`、`/name` |
| Get Element Attribute / Property | `GET /session/{id}/element/{eid}/attribute/{name}`、`/property/{name}` |
| Get Element Rect | `GET /session/{id}/element/{eid}/rect` |
| Is Element Displayed / Enabled / Selected | `GET /session/{id}/element/{eid}/displayed`、`/enabled`、`/selected` |
| Execute Script（同期） | `POST /session/{id}/execute/sync` |
| Take Screenshot | `GET /session/{id}/screenshot` |
| Get Page Source | `GET /session/{id}/source` |
| Get / Set Timeouts | `GET` / `POST /session/{id}/timeouts` |
| Get All Cookies / Get Named Cookie | `GET /session/{id}/cookie`、`/cookie/{name}` |
| Add Cookie | `POST /session/{id}/cookie` |
| Delete Cookie / Delete All Cookies | `DELETE /session/{id}/cookie/{name}`、`/cookie` |

ロケータ戦略は `css selector`、`link text`、`partial link text`、`tag name`、`class name`、`id`、`name` です。`xpath` は `invalid argument` で拒否します（XPath エンジンがありません）。要素参照は W3C の識別子キー（`element-6066-11e4-a52e-4f735466cecf`）を使い、参照表は文書が変わるたびに破棄されるため、古い参照は `stale element reference` になります。

### 段階2の注意と制限

- Execute Script の引数と戻り値には要素参照を渡せます（同じ表で変換します）。要素を返すスクリプト、要素を含む配列を返すスクリプトは、参照として返ります。同期の Execute Script のみ対応で、`execute/async` は `unsupported operation` を返します。
- Element Send Keys は WebDriver のキーコード（U+E000 のプライベート使用領域）を理解します: Enter は暗黙送信、Backspace は最後の文字を削除、Tab は次のフォーカス可能要素へフォーカスを移動、Shift/Control/Alt/Meta は Null コードかテキストの終わりまで押したままになり、それ以外は `keydown`/`keyup` イベントを配送します（Delete はイベントのみです。キャレットモデルが「常に末尾」のため）。この扱いは `gao run` の `sendKeys` にも同じように適用されます。
- ファイル入力への Element Send Keys はローカルファイルのパスを受け取ります。ファイルアップロード用のエンドポイントはないため、`gao serve` を動かしているマシン上のパスです。ファイルは次のフォーム送信で送られます。1入力につき1ファイルで、改行区切りの複数パスは拒否します。これはトークンの実質的な権限として扱ってください。トークンを持つ者は、`gao serve` プロセスが読める任意のファイルをサーバーに読ませてページのフォーム送信先へ送ることができるため、トークンは信頼できる運用者にだけ渡してください。
- エンドポイント経由で読み戻す Cookie は名前と値だけです。標準ライブラリの Cookie jar は、保存済み Cookie のパス・ドメイン・有効期限を公開しません。Add Cookie で追加した Cookie は jar の中だけで生き、永続 Cookie ファイルには書かれません（ページ読み込み時にサーバーが Set-Cookie したものは通常どおり永続化されます）。
- `gao serve` のセッションでは `file:` のページ読み込みは拒否します（Navigate To は http(s) の URL のみ）。`gao run` とは異なる点です。
- alert・フレーム・ウィンドウの `switchTo()` はありません。ウィンドウは1つ、セッションも1つです。Actions（座標入力）は未実装です。
