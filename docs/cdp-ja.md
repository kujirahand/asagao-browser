# Chrome DevTools Protocol（`gao cdp`）

`gao cdp` は、ヘッドレスのアサガオのタブ 1 枚に対して Chrome DevTools Protocol (CDP) の最小セットを提供します（Issue #448）。[`gao serve`](driver-ja.md) や `gao run` と同じドライバ API の薄い皮で、CDP クライアントからアサガオを操作できることを示すためのものです。CDP の完全な実装では**ありません**。[未対応の範囲](#未対応の範囲)を参照してください。

```
gao cdp [-addr 127.0.0.1] [-port 9222] [-token T] [-profile DIR]
        [-timeout D] [-settle D] [-allow-remote]
```

| フラグ | 意味 |
|---|---|
| `-addr` | バインドするインターフェース。ループバック以外は `-allow-remote` が必要です。 |
| `-port` | 待ち受けポート（既定 9222。Chrome の `--remote-debugging-port` と同じ）。 |
| `-token` | アクセストークン。既定は起動時に生成するランダムなトークンで、stderr に表示します。 |
| `-profile` | Cookie・キャッシュ・Web Storage のプロファイルディレクトリ。既定は一時ディレクトリで、終了時に削除します。 |
| `-timeout`, `-settle` | ページ読み込みの待ち方。`gao run` / `gao serve` と同じです。 |
| `-allow-remote` | ループバック以外のアドレスへのバインドを許可します（危険）。 |

JavaScript を含むビルドが必要です（リリース版の `gao` と `asagao` は含みます）。含まないビルドでは、ページはスクリプトを実行せずに描画され、`Runtime.evaluate` で実行できる環境がありません。

WebSocket の輸送には `asagao_websocket` タグ付きのビルドが必要です（リリース版には含まれます。ページ側の WebSocket API と同じ扱いです）。含まないビルドでは `/json` エンドポイントは使えますが、`/devtools/*` は 501 を返します。

## セキュリティ

このサーバーは、到達できる相手にブラウザの全制御を渡します。そのため `gao serve` と同じく厳しく絞っています。

- 既定では `127.0.0.1` にバインドします。それ以外のアドレスは `-allow-remote` が必要で、警告を出します。
- すべてのリクエストにアクセストークンが必要です。形式は 3 通りです。
  - `Authorization: Bearer <token>` ヘッダー
  - `/cdp/<token>` の URL パス接頭辞（例: `http://127.0.0.1:9222/cdp/<token>/json/version`）。ヘッダーを付けられないクライアント向けです。
  - `?token=<token>` クエリ。**WebSocket（`/devtools/...`）のパスだけ**で使えます。ブラウザ側の WebSocket クライアントはヘッダーを付けられないことが多いためです。このサーバーが返す `webSocketDebuggerUrl` にはこのクエリが含まれます。
- クエリのトークンは URL に載るため、プロキシやクライアントのログに残ることがあります。localhost 前提だから許容できるもので、信頼できないネットワークに `-allow-remote` で公開しないでください。
- TLS はありません。`-allow-remote` ではトークンも通信内容も平文の HTTP/WebSocket で流れるため、経路を観察できる相手にブラウザを奪われます。`-allow-remote` は完全に信頼できるネットワークでのみ使ってください。
- `Origin` ヘッダー付きのリクエストは拒否し、`Host` ヘッダーはループバック（またはバインドしたホスト）と待ち受けポートでなければ拒否します。CORS ヘッダーは出しません。
- `Page.navigate` は `http://` と `https://` の URL と `about:blank` だけ、`Target.createTarget` は http(s) の URL だけを受け付けます。`file:` でサーバーのファイルを読まれないためです。
- タブは 1 枚で、すべての接続が共有します。複数の接続からのコマンドは直列に処理します。

## HTTP エンドポイント

