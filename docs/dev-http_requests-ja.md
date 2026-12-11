# HTTP リクエスト経路 — 一覧とルール

Asagao の中で HTTP リクエストを発行しうるコード経路をすべて洗い出し、
各経路が守るべきルールをまとめた開発ノートです。

## 経緯

- 2026年12月、ブラウザからの繰り返しリクエストが実際に観測され、
  サーバーから **429 Too Many Requests** が返ってきました。
  [Issue #142](https://github.com/kujirahand/asagao-browser/issues/142)
  で追跡しました。
- 調査で分かったのは、経路ごとに対策がばらばらだったことです。
  ページローダー（internal/netload）は1回の読み込みの中で
  サブリソースの重複排除と総量の上限を持っていた一方、
  JavaScript 起点の経路には歯止めが何もありませんでした:
  - 429 や `Retry-After` に対応するコードが全体のどこにも無かった。
  - EventSource は 429 を返すエンドポイントへ `Retry-After: 30` を
    無視して約3秒間隔で再接続し続けていた（実測: 7秒で3リクエスト）。
  - 同じ URL への同時 `fetch()` 2件が2リクエストになっていた
    （in-flight の合体なし、実測）。
  - スクリプト起点の遷移ループ（`location.assign` / `reload` /
    `replace`。特に replace は履歴に残らないため「戻る」で逃げられない）
    に頻度ガードが無かった。
- 修正は
  [PR #147](https://github.com/kujirahand/asagao-browser/pull/147)
  で入りました: 共有リクエストガード（`internal/reqguard`）、
  EventSource の `Retry-After` 対応、ビューアのスクリプト遷移
  ループガードです。Claude Opus と GitHub Copilot の詳解レビューを
  受け、条件（ヘッダーを考慮した合体、ストリーミングの対象外化、
  リーダーエラーの伝播など）をすべて満たしてからマージしました。
  設計方針は
  [「ブラウザの作り方」第3節](building-a-browser-ja.md)
  （[PR #143](https://github.com/kujirahand/asagao-browser/pull/143)）
  にも記録されています。
- 調査で挙がったケースにはすべて「サーバーに実際に届いた
  リクエスト回数を数えるテスト」があります。Python ダミーサーバーを
  使う E2E テスト（`tests/request_guard_e2e_test.go` と
  `tests/testdata/dummy_server.py`）を含みます。

## 経路をまとめざるを得ない理由

- リクエストは複数の独立したサブシステム（ページローダー、fetch、
  XHR、EventSource、動的スクリプト、Cache API）から発生します。
  もともと各経路が別々のクライアントを使っていたため、1つの経路に
  入れた安全策が他の経路には静かに効きませんでした。Issue #142 で
  起きたのはまさにこれで、ローダーは慎重なのに JS 経路は無防備でした。
- 「すべてのリクエストがガードを通る」ことを保証するには、
  経路の一覧を1か所に集めるしかありません。新しいリクエスト経路は、
  下記の共有クライアントを通し、**この一覧に追記するまで完了では
  ありません**。レビューでは新しいネットワークコードをこの文書と
  照らして確認します。
- サーバー運営者から過剰アクセスや 429 の報告を受けたとき、
  どのコード経路がトラフィックを生みうるかを示す地図がこの一覧です。

## 共有スタック

ガード対象のリクエストはすべて同じ層を通ります:

- 呼び出し側（ローダーまたは JS API）
  → `http.Client`
  → クッキー層: `cookieTransport.RoundTrip`
  （`internal/netload/cookies.go`）
  → HTTP キャッシュ: `cacheTransport.RoundTrip`
  （`internal/netload/cache.go`）——キャッシュヒットはここで返り、
  ガードには到達しない
  → リクエストガード: `(*reqguard.Transport).RoundTrip`
  （`internal/reqguard/reqguard.go`）
  → 土台の Transport（`proxycfg.BaseTransport`: `http.DefaultTransport`
  のクローンで、ホストあたりのアイドル接続を8本保持する。プロキシ
  設定時はそのプロキシ用 Transport） → ネットワーク

クライアントが構築されるのは次の3か所だけです:

- `NewClient`（`internal/netload/netload.go`）——メモリ内クッキー。
  ローダーと組み込み利用が使う。
- `NewPersistentClient`（`internal/netload/cookies.go`）——永続
  クッキー。`WithCache`（`internal/netload/cache.go`）がクッキー層と
  ガードの間にキャッシュを差し込む。
- `defaultXHRClient`（`internal/scripting/xhr_jswani.go`）——ホストが
  クライアントを注入しなかった場合の JS API 用フォールバック。

ビューアは `newLoader`（`cmd/gio-viewer/main.go`）でクライアントを
構築し、`SetHTTPClient`（`internal/giobackend/giobackend.go`）で
セッションへ注入します。

## 共通ヘッダー

以下の全経路は、同じルールで2つの識別ヘッダーを送ります。

- `User-Agent`: 設定値、なければ `DefaultUserAgent`（Issue #393）。スクリプトからは `navigator.userAgent` として見えます。
- `Accept-Language`（Issue #458）: 解決した言語リストから組み立てます。解決順は `[locale] language` 設定 → 環境変数（`LC_ALL` / `LC_CTYPE` / `LANG`）→ OS で、最後は英語にフォールバックします。書式は q 値を下げていく形で、例: `ja,en-US;q=0.9,en;q=0.8`。スクリプトからは同じリストが `navigator.language` / `navigator.languages` として見えます。`fetch` / XHR / Cache API の経路では、作者が指定した `Accept-Language` が既定値より優先されます（`User-Agent` と同じ扱い）。CORS プリフライトには付けません。

## 経路の一覧

### 1. ページとサブリソースの読み込み（ローダー）

- 入口: `loadRequest` と `newLoader`（`cmd/gio-viewer/main.go`）。
  ライブラリ利用では `Load` と `(*Loader).Load`
  （`internal/netload/netload.go`）。
- 送信者: `fetch`（`internal/netload/netload.go`）が `client.Do` を
  呼ぶ。`fetchText` / `fetchRaw` はそのラッパー。
- サブリソース（スタイルシートと、画像・スクリプトなどの文書
  リソースを並行に取得し、その後 CSS の `url()` 参照先を最終波で
  取得）: `(*localizer).downloadAll`
  （`internal/netload/netload.go`）。収集は
  `(*localizer).collect` と `(*localizer).registerCSSURLs`。
- 組み込みの歯止め: 1回の読み込みの中では URL を重複排除する
  （`names` マップ）、並列度は取得プールごとに8ワーカー、総量の
  上限あり（`maxResources` = 200、`maxStylesheets` = 64）。
  リトライはしない。
- フォーム送信も遷移の一種です。ビューアが `cmd/gio-viewer/submit.go` /
  `form.go` で `netload.Request` を組み立て、この同じ経路で送ります。

### 2. `fetch()`

- `installFetch`（`internal/scripting/fetch_jswani.go`）がリクエストを
  組み立て、ゴルーチンで `executeXHR`
  （`internal/scripting/xhr_jswani.go`）を通す。これは `client.Do` を
  呼ぶ共有の送信者です。
- クライアント: `(*jswaniSession).getHTTPClient`
  （`internal/scripting/session_jswani.go`）——ホスト注入のクライアント、
  無ければ `defaultXHRClient`。

### 3. `XMLHttpRequest`

- `installXHR`（`internal/scripting/xhr_jswani.go`）。送信は `fetch()` と
  同じ `executeXHR` を通るため、クライアント選択・リダイレクトの
  固定・ガードを共有します。

### 4. `EventSource`

- `installEventSource` 内の `connectOnce`
  （`internal/scripting/eventsource_jswani.go`）が `client.Do` を直接
  呼ぶ。クライアントは `getHTTPClient()` に `sameOriginHTTPClient`
  （`internal/scripting/xhr_jswani.go`）を被せたもの。
- 再接続ループの待ちは `retryDelay`（既定3秒、またはサーバーの
  `retry:` フィールドを100ms〜60秒にクランプ）。429 のときは応答の
  `Retry-After`（1秒〜5分にクランプ）で待ちを上書きします。
  これとは独立に、ガードのホスト単位クールダウンも再接続を遅らせます。

### 5. 動的スクリプト挿入

- `onScriptInserted`（`internal/scripting/dynscript_jswani.go`）が、
  ページスクリプトが追加した `<script src>` を `getHTTPClient()` の
  クライアントで `client.Do` して取得します。初期 HTML にある
  スクリプトはローダー（経路1）が取得します。

### 6. Cache API（`caches.add` / `addAll` / fetch からの `put`）

- `internal/scripting/cache_jswani.go` が `sameOriginHTTPClient(getHTTPClient())`
  で同じ `executeXHR` を通して取得します。`addAll` は並列バッチに
  上限があります。

### 7. リダイレクト

- 全経路とも `http.Client` の内部で処理されます（Go の既定上限は
  10回）。XHR/fetch では加えて、資格情報つきリクエストの
  リダイレクトを `sameOriginHTTPClient` が固定します。

### 8. `WebSocket`（`asagao_websocket` ビルドタグのときだけ）

- `installWebSocket`（`internal/scripting/websocket_jswani.go`。
  `asagao_js` と `asagao_websocket` の両方があるときだけビルドされる）が
  `github.com/coder/websocket` の `websocket.Dial` を呼ぶ。ハンドシェイクは
  `getHTTPClient()` を `DialOptions.HTTPClient` に渡して行うので、Cookie と
  ガードのトランスポートを通る。`sameOriginHTTPClient` では包まない。
  EventSource と同じく、接続先はクロスオリジンでもよい。`Origin` ヘッダーは
  文書のオリジン、`User-Agent` は `DefaultUserAgent`。
- 接続は長寿命で、再接続はしない。ガードはハンドシェイクを合体しない
  （`Upgrade` を持つリクエストは合体対象外）。ホスト単位の同時実行上限と
  429 クールダウンは引き続き適用される。
- `https:` 文書からの平文 `ws:` 接続は、リクエストを出す前に拒否する。
  セッションを閉じると接続も閉じる。

### 9. フォールバックフォントのダウンロード（ブラウザ起動時、バックグラウンド）

- `internal/fontfetch`（Issue #340）は、ブラウザに適したフォントがないとき
  フォールバックフォントのパッケージを 1 つダウンロードする。開始するのは
  ブラウザ（`internal/viewer`）だけで、起動時に goroutine で動く。`gao`、CLI、
  ライブラリは使わない。フォントは次回の起動から反映される。
- 専用の `http.Client` を使い、接続先は `internal/fontdefaults/defaults.json`
  に記録された固定 URL と SHA-256 だけ。利用者やページが指定した URL は
  届かない。
- `internal/reqguard`、Cookie、HTTP キャッシュ（`internal/httpcache` /
  `internal/cachestore`）は**通らない**。`internal/privnet` の対象でもない。
  https 限定（リダイレクトも、最大 5 回）で、サイズ上限と 120 秒のタイムアウト
  があり、配置する前に SHA-256 を検証する。`config.toml` の
  `[fallback-fonts] download = "off"` で無効にできる。

### リクエスト経路ではないもの

- レイアウトと描画は `internal/filex` 経由でローカルファイルだけを
  読みます。エンジン自体はネットワークに触れません。
- WebRTC は未実装です
  （[Issue #120](https://github.com/kujirahand/asagao-browser/issues/120)）。
  実装するときはこの一覧に加わります。
- favicon の取得はしません。

## ガード: `internal/reqguard`

`(*Transport).RoundTrip` とその内部の `network`
（`internal/reqguard/reqguard.go`）が、上記の全経路に対して次を提供します:

- **in-flight 合体**: 同一の GET/HEAD が同時に飛んだら1回の
  ネットワーク呼び出しを共有します。キーはメソッド＋URL＋`Accept`＋
  `Accept-Language`。`Range`、`Authorization`、`Cookie`、`If-*`、
  `Last-Event-ID` を持つリクエストは合体しません。本文が32MiBを
  超える場合は共有せず、フォロワーは各自取得します。
- **429 クールダウン**: 429 応答を受けると、そのホストは
  `Retry-After` の期間（`ParseRetryAfter` / `RetryDelay`、無い場合は
  5秒、1秒〜5分にクランプ）クールダウンに入ります。そのホストへの
  リクエストは、同時実行枠を取る**前に**クールダウン明けまで待ちます。
  待ちはコンテキストでキャンセルできます。
- **ホスト単位の同時実行上限**: 1ホストあたりネットワークリクエストは
  同時8件まで。枠は応答本文を閉じるまで保持します。
- **ストリーミングの例外**: `Accept: text/event-stream` のリクエストは
  合体も枠の対象にもならないため、長寿命のストリームがホストを
  飢えさせることはありません。
- **リーダーエラーの伝播**: 合体のリーダーが失敗したら、フォロワーは
  サーバーへ殺到せず同じエラーを受け取ります（コンテキスト
  キャンセルの場合だけ各自取得します）。

スクリプト起点の遷移ループはビューア側で別にガードします:
`navLoopGuard.allow` / `reset`（`cmd/gio-viewer/main.go`）は
10秒間に5回までのスクリプト遷移を許可し、超えたら5秒の静止期間まで
抑制します。ユーザーの操作による遷移（リンククリック・履歴・手動
リロード）でガードはリセットされます。

## プライベートネットワークのガード: `internal/privnet`

Issue #251 で、reqguard とは独立した2つ目のガードが入りました。
`internal/privnet` が Private Network Access を実装します。
公開オリジンのページは、プライベート・ループバック・
リンクローカル宛に到達できません（判定はホスト名が解決される
IP で行うため、DNS rebinding も対象です）。ローカルのページは
そのまま使え、config.toml の `[security] allow_private_network`
で個別の宛先だけ許可できます。経路ごとの対象範囲は次のとおりです。

- `fetch()` と `XMLHttpRequest`（経路2/3）:
  `executeCORSRequest` で各ホップごとに判定します。公開ホスト
  から LAN へ飛ぶリダイレクトは、そのホップを送る前
  （プリフライトも送る前）に止まります。
- `EventSource`（経路4）: （再）接続のたびに判定します。
  リダイレクトは文書オリジンに固定済みなので、ネットワークが
  変わりうるのは最初の宛先だけです。
- 動的スクリプト差し込み（経路5）: 取得前と各リダイレクト
  ホップで判定します。
- `WebSocket`（経路8）: ダイヤル前に判定します。ハンドシェイクは
  リダイレクトを追いません。
- Cache API（経路6）: リクエストは文書オリジンに固定されるため、
  宛先がプライベートなら文書もプライベート（許可）になります。
- ページとサブリソースの読み込み（経路1）: **対象外**です。
  ローダーのクライアントはトップレベル遷移と共有で、遷移は
  ユーザー自身の意図としてガードなしでなければならず、取得 API
  が文書のオリジンを運びません。[FAQ](faq-private-network-ja.md)
  も参照してください。

## 新しいリクエスト経路を足すときのルール

- 共有クライアントを使うこと。ローダー側は `netload.NewClient` /
  `NewPersistentClient`、セッション側は `getHTTPClient()`。
  `http.DefaultClient` や、既定トランスポートのままの新しい
  `http.Client` は使わない。
- ホストがクライアントを注入する場合（`Loader.Client`、
  `Session.SetHTTPClient`）も、同じ方法で構築されたクライアントで
  あることが前提です。ビューアはそうしています。
- 同じ PR でこの一覧に経路を追記すること（このファイルの日英両版）。
- サーバー到達回数を数えるテストを足すこと。
  `internal/scripting/reqguard_session_jswani_test.go` か、Python
  ダミーサーバーの E2E テストが手本です。

## Issue #142 の現状

調査で挙がったケースはすべて修正・テスト済みでマージされています。
PR #147 に記録した、受け入れた制限は次のとおりです:

- 合体のキーは `Accept` / `Accept-Language` のみ。他の応答可変
  ヘッダーがあるリクエストは、キーに含めるのではなく合体の対象外に
  なります。
- クールダウンがクライアントの30秒タイムアウトより長くなることが
  あります（待ちはリクエストのコンテキストで打ち切られるため、
  その場合は遅いリクエストと同様に失敗します）。
- 遷移ループガードはループを遅くしてログに残すもので、ページを
  永久に完全停止させるものではありません。
- ホスト枠は応答本文を閉じたときに解放されます。リポジトリ内の
  呼び出し側はすべて本文を閉じていることをレビューで確認済みです。
