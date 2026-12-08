# Issue #569 第2段調査: メルカリで React Scheduler ループが収束しない理由

調査日: 2026-12-08 / 対象: https://jp.mercari.com/ （Next.js / Turbopack、React 19.3.0-canary）
計測ブランチ: `measure/mercari-fiber-569`（前段 `measure/mercari-messageport` の計測を cherry-pick し、Fiber・フライトクライアント計測を追加）
計測ログ: `measure-logs/`（m569.log / m569b.txt / m569c.txt / m569d.txt / m569e.txt / m569f.txt）
前段の正本: `~/workspace/asagao-mercari-work/INVESTIGATE-MERCARI.md`

## 結論

未収束の理由は特定できた。**描画がサスペンドしている先は React Flight（RSC）のチャンク id=11（ストリーム行 `b` = ルートレイアウトのモデル）で、その行のバイト列は、まだ実行されていないインラインスクリプト（`self.__next_f.push`）の中にある。Scheduler ループがマイクロタスクドレインを占有し続けるため、そのインラインスクリプト群（ジョブ）が永久に実行されず、行が永遠に届かない。** ループとデータ到着が同じドレイン／ジョブ列を奪い合うデッドロックであり、制限時間を延ばしても絶対に収束しない（第1段で 60 秒・90,375 往復でも未収束だったことと整合する）。

ブラウザで起きないのは、MessageChannel の配送がマクロタスク（タスク）だからである。タスク境界ごとにパーサ挿入のインラインスクリプトが実行され、数タスク以内に行 `b` が届いてチャンクが解決し、ping で再描画が走ってループが終わる。アサガオは MessagePort 配送がマイクロタスクのため、タスク境界が消滅し、単一ドレインが無限に伸びる。

## ループの実測（計測 run m569e、制限 5 秒）

- throw は 2,850 回、**全て React error #460（SuspenseException センチネル）、全て同一 Fiber `z`、全て同一 thenable（id=1）**。
- throw の発生源は `use()` ではなく **lazy 初期化子（`az`）**（lazyPend=2,850 / usePend=0）。スタック: `az ← i（reconcileSingleElement の lazy 解決）← oY（reconcileChildren）← o4 ← ih（beginWork）← u_ ← us ← uJ`。
- thenable の正体: own プロパティは `status,value,reason`、`instanceof Promise` は true（prototype チェーンに Promise.prototype を持つ **フライトクライアントの Chunk クラス**）。`_init` はフライトの `initChunk`（`resolved_model` / `resolved_module` を処理する関数）で、lazy ラッパは `createLazyChunkWrapper` 相当。**Turbopack の JS チャンクでも、ライブラリの Promise でも、Next のセグメントキャッシュ Promise でもない。**
- チャンクにタグ付けした id は **11**（ストリーム上の 16 進表記では行 `b`）。内容は `["$","$1","h",{"children":[null,["$","$L31",...],["$","$L34",...]]}]` ＝ルートレイアウトの要素ツリー。2,850 回の全サンプルで status は `pending` のまま、一度も `resolved_model` にならなかった。
- サスペンド理由の遷移は毎サイクル `3（SuspendedOnAction 相当）→ 7（SuspendedOnRetry 相当）` のペア（各 2,850 回）。即時リトライ経路（解決済み thenable 用）は 0 回。ping リスナの装着は 1 回、**ping 発火はループ中 0 回**（後述の割り込み後に 1 回だけ発火）。
- **コミットは毎サイクル発生している**（DevTools フックで 2,850 回、finishedWork は毎回 HostRoot）。第1段の「コミットされない」は DOM 指標からの推定だったが、実際は「未変更のシェルツリーを毎回コミットしている」が正しい。DOM 要素数が 365 で不変なのはそのため。
- 再スケジュールの駆動源: ルートスケジューリングの関門 `ensureRootIsScheduled`（uQ）が 11,435 回（≒4 回/サイクル）呼ばれ、呼び出しスタックは **renderRootConcurrent の出口とコミット経路**が支配的。アプリ側のエフェクトや外部イベントではない。サスペンドした初期レンダリングについて、React は ping を待たずにレンダリングを即時再スケジュールし続ける。
- 1 サイクル ≒ 25 ユニット（root→`z` の経路約 12 Fiber × 2 パス）。MessagePort 往復は 5 秒で 5,734 回。
- 候補(ii)センサス: ループ中に叩かれた環境 API は **IntersectionObserver コンストラクタ 1 回のみ**。getBoundingClientRect / getComputedStyle / matchMedia / 各 Observer コールバック / fetch（Sentry 宛 1 件のみ）/ XHR はゼロ。動的 SCRIPT・LINK 挿入もゼロ。

## なぜチャンク 11 の行が届かないか（時系列の実測）

スクリプトは全 59 本。#1 が小規模チャンク、**#2 がエントリ（React＋ブートストラップ、390KB）**、#3 が Next ルーター＋フライトクライアント、#43〜59 がインラインスクリプト（主に `__next_f.push`）。

