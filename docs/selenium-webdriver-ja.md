# Selenium（WebDriver）からアサガオを操作する

`gao serve` はアサガオを小さな WebDriver サーバーにする機能です。[W3C WebDriver](https://www.w3.org/TR/webdriver2/) プロトコルのサブセットを話すため、Python や Node.js など、使い慣れた Selenium クライアントライブラリからヘッドレスのアサガオタブを操作できます。ページを開く、フォームに入力する、ボタンをクリックする、遷移を追う、テキストを読み取る、スクリーンショットを撮る、といった操作が対象です。Chrome や Firefox は使いません。ページを描画するのはアサガオ自身です。

これは Issue #287 の段階2です。クライアントプログラムを別に用意する必要がなければ、同じエンジンを1プロセスで JavaScript ファイルから操作する [`gao run`](driver-ja.md) もあります。このガイドはサーバー側の使い方です。

## 1. サーバーを起動する

```sh
gao serve
```

`127.0.0.1:9515`（ChromeDriver の慣例ポート。クライアントのサンプルの URL を変えるだけで使えます）で待ち受け、標準エラーに次のような行を表示します。

GUI ビルドでも同じサブコマンドを `asagao serve` として使えます（両バイナリは同じソースからビルドされます）。どちらでもサーバーはヘッドレスで、窓は開きません。

```text
gao serve: listening on 127.0.0.1:9515
gao serve: access token: <token>
```

トークンは起動ごとに生成されます。すべての要求にトークンが必要で、持つ者はブラウザを操作できるため、パスワードと同じに扱ってください（後述の[セキュリティ](#7-セキュリティ)参照）。サーバーは Ctrl+C（SIGINT）か SIGTERM で止まるまで動き続けます。

オプション:

| オプション | 意味 |
| --- | --- |
| `-addr 127.0.0.1` | バインドするアドレス。それ以外を指定するには `-allow-remote` も必要です。 |
| `-port 9515` | 待ち受けポート。 |
| `-allow-remote` | ループバック以外へのバインドを許可し、警告を表示します。 |
| `-token TOKEN` | トークンを生成せず、この値に固定します。 |
| `-profile dir` | Cookie・HTTP キャッシュ・Web Storage をこのディレクトリに保持します。省略すると使い捨てプロファイルで、終了時に削除されます。 |
| `-timeout 10s` | ページ読み込みのタイムアウト（`gao run` と同じ意味）。 |
| `-settle 300ms` | スクリプトが静かになってから「読み込み完了」とみなすまでの時間。 |

同時に存在できる**セッションは1つだけ**です。最初のセッションが削除される（`driver.quit()`）まで、2つ目のセッション作成は `session not created` エラーで拒否されます。

## 2. Python から接続する

クライアントはいつもどおりインストールします。

```sh
pip install selenium
```

Selenium のリモート接続は `Authorization` ヘッダーを付けられないため、トークンは URL の `/wd/<token>` パスプレフィックスで渡します。

```python
from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions as EC
from selenium.webdriver.support.ui import WebDriverWait

TOKEN = "..."  # gao serve が起動時に表示したトークン
options = webdriver.ChromeOptions()
driver = webdriver.Remote(
    command_executor=f"http://127.0.0.1:9515/wd/{TOKEN}",
    options=options)
try:
    driver.get("https://example.test/login")
    driver.find_element(By.NAME, "user").send_keys("alice")
    driver.find_element(By.NAME, "pass").send_keys("s3cret")
    driver.find_element(By.CSS_SELECTOR, "button[type=submit]").click()

    WebDriverWait(driver, 10).until(EC.url_contains("/home"))
    welcome = driver.find_element(By.CSS_SELECTOR, ".welcome")
    print(welcome.text)
finally:
    driver.quit()
```

このサンプルについての注意:

- `webdriver.ChromeOptions()` はここでは capabilities の入れ物にすぎません。Chrome は起動しません。capabilities は受け付けられ、応答するのはアサガオです。
- `click()` は、それが起こした遷移（フォーム送信、リンク、スクリプトによる `location` 変更）の読み込みが終わるまで戻りません。そのため上記の `WebDriverWait` は、通常の送信では必須ではなく安全網です。
- この流れそのもの（ログインして遷移先ページの歓迎テキストを読む）は、このリポジトリのテストスイートで本物の Python selenium パッケージを使ったエンドツーエンドテストとして実行されています。

## 3. Node.js から接続する

```sh
npm install selenium-webdriver
```

```js
const { Builder, By, until } = require('selenium-webdriver');

async function main() {
  const TOKEN = '...';  // gao serve が起動時に表示したトークン
  const driver = await new Builder()
    .usingServer(`http://127.0.0.1:9515/wd/${TOKEN}`)
    .withCapabilities({ browserName: 'asagao' })
    .build();
  try {
    await driver.get('https://example.test/login');
    await driver.findElement(By.name('user')).sendKeys('alice');
    await driver.findElement(By.name('pass')).sendKeys('s3cret');
    await driver.findElement(By.css('button[type=submit]')).click();

    await driver.wait(until.urlContains('/home'), 10000);
    const welcome = await driver.findElement(By.css('.welcome'));
    console.log(await welcome.getText());
  } finally {
    await driver.quit();
  }
}
main();
```

Node.js クライアントも、Python と同じログインのエンドツーエンドテストで検証されています。

ヘッダーを付けられるクライアント（自分で素の HTTP 要求を送る場合など）では、もう一方の形式も使えます。`Authorization: Bearer <token>` を送り、`/wd/` プレフィックスなしのパス（`/session`、`/session/{id}/url` など）を使います。

## 4. ロケータ

| Selenium | 送られる戦略 | 備考 |
| --- | --- | --- |
| `By.CSS_SELECTOR` / `By.css` | `css selector` | アサガオの CSS エンジンが理解するセレクタのサブセット。 |
| `By.ID` / `By.id` | `id` | |
| `By.NAME` / `By.name` | `name` | |
| `By.CLASS_NAME` / `By.className` | `class name` | |
| `By.TAG_NAME` / `By.tagName` | `tag name` | |
| `By.LINK_TEXT` / `By.linkText` | `link text` | リンクの表示テキストとの完全一致。 |
| `By.PARTIAL_LINK_TEXT` / `By.partialLinkText` | `partial link text` | 部分一致。 |
| `By.XPATH` / `By.xpath` | `xpath` | **未対応**です。XPath エンジンがないため `invalid argument` で拒否されます。CSS セレクタか `execute_script` で代替してください。 |

`find_element` は一致がなければ通常どおり `NoSuchElementException` を投げ、`find_elements` は空のリストを返します。要素から検索する（`element.find_element(...)`）場合は、その要素の子孫が対象です。

## 5. 待ちとタイムアウト

- **ページ読み込み**はコマンド自体が待ちます。`driver.get(...)`、遷移を起こすクリック、`back()`、`forward()`、`refresh()` は、新しいページの読み込みとスクリプトの落ち着きが終わるまで戻りません。
- **暗黙の待ち**は Selenium と同じく既定 0 です。標準の timeouts API で設定できます（他のタイムアウトも同様）。

  ```python
  driver.set_timeouts(implicit=500, page_load=10, script=5)
  ```

- **明示的な待ち**はいつもどおり使えます。Python の `WebDriverWait`、Node.js の `driver.wait(until...)` で、「要素が現れる」「URL に含まれる」などの条件をポーリングできます。

要素参照の扱いも Selenium と同じです。ページ全体の読み込みで文書が入れ替わると、それ以前に取得した要素を使うと `StaleElementReferenceException` になります。遷移のたびに要素を取り直す（または明示的な待ちで現れるまで待つ）ようにしてください。

## 6. よくある操作

**スクリーンショット** — レイアウト済みページの PNG を返します。

```python
driver.save_screenshot("page.png")
```

**ページソース** — 現在の文書をシリアライズした DOM です。

```python
html = driver.page_source
```

**ページ内で JavaScript を実行する** — 同期 `execute_script` のみです。引数と戻り値に要素を含めることができ、要素参照へ相互に変換されます。

```python
count = driver.execute_script(
    "return document.querySelectorAll('li').length")
```

**履歴**:

```python
driver.back()
driver.forward()
driver.refresh()
```

**Cookie** — 全取得、追加、削除ができます。

```python
cookies = driver.get_cookies()
driver.add_cookie({"name": "session", "value": "abc"})
driver.delete_cookie("session")
driver.delete_all_cookies()
```

注意が2点あります。読み戻した Cookie は名前と値だけです（Cookie jar が保存済み Cookie のパス・ドメイン・有効期限を公開しないため）。また、API 経由で追加した Cookie は jar 内だけにあり、永続 Cookie ファイルには書かれません。ページ読み込み中にサーバーが設定した Cookie は、`-profile` ディレクトリ使用時に通常どおり永続化されます。

**入力と特殊キー** — `send_keys` は WebDriver のキーコードを理解します。Enter はフォームの暗黙送信、Backspace は最後の文字を削除、Tab は次のフォーカス可能な要素へフォーカスを移し（以降の入力は移動先に届きます）、Shift/Control/Alt/Meta は Null コードか文字列の終わりまで保持され、その他のコードは `keydown`/`keyup` イベントを配送します。Delete はイベントのみです（キャレットモデルが「常に末尾」のため）。

**ファイル入力** — `<input type=file>` への `send_keys` は、**`gao serve` が動いているマシン上の**ローカルファイルパスを受け取ります（ファイルアップロード用のエンドポイントはないため）。ファイルは次のフォーム送信で送られます。1入力につき1ファイルで、改行区切りの複数パスは拒否されます。使う前に下記のセキュリティ注意を読んでください。

## 7. セキュリティ

このサーバーは、到達できる者にブラウザの完全な操作権を渡すため、既定で厳しく締めています。

- バインドは `127.0.0.1` のみです。他のアドレスにバインドするには `-allow-remote` が必要で警告が表示されます。それ以降はトークンが唯一の防御になるため、信頼できないネットワークには公開しないでください。
- すべての要求にトークンが必要です（なければ 401）。`Origin` ヘッダー付きの要求は拒否され（403）、`Host` ヘッダーはバインドホストと待ち受けポートを名乗らなければならず（DNS リバインディング対策）、CORS ヘッダーは一切返しません。他のブラウザのWebページからこのサーバーと話すことはできません。
- トークンには上記のファイル入力の能力も含まれます。保持者は `gao serve` プロセスにローカルファイルを読ませてページのフォームへ送信させることができます。トークンは信頼できる操作者だけに渡し、`-token` で固定するのは秘密を保てる場合だけにしてください。
- serve セッションでは `file:` のページ読み込みは拒否されます。Navigate To は `http:`/`https:` の URL のみ受け付けます。

## 8. 制限

- セッションは1つ、ウィンドウは1つです。アラート・フレーム・ウィンドウへの `switch_to` はありません。新しいウィンドウを開くページでもウィンドウは作られません。
- 非同期スクリプト実行はありません。`execute/async` は `unsupported operation` を返します。同期形式を使ってください。
- Actions（座標入力、ドラッグ＆ドロップ）と XPath は未実装です。
- エラーは W3C 形式で標準のエラー名（`no such element`、`stale element reference`、`element not interactable`、`invalid selector`、`invalid argument`、`invalid cookie domain`、`javascript error`、`timeout`、`unsupported operation`、`invalid session id`、`session not created`、`unknown command`）で返るため、クライアントライブラリはいつもの例外型を投げます。

## 9. トラブルシューティング

| 症状 | ありがちな原因 |
| --- | --- |
| 起動時に `session not created` | 別のセッションが開いたままです。先に quit するか、`gao serve` を再起動してください。 |
| 401 `a valid access token is required` | URL やヘッダーのトークンが起動時に表示されたものと一致していません。サーバーを再起動すると新しいトークンになります。 |
| 403、`Host header ... is not accepted` | バインドと異なるホスト名やポートで到達しています（プロキシやトンネル経由など）。バインドアドレスへ直接接続してください。 |
| `invalid session id` | セッションが削除されたか、サーバーが再起動されました。新しいセッションを作ってください。 |
| `stale element reference` | 要素取得後にページが遷移しました。遷移後に取り直してください。 |
| ロケータで `invalid argument` | XPath が使われています。CSS セレクタに切り替えてください。 |
| クライアントが接続で止まる | サーバーが動いているか、ページのポートではなく WebDriver のポート（既定 9515）を使っているか確認してください。 |

エンドポイントの全表と `gao run` の API は [driver-ja.md](driver-ja.md) にあります。
