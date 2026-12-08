# Issue #569 第3段調査: ハイドレーション不一致（#519）と 'bind' エラーの特定

調査日: 2026-12-08 / 対象: https://jp.mercari.com/ （Next.js / Turbopack、React 19.3.0-canary）
土台: 修正ブランチ `fix/messageport-task-569`（PR #577、MessagePort 配送のタスク化）
計測ブランチ: `measure/mercari-hydration-569c`（本ワークツリー）
計測ログ: `measure-logs/run2.err`（素の修正ブランチ＋計測）、`run3.err`（＋コメント保持実験）、`run4.err`（＋console 補完実験）、`run5.err`（＋Intl スタブ実験）
前段の正本: `~/workspace/asagao-569-work/INVESTIGATE-569.md`（第2段）、`~/workspace/asagao-mercari-work/INVESTIGATE-MERCARI.md`（第1段）

## 結論（要約）

PR #577 でデッドロックが解消した後に残った2つのブロッカーは、いずれもアサガオ側の互換性欠落で、**互いに独立**している（当初の「#519 のフォールバック再描画が bind エラーを誘発する」という見立ては誤り）。

1. **#519 の真因: `internal/dom` のパース変換がコメントノードを全て落とす。** React のハイドレーションは Suspense 境界のマーカーコメント（`<!--$-->`、`<!--$!-->`、`<!--/$-->`）を claim して dehydrated な境界を特定するが、アサガオの DOM にはコメントが1つも存在しないため、最初の境界（メタデータ境界）の claim でカーソルが null になり #519 になった。
2. **'bind' エラーの真因: `console.debug` が無い。** ページに同梱された Datadog RUM のロガーファクトリが `console` のメソッド写しに対して `.bind()` を呼ぶ。アサガオの console は `log/info/warn/error` の4メソッドしか持たず、`debug` が undefined のため `undefined.bind` の TypeError になった。throw は3件とも同じ根本原因（console 補完実験で3件全て消滅して実証）。
3. 両方を実験的に回避すると、**次の壁は `Intl is not defined`**（アサガオ／Sobek に Intl が皆無）。粗い Intl スタブを入れるとエラーは全て消え描画は開始するが、コミットには至らず停滞する（第4の層として未特定のまま残る。下記）。

## #519 の特定

### 計測手法

- react-dom チャンク内の throwOnHydrationMismatch（`r1`）と、その全呼び出し地点（プロパティ差分／textContent 比較、ホスト要素 claim、テキスト claim、テキストノード値比較、Suspense 境界 claim、useFormState の F マーカー探索、r4 の claim 前進チェック）にフックを注入し、投げた Fiber・ハイドレーションカーソル（rX）・親 Fiber を記録した（`internal/scripting/measure_hydration_sobek.go`、環境変数 `ASAGAO_MEASURE_569C=1`）。
- `.bind(` のレシーバガード（後述）と、Fiber の return チェーンからコンポーネントパスを合成する __mthrow ラッパを併用。

### 実測（run2、修正ブランチそのまま）

- #519 は1回、**tag13（Suspense）Fiber** から発生。パス: `tag13 < div < __next_metadata_boundary__ < tag7(Fragment) < z < f < p < y < b < u < special×7 < D`。
- フックは Suspense 境界 claim 地点（beginWork の `it()`）で発火し、**カーソル rX = null**。つまり境界の親要素（div）の未 claim 子ノードが尽きていた。
- 他の検査地点（textContent／テキスト値／ホスト claim 等）は一切発火していない。不一致は「属性やテキストの値の差」ではなく「境界マーカーそのものの不在」。

### DOM 比較（決定的証跡）

- 生 HTML（プロキシ経由で取得、548,108 バイト）にはコメントが6個ある: `$`×2、`/$`×3、`$!`×1。内訳:
  - `body > div[hidden]`: 中身は `<!--$-->` と `<!--/$-->` の2コメント**のみ**（＝メタデータ境界のセグメント。React パスの「div 配下の境界」と一致する）。
  - 検索ボックス内（`div.merAutocomplete ... div.inputContainer`）: `$!`（エラー境界）と `/$`、`<template>` を伴う。
  - `body` 直下: 本文境界の `$` と `/$`。