| エンドポイント | 結果 |
|---|---|
| `GET /json/version` | `Browser`（`Asagao/<version>`）、`Protocol-Version`（`1.3`）、`User-Agent`、`V8-Version` と `WebKit-Version`（空）、`webSocketDebuggerUrl`（ブラウザのエンドポイント）。 |
| `GET /json/list`、`GET /json` | ページ 1 件の配列。`id`、`type`（`page`）、`title`、`url`（最初の読み込み前は `about:blank`）、`webSocketDebuggerUrl`。 |
| `GET /json/new`、`PUT /json/new` | ページ 1 件を単体のオブジェクトで返す（`/json/list` の要素と同じ形式で、配列ではない）。`?url=` を付けると先にその URL へ遷移する（http(s) のみ）。付けなければ遷移しない。Chrome 本家は PUT が必須だが、GET を使うクライアントが多いため GET も受ける。 |
| `GET /json/activate/<id>` | そのページの id なら `Target activated`。未知の id はエラー。 |
| `GET /json/close/<id>` | そのページの id なら `Target closed`。タブは終了し、ターゲットは `about:blank` に戻って再び使える。未知の id はエラー。 |

`/json/protocol` は未実装です。

## WebSocket

`/json/list` の `webSocketDebuggerUrl`（`/devtools/page/<id>`）か、`/json/version` の `webSocketDebuggerUrl`（`/devtools/browser/<id>`）に接続します。どちらも同じ 1 枚のタブを操作し、対応するメソッドはどちらでも使えます。