1. エントリ（#2）実行後、そのスクリプトの **post-script マイクロタスクドレイン** の中でフライトの ReadableStream リーダーが動き始める。この時点でリーダーが読めたのは **2 read・7,904 バイト・29 行**（行 0、9、7、5 とモジュール行まで）だけだった。初期ペイロード（チャンク 0）が解決し、ルーターがレンダリングを開始する。
2. レンダリングが `$Lb`（チャンク 11）に当たってサスペンド → Scheduler が MessagePort で自己投稿を始める → **このドレインが終わらない**。セッションの初期スクリプトは「1 ジョブ内で全スクリプトを順に実行し、各後にドレイン」する構造のため、ドレインが伸びる限り #3 以降のスクリプトが実行できない。
3. 行 `b` のバイト列はストリーム全体（279,466 文字 / UTF-8 で 459,644 バイト）の先頭 5%（14,157 文字目）にあるが、それを含む push はインラインスクリプト #43 以降にあり、**ループ中は一度も実行されない**。よってチャンク 11 は pending のまま、React は即時再スケジュールを繰り返す。
4. 5 秒の time limit がドレインを割り込みで殺すと、残りのスクリプトが全て実行され、リーダーは **14 read・459,644 バイト・91 行・done=true** まで完走し、チャンク 11 が解決して **ping が 1 回発火**した。つまりデータ経路（ReadableStream・TextEncoder・行パーサ）自体は健全で、唯一の障害はイベントループの飢餓である。

なお行 `b` 自体は HTML に完全に含まれており、ネットワーク取得の問題でも、行パーサのデシンクでもない（割り込み後は同じパーサが全行を処理した）。

## 候補の真偽

- **候補 (i)（Suspense リトライ／動的スクリプト load 未発火）**: 「thenable を投げ続ける Suspense リトライ」という枠組み自体は正しかった（投げられているのはフライトチャンク）。ただし供給源の本命だった「Turbopack 遅延チャンクの完了通知（動的スクリプトの load イベント）」は**否定**。動的スクリプト挿入は全 run で 0 件で、計測ビルドで load を発火させる実験（`ASAGAO_MEASURE_569_FIRELOAD=1`、run m569f）でもループの構造は全く変わらなかった（throw 1,073 回・全て #460・同一チャンク）。待っているのは JS チャンクではなく **RSC ストリームの行**であり、届かない理由はチャンク読み込み機構ではなくジョブの飢餓である。
- **候補 (ii)（環境差による再描画循環）**: **否定**。ジオメトリ／オブザーバ／matchMedia 系 API はループ中に実質使われていない（上記センサス）。再描画の駆動は React 内部の即時再スケジュールのみ。

## 副次的な観測

- `document.readyState` が **undefined**（asagao の DOM 未実装）。ブートストラップは `"loading"===document.readyState` が偽になるため DOMContentLoaded でなく `setTimeout` でストリームを閉じる経路に入る。本件の主因ではない（DOMContentLoaded 自体は全スクリプト実行後に発火することを確認、ストリームも割り込み後に正常に閉じた）が、独立した小さな互換性欠落として別 Issue 化の価値がある。
- `childElementCount` も undefined のため計測側の main 子要素数は取れなかった（本筋とは無関係）。
- 行ディスパッチのログに、'I' 行と行 9 の間で `id=0 tag='H'` のディスパッチが 4 件記録された。発生源は未特定（デバッグチャネル用の第 2 レスポンス等の可能性がある）。因果経路上にはない。
- 割り込み後の未確定点: ストリーム完走と ping 発火の後も、最終スナップショットは 110 アイテムのシェルのままだった。再試行レンダリングが render の settle 窓の中で完了しないのか、後続チャンクで再度サスペンドするのかは今回の計測では切り分けていない（ドライバセッションで明示的に待つ探査が必要）。

## 次に直すべき範囲の提案

1. **本丸: MessagePort 配送をマイクロタスクから「タスク（ジョブ）」にする**（`internal/scripting` の MessageChannel/MessagePort 実装とジョブキュー）。配送をセッションのジョブとして投入すれば、Scheduler の自己投稿がドレインを伸ばさなくなり、スクリプト・タイマ・ストリーム等の他ジョブと FIFO で交互に実行される。ブラウザのセマンティクスにも一致する。規模感は中（実装数百行＋テスト。ジョブ順序の不変条件、#496 のコールバック系メモリ方針、settle 判定への影響を確認しながら進める必要がある）。
2. 代替の小規模緩和: `drainMicrotasks` に「連続ドレインの上限＋保留ジョブへの譲り」を入れる。規模は小さいが、マイクロタスク意味論を歪めるため本丸より筋が悪い。やるなら 1 の前段の実験として。
3. **やっても直らないもの**: time limit の引き上げ（実証済み）、動的スクリプトへの load 発火（本件と無関係）。
4. 別件として `document.readyState` の実装（小）。

## 計測資産

- ブランチ `measure/mercari-fiber-569`: `internal/scripting/measure_fiber_sobek.go`（プリルード＋React/フライトへのソースパッチ）、`module_sobek.go` / `session_sobek.go` / `dynscript_sobek.go` の計測フック。環境変数 `ASAGAO_MEASURE_569=1` / `ASAGAO_MEASURE_569_FIRELOAD=1`。
- ログ: `measure-logs/m569e.txt`（決定版の全計測）、`m569f.txt`（FIRELOAD 実験）、`m569c.txt`（スクリプト実行順）、`m569d.txt`（チャンク id 特定）。