- 一方、`gao render -nojs -format dom` が出すアサガオ DOM のシリアライズには**コメントが0個**。
- ソース確認: `internal/dom/doc.go` の x/net/html → dom.Document 変換（walk）は ElementNode と TextNode だけを移し、末尾に「Comments, doctypes, and other node types are dropped.」と明記されている。scripting 層自体は `#comment` ノードを扱える（`document.createComment` 用に nodeName "#comment" の実装あり）が、パーサ由来のコメントはツリーに入らない。

### 因果の実証（run3）

計測ブランチでのみ、doc.go の walk に CommentNode → `#comment` 子ノードへの変換を追加（実験パッチ、非マージ前提）して再実行:

- DOM 要素数 365 → **371**（コメント6個分）。
- **#519 は発生しなくなった**（ハイドレーション系フックは全て沈黙）。ハイドレーションは完走したと判断できる。

なお、他の2境界（検索ボックスの `$!`、本文の `$…/$`）も同じくコメント依存であり、メタデータ境界は claim 順で最初に当たったに過ぎない。コメント欠落はページ全体の全 Suspense 境界に効く。

## 'bind' エラーの特定

### サイト特定（run2）

`.bind(` の全出現箇所にレシーバガードを注入（レシーバが null/undefined のときサイト名と現在の Fiber パスを記録）。1件だけ発火した:

- サイト: チャンク `35384fc...js` の #0。実体は **Datadog RUM のロガーファクトリ**（モジュール 390941）:
  ```js
  let t = console, n = { log: t.log, debug: t.debug, info: t.info, warn: t.warn, error: t.error };
  // 別エクスポート（プレフィックス付きロガー生成）:
  function(e){ return { debug: n.debug.bind(t, e), log: n.log.bind(t, e), ... } }
  ```
- レシーバは `n.debug` ＝ **`console.debug`**。発生時の Fiber パス: `special < body < html < tag7 < __next_root_layout_boundary__ < f < p < y < b < u < special×7 < D`（ルートレイアウト配下のコンポーネントの描画中）。
- アサガオ側の確認: `internal/scripting/session_sobek.go` の `install()` が作る console オブジェクトは **`log`、`info`、`warn`、`error` の4メソッドのみ**。`debug` を含む標準メソッド（trace/dir/table/assert/count/time/group/clear 等）は存在しない。ブラウザでは `console.debug` は常在するため、Datadog 側は存在を前提にしている。

### 残り2件の throw について

throw は計3件（fiber "special"（ルートレイアウト経路）×2、fiber "f"（別サブツリー）×1）だが、ガードが発火したのは1件だけ。残り2件のサイトはガードの対象外パターン（長いメンバー式の末尾・計算プロパティ等、静的書き換えで安全に包めない形）と判断した。切り分けは次の実験で行った。

### 因果の実証（run4）

プリルードで console に標準メソッド（debug/trace/dir/table/assert/count/time/group/clear 等、未定義のものだけ）を補完して再実行:

- **bind エラーは3件とも消滅**した。代わりに同じ Fiber・同じパスで `Intl is not defined` が3件出た（後述）。つまり残り2件も console メソッド欠落が原因で、同じコンポーネント群がロガー生成を通過した直後に次の欠落 API に当たった、という一連の流れが確認できた。
- 個別サイトの同定はできていないが、根本原因（console の標準メソッド欠落）としては3件とも確定とみなせる。

## 両者の因果関係

**独立である。** PR #577 のコメントでは「#519 → クライアント再描画 → その最中に bind エラー」という連鎖が示唆されていたが、run3（コメント保持でハイドレーションが成功した run）でも bind エラーは同じコンポーネントから発生した。すなわち bind エラーはフォールバック再描画の産物ではなく、ルートレイアウト配下の描画が走れば（ハイドレーション描画でもフォールバックでも）必ず当たる独立のブロッカーである。出現順序が run2 で「#519 → bind」だったのは、ハイドレーションが先に失敗し、その後の再描画で初めて当該コンポーネントの描画が進んだため。