メッセージは通常の CDP の JSON です。`{"id":1,"method":"Domain.method","params":{}}` には `{"id":1,"result":{}}` か `{"id":1,"error":{"code":-32601,"message":"..."}}` が返ります。イベントは `id` のないメッセージです。`sessionId` フィールドは、応答とそのリクエストが引き起こすイベントにそのまま付けて返します。ページは 1 つだけなので、flatten セッション（[セッション](#セッション)を参照）上のリクエストはブラウザレベルのリクエストとまったく同じに動作します。未知の `sessionId` も受け付けて、そのまま返します。

### セッション

`Target.attachToTarget {targetId, flatten: true}` は `sessionId` を返し、`Target.attachedToTarget` を送ります。以降のメッセージには、Chrome の flatten モードと同じく `"sessionId"` を付けます。セッションはそれを作った WebSocket 接続に属します（イベントはその接続にだけ届きます）。ターゲットはページ 1 つだけなので、どのセッションも同じタブを操作します。レガシー（flatten なし）のアタッチは未対応で、`{}` を返します。

エラーコード: `-32700`（JSON でない）、`-32600`（`id` または `method` がない）、`-32601`（未知のメソッド）、`-32602`（パラメータ不正）、`-32000`（コマンドの失敗）。

## 対応メソッド

| メソッド | 動作 |
|---|---|
| `Browser.getVersion` | `protocolVersion`、`product`（`Asagao/<version>`）、`revision`（空）、`userAgent`、`jsVersion`（空）。 |
| `Target.getTargets` | ページ 1 件の `targetInfos`（`targetId` はページ id）。`targetInfo` には `browserContextId`（既定コンテキストの ID）が含まれます。 |
| `Target.createTarget {url}` | **既存の**タブで遷移し（新しいタブは作りません）、ページ id の `{targetId}` を返します。url が空か `about:blank` の場合はどこにも遷移しません。`about:blank` はクライアントが「新しいページ」を作るときの呼び方で、共有タブのページはそのまま残ります（実際に空白ページへ行くには `Page.navigate` を使います）。autoAttach が有効で、この接続にまだページがアタッチされていない場合、応答の前に `Target.targetCreated` と `Target.attachedToTarget` が送られます。未知または破棄済みの `browserContextId` は `-32000` になります。 |
| `Target.activateTarget {targetId}` | ページ id なら成功、それ以外の id はエラーです。 |
| `Target.closeTarget {targetId}` | `{success: true}` を返す**何もしない処理**です。タブはセッションそのものなので、閉じずに使い続けられます。 |
| `Page.navigate {url}` | http(s) の URL（または `about:blank`）を読み込み、落ち着くまで待ちます。`{frameId, loaderId}` を返し、読み込みに失敗した場合は `errorText` が加わります（Chrome と同様、結果自体は成功です）。それ以外の URL はエラー `-32602` です。読み込みに成功した場合は、その後、次のイベントをこの順に送ります（失敗した場合はイベントは送られず、`errorText` だけが返ります）。`Page.frameStartedLoading`、`Page.frameNavigated`、`Page.lifecycleEvent`（`init`）、続いて、リクエストに `sessionId` が付いていたか接続で `Runtime.enable` を受けていた場合は `Runtime.executionContextsCleared` と `Runtime.executionContextCreated`（既定のコンテキスト）、さらに `Page.lifecycleEvent`（`domContentLoaded`）、`Page.domContentEventFired`、`Page.lifecycleEvent`（`load`）、`Page.loadEventFired`、`Page.lifecycleEvent`（`networkAlmostIdle`、`networkIdle`）、`Page.frameStoppedLoading` です。 |
| `Page.reload` | ページを再読み込みし、同じイベントを送ります。 |
| `Page.getFrameTree` | ページの `{frameTree: {frame}}`（`id` はページ id、最初の読み込み前の `url` は `about:blank`）。子フレームはありません。 |
| `Page.createIsolatedWorld {frameId, worldName}` | `{executionContextId}`（id は 2 から）を返し、それに対する `Runtime.executionContextCreated` を送ります。このワールドはページのスクリプト環境を共有し、分離はされません。 |
| `Page.getLayoutMetrics` | 800x600 固定のビューポート（`layoutViewport`、`visualViewport`、`contentSize` と `css*` 形式）。ページから計測した値ではありません。 |
| `Page.addScriptToEvaluateOnNewDocument` | `{identifier: "asagao-1"}` を返しますが、スクリプトは実行**しません**。 |
| `Page.setLifecycleEventsEnabled`、`Page.setBypassCSP`、`Page.removeScriptToEvaluateOnNewDocument`、`Emulation.setDeviceMetricsOverride`、`Emulation.setTouchEmulationEnabled`、`Emulation.setEmulatedMedia`、`Emulation.setFocusEmulationEnabled`、`Emulation.setVisibleSize`、`Network.setCacheDisabled`、`Network.setBypassServiceWorker`、`Security.setIgnoreCertificateErrors`、`Target.setRemoteLocations`、`Browser.setDownloadBehavior`、`Log.clear`、`Runtime.discardConsoleEntries`、`Runtime.runIfWaitingForDebugger` | スタブです。`{}` を返し、何も変わりません。クライアントがページの準備中に送ります。ライフサイクルイベントは `Page.setLifecycleEventsEnabled` に関係なく常に送ります。 |
| `Browser.close` | `{}`。サーバーは終了**しません**。 |
| `Target.getBrowserContexts` | `Target.createBrowserContext` で作ったコンテキストの ID 一覧。既定コンテキストは含まれません。 |
| `Target.createBrowserContext`、`Target.disposeBrowserContext` | ランダムな `{browserContextId}` を返し、発行した ID は覚えていて `Target.getBrowserContexts` に載ります。dispose で一覧から消えます（`{}`）。ただしコンテキストごとに分離された状態は作りません（タブは 1 つのままです）。 |
| `Target.getTargetInfo {targetId}` | ページの `{targetInfo}`。未知の `targetId` は `-32000` です。 |
| `Target.setDiscoverTargets {discover}` | `{}`。`discover: true` ならページの `Target.targetCreated` が続きます。 |
| `Target.attachToTarget {targetId, flatten}` | `flatten: true` なら `{sessionId}` を返し、`Target.attachedToTarget` が続きます。未知の `targetId` は `-32000` です。 |
| `Target.detachFromTarget {sessionId}` | セッションを破棄します。未知のセッションでも常に `{}` です。 |
| `Target.setAutoAttach {autoAttach, flatten}` | `{}`。ブラウザレベルのリクエストで `autoAttach` と `flatten` が有効なら、ページを 1 回アタッチします（`Target.attachedToTarget`）。セッション上では、子ターゲットがないため何もアタッチしません。 |
| `Runtime.enable` | `{}` を返し、既定のコンテキスト（`id` 1、`auxData.isDefault: true`）の `Runtime.executionContextCreated` が続きます。 |
| `Page.captureScreenshot {format}` | base64 の PNG を `{data}` で返します。`format` は `png`（または省略）のみで、`jpeg` / `webp` は `-32602` です。ほかのパラメータ（`clip`、`quality` など）は無視します。 |
| `Runtime.evaluate {expression}` | 下記を参照。スクリプト環境は 1 つなので、`contextId` は無視します。 |
| `Runtime.callFunctionOn {functionDeclaration}` | ページ内で関数を実行します。引数は JSON の `value` と代表的な `unserializableValue` に対応します。`this` と引数は `objectId` でも指定でき、ページ側に保持された実オブジェクトに解決されます。`executionContextId` は無視します。`awaitPromise` が真なら thenable の解決を待ちます（上限 30 秒）。例外は `Runtime.evaluate` と同様に `exceptionDetails` で返ります。 |
| `DOM.getDocument` | `#document` ノードの下の全体のツリーを CDP の Node（`nodeId`、`parentId`、`backendNodeId`、`nodeType`、`nodeName`、`localName`、`nodeValue`、`childNodeCount`、`children`、名前順に並べた名前と値のフラットな配列 `attributes`）で返します。`depth` と `pierce` は無視します。 |
| `DOM.querySelector {nodeId, selector}` | CSS セレクタに一致する最初の子孫の `{nodeId}`、なければ `0`。`#document` ノードは全体を検索し、要素自身には一致しません。 |
| `DOM.querySelectorAll {nodeId, selector}` | 文書順の `{nodeIds}`。 |
| `DOM.getOuterHTML {nodeId}` | エンジンで直列化した `{outerHTML}`（属性は名前順）。document ノードではルート要素になります。 |
| `DOM.describeNode {nodeId \| backendNodeId \| objectId, depth}` | 対象ノードの CDP Node を `{node}` で返します。対象は `nodeId`、`backendNodeId`、Runtime の `objectId` の順の優先度で指定します。`depth` はサブツリーの深さを制限します（プロトコルの既定 `1` はそのノードと子まで、`-1` は無制限、`0` は `children` なしでそのノードだけ）。 |
| `DOM.resolveNode {nodeId \| backendNodeId}` | ノードの Runtime RemoteObject を `{object}` で返します。`objectId` は `Runtime.callFunctionOn` で使えます。document ノードはページの `document` に解決されます。 |
| `<Domain>.enable`、`<Domain>.disable` | **どのドメインでも** `{}` を返します（`Page`、`Runtime`、`DOM`、`Network`、`Log` など）。何も有効にはならず、イベントは `enable` に関係なく送ります（`Runtime.enable` だけは、上記のとおり既定のコンテキストも通知します）。 |

これ以外のメソッドはすべてエラー `-32601` です。

### `Runtime.evaluate`

式はページ内で `eval` として実行され、その完了値が結果になります。文も実行でき（`var a = 1`、`throw ...`）、文リストの完了値が返ります。

結果は RemoteObject で、`{type: "number" | "string" | "boolean" | "object" | "undefined", value, ...}` の形です。プリミティブは常に `value` で返ります。オブジェクトの結果には `objectId` が付きます。実オブジェクトはページ側に保持され、`Runtime.callFunctionOn` の `this` や引数として参照したり、`Runtime.releaseObject` で解放したりできます。文書が変わると `objectId` は無効になり、使うと `-32000` になります。`returnByValue` が真なら、プレーンなオブジェクトは JSON スナップショットが `value` として返り、`objectId` は発行されません。JSON 化できないオブジェクトは `objectId` が発行されます。`returnByValue` が偽なら常に `objectId` が発行されます。`null` は `undefined` と区別され、`{type: "object", subtype: "null"}` として報告します。要素の結果は `objectId` 付きの `{type: "object", subtype: "node"}` です。`awaitPromise` が真なら thenable の解決を待ち（上限 30 秒）、拒否は `exceptionDetails` になります。そのほかのパラメータは無視します。

例外は通常の応答です。`result` は `error` オブジェクトで、`exceptionDetails` の `text` は `"Uncaught"`、メッセージは `exception.description` に入ります。

### ノード id

`nodeId` はノードを初めて見たときに採番し、文書が同じ間は変わりません。タブが新しい文書を読み込むと採番をやり直し、古い文書の id はエラー `-32000`（`Could not find node with given id`）になります。遷移したあとは `DOM.getDocument` を呼び直してください。

## 試す

```
$ gao cdp
cdp: DevTools server listening on http://127.0.0.1:9222
cdp: access token: 3f9c...
cdp: browser endpoint: ws://127.0.0.1:9222/devtools/browser/<id>?token=3f9c...
```

```
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:9222/json/list
```

Puppeteer（puppeteer-core 23 で確認）では、トークンを含む `/json/version` の `webSocketDebuggerUrl` で接続します。

```js
const res = await fetch('http://127.0.0.1:9222/json/version', { headers: { Authorization: `Bearer ${token}` } });
const { webSocketDebuggerUrl } = await res.json();
const browser = await puppeteer.connect({ browserWSEndpoint: webSocketDebuggerUrl });
const page = (await browser.pages())[0] ?? (await browser.newPage());
await page.goto('http://example.com/');
console.log(await page.title());
```

`puppeteer.connect({browserURL})` は使えません。Puppeteer が素のオリジンへトークンなしで `/json/version` を取得しに行き、401 になります（puppeteer-core 23.11.1 で実測）。

Playwright（playwright-core 1.65 で確認）では、`connectOverCDP` にトークンを `/cdp/<token>` 接頭辞として含むベース URL を渡します。

```js
const browser = await chromium.connectOverCDP(`http://127.0.0.1:9222/cdp/${token}`);
const context = browser.contexts()[0];
const page = context.pages()[0] ?? (await context.newPage());
await page.goto('http://example.com/');
console.log(await page.title());
```

Playwright はこの URL から `/json/version` を取得し、返ってきた `webSocketDebuggerUrl` で接続します。`browser.newPage()` も動きますが、タブは 1 つしかないため同じタブを返します。

## CDP E2E テスト

CDP の実装は、実際の Playwright および Puppeteer クライアントを使って
テストされます。CI では `.nvmrc` で指定された Node.js を `setup-node` 経由で
使用します。ローカルでも同じバージョンを使ってください（例: `nvm use`）。
必要な `playwright-core` と `puppeteer-core` の依存関係は
`internal/cli/cdpcmd/testdata` 配下の lockfile で固定されています。

フォーム E2E（`puppeteer_form_e2e.js`）では、Puppeteer からのフォーム送信
（GET・POST・multipart）と `fetch` の PUT/DELETE も検証します。

テストは次のコマンドで実行します。

```sh
just test-cdp-e2e
```

npm 依存関係の取得にはネットワーク接続が必要です。テストは外部サイトを
閲覧せず、ブラウザもダウンロードしないため、`playwright install` は不要です。
フィクスチャサーバーと CDP サーバーのポートはどちらも動的に割り当てられます。

## 未対応の範囲

- **複数のターゲット／タブ**: ページのターゲットもタブも 1 つで、`Target.createTarget` はそのタブを遷移させ、`Target.closeTarget` は何もせず、ブラウザコンテキストも別になりません。レガシー（flatten なし）のセッションと `Target.sendMessageToTarget` もありません。
- **ドメイン**: 上記のスタブを超える `Network` と `Input`（リクエストのイベントも入力の送出もありません）、`Fetch`、`Console`、`Log` のエントリ、`Page.printToPDF`、`Page.setLifecycleEventsEnabled` による出し分け、`Page.addScriptToEvaluateOnNewDocument` で登録したスクリプト（実行されません）、DOM のイベント（`DOM.documentUpdated` など）。そのほかの `*.enable` は成功を返すだけです。
- **`Runtime`**: `Runtime.getProperties`、`Runtime.queryObjects`、`Runtime.consoleAPICalled` と例外イベントは未対応です。
- **`DOM`**: ノードの変更操作と shadow DOM と iframe の内容文書。
- **イベントの配信範囲**: `Page.frameNavigated` などのイベントは、それを引き起こしたコマンドを送った接続にだけ届き、接続中の全クライアントへは配信しません。
- ほかのスクリーンショット形式とオプション、`file:` と `data:` への遷移、DevTools のフロントエンド（`devtoolsFrontendUrl` は空）。
