# JavaScriptからアサガオを操作する（`gao run`）

Issue #287 の段階1です。`gao run script.js [引数...]` は、利用者が書いた JavaScript プログラムを専用の制御ランタイムで実行し、Selenium 風 API でヘッドレスのアサガオタブを操作できるようにします。Node.js もサーバープロセスも通信プロトコルもありません。スクリプトとブラウザは同一プロセスにあり、スクリプトのランタイムはページのランタイムとは厳密に分離されています（ページ側のスクリプトからは、ここで説明するグローバルは一切見えません）。

```sh
gao run [-timeout 10s] [-settle 300ms] [-profile dir] script.js [引数...]
```

- `-timeout` / `-settle` は、各読み込みの後のスクリプト落ち着き待ちです（`gao render` と同じ意味）。
- `-profile dir` は Cookie・HTTP キャッシュ・Web Storage を `dir` に保持します。指定しない場合は一時プロファイルを使い、終了時に削除します。普段のプロファイルが読まれたり書かれたりすることはありません。
- 終了コードは、成功 0、スクリプトや遷移の失敗 1（未捕捉の例外はスタックを標準エラーに出します）、引数エラー 2 です。

## グローバル

| グローバル | 意味 |
| --- | --- |
| `driver` | 下記の Driver オブジェクト |
| `By` | ロケータのコンストラクタ |
| `until` | 待ち条件のコンストラクタ |
| `Key` | 特殊キー（段階1では `Key.ENTER`） |
| `asagao.args` | スクリプト名の後の引数（文字列の配列） |
| `console.log/info/warn/error` | 標準出力（`log`、`info`）または標準エラーへの出力 |

`require` はありません。ファイルアクセスも（`driver.saveScreenshot(path)` を除き）プロセス実行も提供しません。

## Driver

| メソッド | 意味 |
| --- | --- |
| `driver.get(url)` | http(s) URL、`file:` URL、ローカルファイルパスを読み込み、ページのスクリプトが落ち着くまで待つ（スクリプトが要求した遷移も追う） |
| `driver.getCurrentUrl()` | 現在の URL（フラグメントと同一文書内の変更を含む） |
| `driver.getTitle()` | 文書のタイトル |
| `driver.getPageSource()` | 現在の DOM を HTML にシリアライズしたもの |
| `driver.navigate()` | `back()`、`forward()`、`refresh()` を持つオブジェクト |
| `driver.findElement(by)` | 最初に一致する要素。無ければ `NoSuchElementError` |
| `driver.findElements(by)` | 一致する全要素（空配列のこともある） |
| `driver.wait(cond, timeoutMs, message?)` | 条件（`until.*` の値、または `driver` を引数に呼ばれる関数）を、真値を返すまでポーリングし、その値を結果として返す。超過すると `TimeoutError` |
| `driver.executeScript(src, ...args)` | ページ内で `src` を実行する（`return` 可）。引数と結果は JSON で往復するため、関数や DOM ノードは `null` になる |
| `driver.takeScreenshot()` | ページの PNG を base64 文字列で返す |
| `driver.saveScreenshot(path)` | ページを PNG ファイルに書く |
| `driver.manage().setTimeouts({implicit, pageLoad, script})` | 待ち時間をミリ秒で設定。省略したキーは変更しない。暗黙の待ちは既定 0 |
| `driver.manage().getTimeouts()` | 現在の待ち時間 |
| `driver.quit()` | タブを閉じる（終了時にも自動で呼ばれる） |

## ロケータ（`By`）

`By.css(sel)`（エンジンのセレクタ subset）、`By.id(x)`、`By.name(x)`、`By.className(x)`、`By.tagName(x)`、`By.linkText(x)`（正規化テキストが `x` と一致するアンカー）、`By.partialLinkText(x)`。段階1に `By.xpath` はありません。`By.css` か `executeScript` で代替してください。

## 要素

| メソッド | 意味 |
| --- | --- |
| `click()` | クリックを配送し（checkbox/radio は先に切り替え）、既定動作（送信ボタンは送信、リンクは遷移）を実行して、起きた遷移の読み込み完了まで待つ |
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

要素ハンドルは、ある文書世代のノードへの参照です。ページ全体の読み込み（遷移・リロード）の後や、ノードが削除された後に使うと `StaleElementReferenceError` になります。同一文書内の変更（`history.pushState`、フラグメント移動）では古くなりません。

## 待ち（`until`）

`until.elementLocated(by)`、`until.elementIsVisible(el)`、`until.elementTextContains(el, text)`、`until.titleIs(s)`、`until.titleContains(s)`、`until.urlIs(s)`、`until.urlContains(s)`、`until.stalenessOf(el)`。条件は 50ms 間隔でポーリングします。条件の中で起きた `NoSuchElementError` と `StaleElementReferenceError` は、Selenium と同じく「まだ」と扱います。

## エラー

スクリプトへ投げられるエラーは JavaScript の `Error` オブジェクトで、`name` は次のいずれかです: `NoSuchElementError`、`StaleElementReferenceError`、`TimeoutError`、`ElementNotInteractableError`、`JavascriptError`、`UnsupportedOperationError`、`InvalidSelectorError`。

## 注意と制限（段階1）

- フォームの値の正は DOM です。ページ自身のスクリプトが `input.value` に書いた値が、そのまま送信内容になり、`sendKeys` も同じ場所に書きます。
- `alert` / `confirm` / `prompt` はページエンジンの固定の挙動のままで、`switchTo().alert()` はありません。フレーム、複数ウィンドウ・タブには対応しません。`target=_blank` のリンクは、遷移する場合に同じタブで開きます。
- 1プロセスで扱えるプロファイルは1つです。スクリプト用 HTTP クライアントと Web Storage の保存先はエンジン全体でプロセス共有です（ビューアや `gao render` と同じ既存の構成）。並行実行はプロセスを分けてください。
- WebDriver 互換サーバー（`gao serve`）は Issue #287 の段階2であり、本実装には含まれません。土台の Go API（`internal/driver`）はプロトコル非依存に作ってあるため、サーバーはその上に被せる薄い層として追加できます。

実行できるサンプル: `examples/drive/login.js` と `examples/drive/screenshot.js`。