## 次の壁: Intl（run4 / run5）

- console を補完すると、今度は同じ3経路で `Intl is not defined` が throw される。アサガオ（Sobek）には `Intl` グローバルが存在しない。
- ページ側の Intl 利用（ダンプした全チャンクの静的集計）: `Intl.DateTimeFormat`（多数、日付系ライブラリ）、`Intl.NumberFormat`、`Intl.RelativeTimeFormat`、`Intl.PluralRules`、`Intl.ListFormat`、`Intl.DisplayNames`、`Intl.Collator`、`Intl.getCanonicalLocales`。
- 粗いスタブ（format が String() を返す程度）をプリルードで入れた run5 では、**throw・console.error は全てゼロ**になり、フライトストリーム完走のまま描画が開始した（units=33、ルートレイアウト経路を描画）。しかし **コミットは0のまま停滞**し、アイテム数は110のままだった。Scheduler の再スケジュール（ensureRootIsScheduled）は繰り返し呼ばれるが unit は増えず、サスペンド（thenable throw）も記録されない。
- この停滞は**未特定**。候補として記録するに留める: (a) スタブの返値形状（formatToParts 等）が実物と違い、コンポーネント側が黙って待ち／空振りしている、(b) 何らかの thenable やイベントを待っているが計測フックの範囲外、(c) settle 判定の窓と描画進行の相性。本報告書の範囲（#519 と bind の特定）を超えるため深追いしていない。Intl の実実装後に再計測するのが筋である。

## 副次的な観測

- 計測の過程で、bind ガードの正規表現が `e.r(534930).createReactBrowserBailoutReason.bind(...)` のような「長いメンバー式の末尾」を誤って包み、1チャンクを構文エラーにした（run1）。前置文字ガード（`.`/`)`/`]` の直後のマッチを除外）で解消し、全チャンクの `node --check` 通過を確認済み。計測手法上の注意として記録する。
- プロキシ（ssh トンネル）が計測中に2回切断した（run2・run4 の初回が connection refused）。再起動で復旧するが、長時間計測では再接続の監視が要る。

## 修正範囲の提案（規模感つき）

1. **コメントノードの保持**（#519 の修正）: `internal/dom` の Parse（および ParseFragment）で CommentNode を `#comment` ノードとして子に保持する。scripting 層は `#comment` 対応済み。検証すべき波及: レイアウト・CSS が `#comment` 子を要素と誤認しないこと、`children`（要素のみ）と `childNodes`（全ノード）の JS 側の区別、行番号割り当て（assignLines）、シリアライズ（対応済み）。規模感は**小〜中**（変更自体は小さいが、DOM 全体に触れるため回帰確認の範囲が広い）。
2. **console の標準メソッド追加**（bind エラーの修正）: `internal/scripting/session_sobek.go` の install() に debug/trace/dir/dirxml/table/assert/count/countReset/time/timeEnd/timeLog/group/groupCollapsed/groupEnd/clear 等を追加する（当面は log と同じ出力経路でよい）。規模感は**小**。
3. **Intl の実装**（次の壁）: 最低限 `NumberFormat` / `DateTimeFormat` / `RelativeTimeFormat` / `PluralRules` / `ListFormat` / `Collator` / `DisplayNames` / `getCanonicalLocales`。Go 側では golang.org/x/text の number/date 系パッケージが土台になるが、書式仕様の再現は広い。規模感は**大**（段階導入が現実的: まず ja/en の基本書式から）。
4. Intl 実装後に run5 の停滞（コミット0）が再現するか再計測し、残れば第4段調査として切り分ける。

## 計測資産

- ブランチ `measure/mercari-hydration-569c`: `internal/scripting/measure_hydration_sobek.go`（ハイドレーション検査フック＋bind レシーバガード＋実験プリルード）、前段の `measure_fiber_sobek.go` / `measure_mp_sobek.go` の持ち込み配線、`internal/dom/doc.go` のコメント保持実験パッチ（このブランチ限り、マージしない）。
- ログ: `measure-logs/run2.err`〜`run5.err`（各 run のコンソール全量）、`run*.txt`（描画アイテム一覧、いずれも110）。
