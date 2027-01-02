# 未実装の HTML タグ・CSS プロパティ・JS オブジェクト一覧

[English](unsupported.md)

この文書は、`asagao-browser`（レイアウトエンジン `html2pdf-go`、Gio ビューア `internal/viewer`、および `-tags asagao_js` で有効になる JavaScript ランタイム `internal/scripting`）において**現在実装されていない**主要な HTML タグ、CSS プロパティ、JavaScript オブジェクト（Web API）を一覧化したものです。

実装済みの範囲については [対応範囲リファレンス](reference-ja.md) および [ブラウザの作り方](building-a-browser-ja.md) を参照してください。

---

## 1. 未実装の HTML タグ

組み込み（UA）スタイルシート（`internal/css/cascade.go`）およびレイアウトエンジン（`internal/layout/`）に特別な処理を持たない要素は、未知の要素と同様に `display: inline` としてテキスト内容だけが描画されます（`display: none` 指定の要素は非表示）。以下は、HTML 標準の要素のうち現在未実装または要素固有の描画・機能が未対応のタグ一覧です。

### 文書メタデータ

| タグ | 現状・未対応内容 |
|---|---|
| `<base>` | `href` はブラウザで有効（サブリソース・リンク・フォーム送信先がそれを基準に解決される。ローカルファイルでは、サブリソースはファイル自身のディレクトリかその内側のディレクトリを指す場合だけ追随する（シンボリックリンクは解決先の実体パスで判定し、自動読み込みで文書のファイル読み取り範囲を親や兄弟のツリーへ広げないため）。リンクとフォーム送信先はどこを指しても追随し、スクリプトの URL 解決も URL として追随する）。`target` は適用される: リンクの `target`、フォームの `target`／ボタンの `formtarget` が `<base target>` より優先され、`_self`・`_parent`・`_top` は現在のタブで開き（フレームはない）、`_blank` と名前付きターゲットは新規タブで開く（名前付きターゲットは再利用せず、毎回新しいタブを開く）。スクリプトの URL 解決（fetch、`XMLHttpRequest`、動的スクリプト、`EventSource`、`WebSocket`、Cache API、`location`、`history`）は文書の基準 URL を使い、`<base>` 要素への後からの編集にも追随する。ライブラリ変換では相対パスは引き続き `BaseDir` 基準。 |
| `<link>`（`rel="stylesheet"` 以外） | `icon`、`preload`、`preconnect`、`canonical`、`alternate` 等は無視される（スクリプトが挿入した `<link>` については下の JavaScript API の制限を参照）。 |
| `<meta>` | `viewport` は `width`（CSS ピクセルの数値のみ）だけに対応する。連続レイアウト（PNG 出力などページ分割しない出力）では、呼び出し側がビューポートを指定しない場合にレイアウト幅になる。GUI ブラウザでは、ウィンドウより大きい幅を指定するとその幅でレイアウトされ（見える範囲と `innerWidth` / `innerHeight` も同じ倍率で拡大）、固定幅のページが切れない。ウィンドウより小さい幅は無視される。`device-width`、その他の viewport キー、OGP 等は未対応。`http-equiv="refresh"` は GUI ブラウザで元の HTML にある指定にのみ対応。HTTP の `Refresh` ヘッダーと動的に追加した指定は未対応。 |

### セクション・見出しグループ

| タグ | 現状・未対応内容 |
|---|---|
| `<hgroup>` | ブロック配置のみ。見出しグループ化は未対応。 |

### テキスト意味づけ・ルビ・双方向

| タグ | 現状・未対応内容 |
|---|---|
| `<q>` | 引用符の自動付与（`“…”`、入れ子では `‘…’`）に対応。`lang` 属性による言語別の引用符切り替え（日本語の「」等）や CSS の `quotes` プロパティは未対応。 |
| `<abbr>`, `<time>`, `<data>` | ツールチップ・装飾等の専用処理は未対応。 |
| `<bdi>`, `<bdo>` | 双方向テキスト（BiDi）の隔離・上書きは未対応。 |
| `<ruby>`, `<rt>`, `<rp>` | ルビは区間ごとの注釈割り当てに対応（`<rb>` による区間分け、`rt` との交互配置、`<rbc>`/`<rtc>` の対応、入れ子のルビ）。縦書きでのルビは未対応（縦書き自体が未対応）。 |

### 表の補助要素

| タグ | 現状・未対応内容 |
|---|---|
| `<colgroup>`, `<col>` | 列幅（`width` 属性と CSS の `width`、`span` 対応）は有効で、背景色は行とセルの下に描かれる。その他の列単位のスタイル（罫線・`visibility`・背景画像）は無視される。 |

### 埋め込み・メディア・グラフィックス

| タグ | 現状・未対応内容 |
|---|---|
| `<svg>` | インライン `<svg>` は SVG 画像のラスタライザでインライン画像として描画する（プレゼンテーション属性の `currentColor` は計算済みの文字色を使う）。SVG の CSS（`<style>` や図形の `style` 属性）、フィルタ、マスク、アニメーションは未対応。`<text>`（`<tspan>` を含む）と `data:` URI の `<image>` は重ね描きの段階で基本的なスタイル（フォントのファミリー・サイズ・太さ・スタイル、`fill`、`text-anchor`、`textLength`、下線、`preserveAspectRatio`）に限って描画する。`transform` を持つ要素と外部参照の `<image>` は描画しない。 |
| `<math>` | MathML の数式レイアウトは未対応。 |
| `<canvas>` | 領域を確保し、スクリプトが Canvas 2D API で描いた内容を表示する（段階 1・2。リファレンス参照）。WebGL などほかのコンテキストは未対応で、`getContext` は `null` を返す。 |
| `<picture>`, `<source>` | レスポンシブ画像・メディアソースの選択は未対応。 |
| `<video>`, `<audio>`, `<track>` | 動画・音声の再生、コントロール描画、字幕トラックは未対応。 |
| `<map>`, `<area>` | イメージマップのクリッカブル領域は未対応。 |
| `<object>`, `<embed>` | UA で `display: none` となり、外部オブジェクトの埋め込みは未対応。 |
| `<portal>`, `<fencedframe>` | 埋め込みコンテキストは未対応。 |

### フォーム関連

| タグ | 現状・未対応内容 |
|---|---|
| `<fieldset>`, `<legend>` | 対応。legend が上の枠線にまたがる描画も含む。角丸の枠線では上の線は legend の後ろでも途切れない。 |
| `<optgroup>` | ドロップダウン内のグループ見出し表示は未対応（`internal/form` の `disabled` 判定のみ実装）。 |
| `<datalist>` | 入力補完候補 UI は未対応（`internal/form` の送信除外のみ実装）。 |
| `<output>` | 計算結果出力要素の専用処理は未対応。 |

> 補足:
> - `<input>` は `text` / `search` / `password` / `email` / `url` / `tel` / `number` / `checkbox` / `radio` / `submit` / `reset` / `button` / `image` / `range` / `hidden` に対応しています。`range` はスライダーとして描画されポインタで操作できます（キーボード操作、縦向き、`::-webkit-slider-thumb` のスタイル指定は未対応）。`date` / `datetime-local` / `month` / `week` / `time` / `color` には専用 UI がなくテキスト欄として描画され、`file` のファイル選択 UI も未実装です。

### インタラクティブ・Web Components・スクリプト

| タグ | 現状・未対応内容 |
|---|---|
| `<slot>` | slot の投影に対応（名前付き・デフォルト・フォールバック）。未対応: `:host` / `::slotted()` のスタイリング。割り当て系 API はスクリプト向けに実装済みです（Issue #866）: `assignedNodes()` / `assignedElements()`（`flatten` オプションを含む）、`assignedSlot`、`HTMLSlotElement` の `name` 反射。名前付きの割り当てはツリー順で同名の最初の slot が受け取り、`flatten` は入れ子の slot を再帰的に展開し、closed なシャドウツリーの slot に対する `assignedSlot` は null になる。命令的な slot 割り当て（`attachShadow({slotAssignment: "manual"})`、`ShadowRoot.slotAssignment`、`slot.assign()`）と `slotchange` イベントに対応する（Issue #956）。割り当てはスタイル計算時に決まるため、スクリプトによる変更は次の再レイアウトで反映される。 |
| `<dialog>`（モーダル機能） | `show()` / `showModal()` / `close()` と `open` プロパティは対応。状態エラー（開いている dialog への `showModal()` と、モーダルな dialog への `show()` は `InvalidStateError`）も含む。`requestClose()` にも対応。`showModal()` で開いた dialog は `fixed` で配置されてビューポート中央に置かれ、背後に `::backdrop` が描かれ、ブラウザでは Esc で最前面のものが閉じる（先にキャンセル可能な `cancel` イベントが発火する）。制限: `::backdrop` は `background` / `background-color` のみ対応で（`::backdrop` 自身に宣言したカスタムプロパティは適用されない）、top layer はなく（重なり順は `z-index` に従う）、ページの他の部分の不活性化とフォーカストラップもない。`show()` で開いた dialog は通常のブロックボックスとして配置される。 |
| `<template>`（JS API） | UA で `display: none` になる。`template.content`（`DocumentFragment`）に対応しており、パースした内容はツリー外のフラグメントへ移され、`innerHTML` もそれを読み書きする。`cloneNode(true)` は内容も複製し、浅い複製の内容は空になる。 |
| `<script type="module">` | モジュールスクリプトは通常のスクリプトの後に、本物の ES モジュールとして実行されます。静的 `import` / `export`、トップレベル await、動的 `import()` が使えます。インポートされたモジュールは http/https で取得し（1 件あたり 8 MiB まで）、インポート元モジュールの URL を基準に解決します。裸の指定子はページの `<script type="importmap">` で解決します（`imports` のみ対応。`scopes` は無視し、最初の有効なインポートマップだけを使います）。それ以外のスキーム（`file:`、`data:`）はインポートできず、インポートは並列に先読みせず同期的に取得します。 |

---

## 2. 未実装の CSS プロパティ

対応プロパティの正本は `internal/css/supported.go` と `internal/css/style.go` にあります。ここに載っていないプロパティは適用時に無視されます（`-warn` で警告出力）。以下は主要な未実装 CSS プロパティの一覧です。

### ボックスモデル・サイズ制約・はみ出し

| カテゴリ | 未実装プロパティ |
|---|---|
| ボックス計算・サイズ制約 | `box-sizing`, `min-width`, `max-width` |
| 高さ（制限付き） | `height`（通常ブロックでは内容ボックスの最小の高さとして、`img`、`iframe`、表セルの最小行高では有効。パーセント指定は包含ブロックの高さを追跡していないため auto 扱いになり、内容が height より高くても切り取られない） |
| はみ出し・クリップ | `overflow`, `overflow-x`, `overflow-y`, `overflow-clip-margin`, `clip-path`, `resize`。`clip` は `auto` と空の `rect()` に対応します。 |
| 封じ込め（制限付き） | `contain` は対応していますが、`layout`、`style`、`paint` は解析されても効果がありません。`content-visibility` |
| 論理プロパティ | `inline-size`, `block-size`, `min-inline-size`, `max-inline-size`, `min-block-size`, `max-block-size`, `margin-inline`, `margin-inline-start`, `margin-inline-end`, `margin-block`, `margin-block-start`, `margin-block-end`, `padding-inline`, `padding-inline-start`, `padding-inline-end`, `padding-block`, `padding-block-start`, `padding-block-end`, `inset-inline`, `inset-block`, `border-inline-*`, `border-block-*`, `border-start-start-radius` 等 |

### レイアウト・配置

| カテゴリ | 未実装プロパティ・値 |
|---|---|
| ポジショニング | `position: sticky` の横方向のスクロールピン留め（`left` / `right` の inset。縦方向のピン留めと `fixed` のビューアでのピン留めは対応済みで、ピン留めはブロックレベルのボックスが対象です） |
| `display` の未対応値 | `inline-block`, `inline-table`, `inline-grid`, `contents`, `flow-root`, `table-column`, `table-column-group`, `table-header-group`, `table-footer-group`（いずれもインライン扱い。ただしブロックレベルの内容を含む `inline-block` はブロックコンテナとしてレイアウト。`flex`、`inline-flex`、`grid` は対応済み） |
| Flexbox | `flex-flow`, `order`（`flex` ショートハンドを含む他の flex プロパティは対応済み） |
| CSS Grid | `inline-grid`、`grid-template`・`grid-template-areas`・`grid-template-columns`・`grid-template-rows`・`grid-area` の[対応範囲](reference-ja.md#7-対応-css-プロパティ)外の値（`grid-area` の線番号と `span`）、`grid-auto-columns`, `grid-auto-rows`, `grid-auto-flow`, `grid-column`, `grid-column-start`, `grid-column-end`, `grid-row`, `grid-row-start`, `grid-row-end` |
| ボックス整列・間隔 | `justify-items`, `justify-self`, `align-content`, `place-content`, `place-items`, `place-self`（`justify-content`, `align-items`, `align-self`, `gap`, `row-gap`, `column-gap` は対応済み） |
| マルチカラム | `columns`, `column-count`, `column-width`, `column-rule`, `column-rule-width`, `column-rule-style`, `column-rule-color`, `column-span`, `column-fill` |

### フォント・テキスト・書字方向

| カテゴリ | 未実装プロパティ |
|---|---|
| フォント詳細 | `font-variant`, `font-variant-*`, `font-stretch`, `font-feature-settings`, `font-variation-settings`, `font-kerning`, `font-optical-sizing`, `font-size-adjust`, `font-synthesis` |
| 文字・単語間隔 | `letter-spacing`, `word-spacing`, `tab-size` |
| テキスト整形 | `text-transform`, `text-overflow`, `text-shadow`, `text-align-last`, `text-justify`, `text-wrap` |
| テキスト装飾詳細 | `text-decoration-color`, `text-decoration-style`, `text-decoration-thickness`, `text-decoration-skip-ink`, `text-underline-offset`, `text-underline-position`, `text-emphasis`, `text-emphasis-*`（また `text-decoration` の `line-through` / `overline`） |
| 空白・折り返し | `white-space`, `word-break`, `overflow-wrap`（`word-wrap`）, `line-break`, `hyphens` |
| 垂直揃え | 表のセルの `vertical-align`（インライン要素では対応済み） |
| 書字方向・縦書き | `direction`, `unicode-bidi`, `writing-mode`, `text-orientation`, `text-combine-upright` |
| 改ページ制御（行数） | `widows`, `orphans` |

### 視覚効果・背景・枠線

| カテゴリ | 未実装プロパティ |
|---|---|
| 透明度・可視性 | 0 と 1 の間の `opacity` が作るスタッキングコンテキスト（ツリー順から外れて描かれる子孫と、ページをまたいで分かれたグループは別々のグループとして合成。リファレンス参照）、`visibility` |
| 影・アウトライン | `text-shadow`, `outline`, `outline-width`, `outline-style`, `outline-color`, `outline-offset` |
| 背景詳細 | `background-attachment`, `background-clip: text`, `background-blend-mode`（複数レイヤー、グラデーションへの `background-size` / `background-position` / `background-repeat` の適用、グラデーションのカラーヒント、`background-repeat` の `space` / `round`、`background-position` の端オフセット形式も未対応） |
| 枠線画像 | `border-image`, `border-image-source`, `border-image-slice`, `border-image-width`, `border-image-outset`, `border-image-repeat` |
| ブレンド・フィルタ・マスク | `mix-blend-mode`, `isolation`, `filter`, `backdrop-filter`, `mask-mode`, `mask-origin`, `mask-clip`, `mask-composite`（`mask-image` はアイコンのパターン＝`background-color` をマスクのアルファで切り抜く形のみ対応。リファレンス参照） |
| UI 色 | `accent-color`, `color-scheme`, `caret-color` |

### 変形・アニメーション・トランジション

| カテゴリ | 未実装プロパティ |
|---|---|
| 変形（Transforms） | `translate` / `translateX` / `translateY` / `translate3d` 以外の関数を含む `transform` 値（translate のみのリストは対応済み。リファレンス参照）、`transform-origin`, `transform-style`, `transform-box`, `perspective`, `perspective-origin`, `backface-visibility`, `translate`, `rotate`, `scale` |
| トランジション | `transition`, `transition-property`, `transition-duration`, `transition-timing-function`, `transition-delay`, `transition-behavior` |
| アニメーション | `animation`, `animation-name`, `animation-duration`, `animation-timing-function`, `animation-delay`, `animation-iteration-count`, `animation-direction`, `animation-fill-mode`, `animation-play-state`, `animation-composition` |
| 最適化ヒント | `will-change` |

上の表の `transition` と `animation` のプロパティは解釈され、JavaScript が有効なときはそのイベントが発火します（[リファレンス](reference-ja.md#スクリプト-イベント)を参照）。ただし、視覚的にアニメーションすることはありません。

### 表・置換要素・生成コンテンツ

| カテゴリ | 未実装プロパティ |
|---|---|
| 表 | `border-collapse`, `border-spacing`, `table-layout`, `caption-side`, `empty-cells` |
| 置換要素 | `image-rendering` |
| 生成コンテンツ・カウンタ | `quotes`, `counter-reset`, `counter-increment`, `counter-set`, `@counter-style` |

### ユーザー操作・スクロール

| カテゴリ | 未実装プロパティ |
|---|---|
| ポインタ・外観 | `cursor`, `pointer-events`, `touch-action`、`appearance`（`checkbox` / `radio` の input に対する `none` を除く。[フォーム部品](reference-ja.md)を参照） |
| スクロール | `scroll-behavior`, `scroll-margin`, `scroll-margin-*`, `scroll-padding`, `scroll-padding-*`, `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop`, `overscroll-behavior`, `overscroll-behavior-*`, `scrollbar-width`, `scrollbar-color`, `scrollbar-gutter` |

### 関連する未対応の CSS 構文・機能

- **カスタムプロパティ・関数**: `var()`、`calc()`、`min()`、`max()`、`clamp()`、`attr()`、`env()`、および線形・放射状・円錐グラデーション（と `repeating-` 系）に対応しています（[リファレンス](reference-ja.md)を参照）。未対応: `calc()` の中の `min()`・`max()`・`clamp()`、その他の数学関数（`round()`、`mod()`、`sin()` 等）、`attr()` の `type()` 形式、`safe-area-inset-*` と `keyboard-inset-*` 以外の `env()` 名、グラデーションのカラーヒント。
- **カスケード・キーワード**: `!important`（レイヤー間の優先順位の逆転を含む）、`inherit`、`initial`、`unset`、`revert`、`revert-layer`、`all` に対応しています。
- **セレクタ**: 動的擬似クラス（`:hover`, `:focus`, `:target` 等。スタイルシートでは一致せず、スクリプトのクエリでは `:target` と `:focus` 系だけが文書の状態に従う）、その他の未対応の擬似クラス（`:disabled` 等。一致しない）、`::before`、`::after`、`::selection`、`::backdrop` 以外の擬似要素（`::placeholder`、`::marker` 等）は解釈されますが描画されず、`-warn` が報告します。スクリプトのクエリでは、既知の擬似要素を名指しするセレクタは有効で何にも一致せず、未知の擬似要素は `SyntaxError` になります。`:lang()` には対応し、要素自身または最も近い祖先の `lang`（または `xml:lang`）属性に対して照合します（Issue #866）。フォームの妥当性擬似クラス（`:valid`, `:invalid`, `:required`, `:optional`, `:read-only`, `:read-write`, `:in-range`, `:out-of-range`）には対応し、現在のフォーム状態で評価します（Issue #866）。`:host` / `:host(...)` は、スクリプトのクエリがシャドウルートをスコープにするとき一致します。`::before` と `::after` で使える `content` は[リファレンス](reference-ja.md#4-css-セレクタ)を参照してください。通常の要素に対する内容の置換、カウンタ、引用符キーワード、画像、代替テキストは未対応です。属性セレクタ、結合子（`>`, `+`, `~`）、`:is()`、`:where()`、`:has()`、`:nth-child(an+b of S)` と `:nth-last-child(an+b of S)`、および[リファレンス](reference-ja.md#4-css-セレクタ)に記載した構造擬似クラスに対応しています。CSS ネスト（`&`）と、複合でないセレクタを引数に取る `:not()` は未対応です。
- **アットルール**: `@media`, `@supports`, `@layer`, `@container`, `@scope`, `@property`、ローカルファイルの `@import`、名前なし・名前付きの `@page` とテキストのマージンボックスに対応しています（近似については[リファレンス](reference-ja.md#アットルール)を参照: `@container` の幅と高さの条件は実際のコンテナに対して評価されますが、`style()` と `scroll-state()` のクエリは一致せず、flowing button を除く置換要素には封じ込めは適用されず、`inline-size` / `block-size` の別名も、本来は `@container` のものですが `@media` で受け付けられ、クエリコンテナの適格性は対応済みのボックスモデルに従い通常フローの inline、table、ruby、置換要素、フォームコントロールのボックスを除外し、`::selection` と `::backdrop` を対象とする `@container` ルールは無視され、`getComputedStyle` はレイアウト済みの値ではなくコンテナの指定幅から求めた近似結果を返し、`@scope` の limit は無視されます）。`@font-face` はローカルの TTF / OTF / TTC に対応し、`local()`、`data:`、WOFF / WOFF2、可変フォントのウェイト範囲、`unicode-range` は未対応です。解釈はされるが視覚的な効果がないもの: `@keyframes`（名前は記録され、JavaScript が有効なときはアニメーションイベントが発火します。補間も描画もされません）と `@counter-style`（独自カウンタはない）、`@property` の `syntax` と `inherits`。未対応: リモートの `@import`、`@page` の擬似クラス、flex・grid コンテナ、表、fieldset、高さ指定のあるブロックの内部での個別のページ切り替え、マージンボックスの画像・任意のカウンタ・複数行の組版、`@namespace`。
- **色・単位**: CSS の名前付き色すべて、`hsl()` / `hsla()` / `hwb()` / `lab()` / `lch()` / `oklab()` / `oklch()` / `color-mix()`（`srgb` と `srgb-linear`）、`currentColor`、`light-dark()`（常にライト側の色を使用）、システムカラー（ライトテーマ前提の固定値）、色成分内の `calc()`（数値とパーセントのみ）、`pc`、`ch`、`ex`、ビューポート単位（`vw`, `vh`, `vmin`, `vmax` とその `s`/`d`/`l` 版）、コンテナ単位（`cqw`、`cqh`、`cqi`、`cqb`、`cqmin`、`cqmax`）に対応しています。`ch` はフォントの「0」の前進幅から測り、`ex` は 0.5em で近似し、`s`/`d`/`l` のビューポート版は通常のものと同じで、コンテナ単位はその軸のコンテナがないとき軸ごとに対応するビューポート単位に代替されます（高さ軸には `size` コンテナが必要です）。未対応: `fr`（長さではない）、`vi`, `vb`, `lh`, `rlh`, `cap`, `ic`, `Q`、`color()`、相対色構文、色相の位置での角度単位の `calc()`、他の色空間での `color-mix()`。

---

## 3. 未実装の JavaScript オブジェクト・Web API

JavaScript は `-tags asagao_js` ビルド時に `jswani` 上で動作します（通常ビルドでは JS 自体が無効）。現在、`window` / `document`（`document.cookie` を含む）/ `Node` / `Element` / `HTMLElement` / `HTML*Element`（`instanceof` 用のプロトタイプ群）/ `console`（`log` / `info` / `warn` / `error` / `debug` / `assert` / `count` / `countReset` / `time` / `timeLog` / `timeEnd` に加え、近似として `trace` はスタックを出さず、`dir` / `dirxml` / `table` は構造表示をせず引数を平坦に出力し、`group` / `groupCollapsed` はインデントせず、`groupEnd` / `clear` / `profile` / `profileEnd` は何もしない）/ `screen` / `location`（`assign` / `replace` / `href` 代入 / `reload` による遷移を含む。遷移はホストへ通知される）/ `history` / `navigator`（基本情報のみ）/ `performance` / `Performance` / `PerformanceObserver` / `localStorage` / `sessionStorage` / `cookieStore` / `caches`（インメモリ、`add` と `addAll` は同一オリジンの HTTP(S) に限定）/ `indexedDB`（Windows、macOS、Linux、および対応する BSD では HTTP(S) のデータをプロファイル・オリジン別にディスク保存。データベースごとに最大 32 MiB。それ以外のセッションではメモリに保存）/ `XMLHttpRequest` / `fetch` / `Headers` / `Request` / `Response` / `FormData` / `AbortController` / `AbortSignal` / `EventSource`（HTTP(S)、自動再接続あり）/ `TextEncoder` / `TextDecoder` / `Blob` / `File` / `FileReader` / `ReadableStream` / `WritableStream` / `TransformStream` / `ByteLengthQueuingStrategy` / `CountQueuingStrategy` / `atob` / `btoa` / `structuredClone` / `crypto`（一部）/ `DOMException` / `URL` / `URLSearchParams`（順序保持。`get` / `getAll` / `has` / `append` / `set` / `delete` / `keys` / `values` / `entries` / `forEach` / `toString`）/ タイマー（`setTimeout` / `setInterval`）/ スケジューリング関数（`queueMicrotask`, `requestAnimationFrame` / `cancelAnimationFrame`, `requestIdleCallback` / `cancelIdleCallback`）が実装されています。

スクリプトの Cookie API では、スクリプトから書き込んだ Cookie を参照できます。HTTP の Cookie ジャーが設定されていれば、書き込みはジャーにも反映されます。サーバーが設定した Cookie は HTTP のジャーで管理されます。

以下は現在未実装の主な JavaScript オブジェクト・コンストラクタ・Web API の一覧です。

### Fetch・ネットワーク・リアルタイム通信

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `WebSocket` | `asagao_js` と `asagao_websocket` の両方のタグを付けたビルドでのみ利用可能。`just build` と両方のリリースバイナリで有効。圧縮拡張（permessage-deflate）は未対応で、`https:` 文書からの平文 `ws:` 接続は拒否する。 |
| `WebTransport` | HTTP/3 ベースの双方向通信は未実装。 |
| `RTCPeerConnection`, `RTCDataChannel`, `RTCSessionDescription` | WebRTC は未実装。 |

### バイナリ・エンコーディング・ストリーム・ファイル

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `FileList` | ファイル入力の `FileList` コレクションは未実装（`Blob` / `File` / `FileReader` は実装済み）。 |
| `CompressionStream`, `DecompressionStream` | gzip / deflate 圧縮・展開ストリームは未実装。 |

### DOM・イベント・オブザーバー・CSSOM

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `PointerEvent`, `TouchEvent`, `SubmitEvent`, `ProgressEvent`, `MessageEvent`, `HashChangeEvent`, `PopStateEvent`, `StorageEvent` | これらのイベントコンストラクタは未実装（`Event` / `CustomEvent` / `UIEvent` / `MouseEvent` / `KeyboardEvent` / `InputEvent` / `FocusEvent` / `WheelEvent` / `CompositionEvent` / `ErrorEvent` と `dispatchEvent()` は実装済み。リファレンスの「Scripting: events」参照）。ホストから配送されるイベントは `click` / `submit` / `input` / `change` / `toggle` / `focus`・`blur`・`focusin`・`focusout` / `mousedown`・`mouseup` / `keydown`・`keyup` / `DOMContentLoaded` / `load` / `popstate` / `hashchange` と XHR / cookieStore / IndexedDB のイベント。 |
| `Text`, `Comment`, `NodeList`, `HTMLCollection`, `DOMTokenList`, `DOMStringMap` | コレクションのコンストラクタは未実装（インターフェースは `instanceof` 用のプロトタイプとして存在）。`querySelectorAll` 等は `item()` と `namedItem()` を持つ静的な `NodeList` 近似を返すが、`getElementsByTagName()` / `getElementsByTagNameNS()` / `getElementsByClassName()`、`children`、`select.options` は本物の生きた `HTMLCollection` を返します（Issue #866）。インデックス付きプロパティと名前付きプロパティはツリーに追従し（名前は、任意の名前空間の要素の `id`、次に HTML 名前空間の要素の `name` の順）、対応するインデックスと名前は代入・`delete`・`Object.defineProperty` を拒否し、自前の expando プロパティは名前付きプロパティより優先され、`item()` の引数は WebIDL の `unsigned long` と同じ変換を受け、`form.elements` はサブクラスの `HTMLFormControlsCollection` を返します。`element.dataset` は `data-*` 属性の生きたビューで、プロパティ名は属性の順序で列挙されます。`classList`、`relList`、`output.htmlFor`、`iframe.sandbox`、`link.sizes` の背後にある DOMTokenList オブジェクトは、`DOMTokenList` の stringifier タグと Array.prototype の反復ビューを持ちます。`node.childNodes` はノード（および文書）ごとに固有の永続的で生きた `NodeList` を返し、変更系の経路で同期されます（Issue #866）。`Attr` と `NamedNodeMap` は専用のインターフェース型として実装済みです（属性は `Attr` ノードで、`element.attributes` は要素に固有の永続的で生きた `NamedNodeMap` です。`Range` の行を参照）。ただし、どちらのインターフェースも直接コンストラクトはできません。 |
| `DOMParser`, `XMLSerializer` | `DOMParser.parseFromString()` は実装済み（Issue #866）。`text/html` は HTML パーサーで、XML 系（`text/xml`、`application/xml`、`application/xhtml+xml`、`image/svg+xml`）は名前空間対応の XML パーサーで処理し、DOCTYPE／内部実体、CDATA セクション、コメント、処理命令に対応します。整形式エラーでは例外を投げず `parsererror` 文書を返します。パースした文書内のスクリプトは実行されず、主文書へ `importNode` / `adoptNode` / `cloneNode` で移しても実行されません（"already started" として扱います）。`text/html` の文書でもスクリプト要素はツリーに残るため、`querySelector('script')` で見つかります（Issue #907）。パースした文書は `Document`（`XMLDocument` ではない）で、`URL` / `documentURI` / `baseURI` にはパーサーが属する文書の現在の URL（`history.pushState()` 後も含む。iframe のウィンドウのパーサーなら、メソッドの取得元のウィンドウによらず iframe 文書の URL）を引き継ぎ、`styleSheets` には自身の `<style>` 要素が並びます（スタイルシートの link は読み込まれず、シートを持ちません）。`document.rootElement` は SVG 文書のルート `<svg>` 要素を返します（Issue #907）。処理命令は疑似属性を `getAttribute()` / `setAttribute()` / `toggleAttribute()` などで公開し、HTML 内の `<?...>` マークアップは処理命令ノードとしてパースされ、その data は文字参照を含めて原文どおり保持されます（HTML トークナイザによるコメントデータの展開は、原文と照合して取り消されます。Issue #866）。`XMLSerializer.serializeToString()` は実装済みです（Issue #907）。DOM Parsing の XML シリアライズアルゴリズムに従い、名前空間 fixup（冗長または矛盾する `xmlns` 宣言の除去と、足りない接頭辞の `ns1`、`ns2`、… の生成）を行います。 |
| `Sanitizer`、`setHTML()` などの HTML 挿入メソッドでのサニタイズ | `Sanitizer` API は実装済みです（Issue #953）。コンストラクタ（引数なしまたは `"default"` で組み込みの safe default configuration、辞書は canonicalize と妥当性検証を行い、重複や矛盾には `TypeError`）、`get()`、modifier メソッド群（`allowElement()` / `removeElement()` / `replaceElementWithChildren()`、`allowProcessingInstruction()` / `removeProcessingInstruction()`、`allowAttribute()` / `removeAttribute()`、`setComments()` / `setDataAttributes()` / `setJavascriptURLs()`）、`removeUnsafe()` があります。HTML 挿入メソッドは実装済みです（Issue #907）。要素とシャドウルートの `setHTML()` / `appendHTML()` / `prependHTML()`、要素と文字データノードの `beforeHTML()` / `afterHTML()` / `replaceWithHTML()`、およびそれぞれの `*Unsafe` 版があります。マークアップは挿入先の文脈でフラグメントとしてパースし（宣言的シャドウルートを含む）、`html` 要素の `setHTML()` は子をパース結果の `head` と `body` で置き換えます。安全版は `sanitizer` オプションの設定（無ければ既定設定）でサニタイズし、その上に unsafe な内容を必ず除去します。`*Unsafe` 版は `sanitizer` オプションが渡されたときだけサニタイズします。`Document.parseHTML()` も同じ基盤で実装済みで、`Document.parseHTMLUnsafe()` も同じ options を受け付けます。制限: サニタイズはパース中ではなくパース済みツリーに対して行うため、パーサーとの相互作用に関わる境界ケースではブラウザと異なる場合があります。`Document.parseHTML()` の文書では、除去された部分木の中の `<style>` 要素のシートが残ることがあります。Trusted Types とは連携します（Issue #958）。`window.trustedTypes`（`createHTML()` / `createScript()` / `createScriptURL()` を持つポリシー、`createParserOptions()`、default ポリシー、`isHTML()` / `isScript()` / `isScriptURL()`、`emptyHTML` / `emptyScript`）と `TrustedHTML` / `TrustedScript` / `TrustedScriptURL` / `TrustedHTMLParserOptions` 型は実装済みで、HTML 挿入メソッド、`Document.parseHTML()` / `parseHTMLUnsafe()`、レガシーシンク（`innerHTML` / `outerHTML` / `insertAdjacentHTML()` / `createContextualFragment()`）は入力とパーサーオプションを default ポリシー経由で解決します。制限: 強制の判定は文書の `<meta http-equiv="Content-Security-Policy">` の `require-trusted-types-for 'script'` のみで、ヘッダーで配信される CSP には未対応で、report-only ポリシーはブロックも `securitypolicyviolation` イベントの発火もしません。`trustedTypes.getPropertyType()` / `getAttributeType()` は未実装です。ストリーミング挿入メソッドは実装済みです（Issue #972）。要素とシャドウルートの `streamHTML()` / `streamAppendHTML()` / `streamPrependHTML()`、要素と文字データノードの `streamBeforeHTML()` / `streamAfterHTML()` / `streamReplaceWithHTML()`、およびそれぞれの `*Unsafe` 版があります。いずれも `WritableStream` を返し、書き込まれたチャンクは挿入先の文脈でパースします。オプション・サニタイズ・Trusted Types の扱いはストリーミングでない挿入メソッドと同じです。制限: 真の逐次パーサーではなく、書き込みのたびにそれまでの入力全体をパースし直すため、タイミングに依存する一部の挙動がブラウザと異なる場合があります。具体的には、ストリーミング挿入のミューテーションレコードの粒度、長いストリームでのカスタム要素リアクションのタイミング、チャンク境界をまたぐパーサーブロッキングスクリプトの順序、abort 時のレンダリングブロック解除です。ストリーミングしたマークアップ内のスクリプトは他の挿入メソッドと同じ規則に従い、安全版はパースしたスクリプトを実行せず、`*Unsafe` 版は `runScripts: true` のときだけ実行します。 |
| `document.characterSet`、`document.charset`、`document.inputEncoding` | 常に `"UTF-8"` を返します。元の文書のエンコーディングラベルは保持されないため、他のエンコーディングの文書でも UTF-8 と報告されます（Issue #866）。 |
| `Range`, `Selection`, `NodeIterator`, `XPathEvaluator` | `document.createRange()` と `new Range()` は完全な Range 実装です（Issue #866）。境界点の `setStart` / `setEnd` と `*Before` / `*After` 系、`selectNode` / `selectNodeContents`、`collapse`、`cloneRange`、`comparePoint` / `compareBoundaryPoints` / `isPointInRange` / `intersectsNode`、`cloneContents` / `extractContents` / `deleteContents` / `insertNode` / `surroundContents`、`toString()`、そしてツリーや文字データの変更への境界点の追従（挿入・削除・replace data・分割・normalize の各ステップ）に対応します。`getSelection()` はスクリプトで作った範囲を一件保持し、ポインターによる選択とは独立しています。`document.createTreeWalker()` は `NodeFilter` 定数と関数／`acceptNode` オブジェクトのフィルター付きで実装済みです（Issue #828）。`document.createNodeIterator()` も同じ基盤で実装済みで、ノード削除時にイテレーターの参照ノードを付け替える pre-remove steps を含みます（Issue #860）。`new Document()` で切り離された XML 文書を作れ、文書は実際の子リストを持ち（`document.doctype`、`childNodes`、文書自体への `appendChild` / `insertBefore` / `removeChild`）、`document.createCDATASection()` と `document.createProcessingInstruction()` も実装済みです（Issue #862。`createCDATASection()` は HTML 文書では `NotSupportedError` を投げます。Issue #866）。要素と属性は名前空間モデルを持ちます（Issue #866）。パースしたノードにもスクリプトで作ったノードにも `namespaceURI`・`prefix`・`localName` を返し（HTML 要素は XHTML 名前空間、SVG・MathML 要素は各名前空間）、`document.createElementNS()` / `createAttributeNS()` と名前空間対応の `DOMImplementation.createDocument()` を `InvalidCharacterError` / `NamespaceError` の検証付きで実装済みです。属性の `*NS` メソッド群（`getAttributeNS`、`setAttributeNS` など）、`getElementsByTagNameNS()`、`Node.lookupNamespaceURI()` / `lookupPrefix()` / `isDefaultNamespace()` も実装済みです。属性はノードとして扱います（Issue #866 第3段階）。属性は名前空間と局所名をキーに保持され、属性リスト（挿入）順を保ち、`Attr` オブジェクトは `nodeType` 2、`ownerElement`、`ownerDocument`、`cloneNode()`、`isEqualNode()` を公開します。`Element.isEqualNode()` は属性を名前空間・局所名・値で比較し（接頭辞と順序は無視）、`Document.isEqualNode()` は子リストを比較し、`importNode()` / `adoptNode()` は `Attr` オブジェクトも扱います。`element.attributes` は要素に固有の永続的で生きた `NamedNodeMap` で、そのインデックス付きプロパティと名前付きプロパティは属性リストに追従し、メソッドは `NamedNodeMap.prototype` 上にあります。エンジン自身の API が投げる属性エラーはレガシーコード付きの `DOMException` です。CSS の名前空間セレクタ構文は、任意の名前空間と空の名前空間の形式（`*|name`、`|name`、`[*|attr]`、`[|attr]`）に対応します。特定の名前空間接頭辞を指定するセレクタ（`ns|name`、`[ns|attr]`）は、解決に使える接頭辞宣言がないため `SyntaxError` の `DOMException` で拒否されます。名前空間指定のない型セレクタは名前空間つき要素に局所名で一致します。`new StaticRange()` は必須の初期化辞書付きで実装済みで、境界点は構築時に固定され DOM の変更では動きません。変更系の Range メソッドは StaticRange をレシーバにすると例外になります（Issue #902）。非標準の `Range.prototype.expand(unit)`（Blink / WebKit の拡張）は `word`、`sentence`、`block`、`document` の各単位に対応し、シャドウ境界を越えません。`Selection.setBaseAndExtent()` は2つの境界点から選択範囲を置き換えます（Issue #902）。範囲の座標取得（`getBoundingClientRect` / `getClientRects`）と XPath は未対応です。 |
| `ReportingObserver` | 未実装。`PerformanceObserver` は実装済み（Issue #711）: `entryTypes` と `type` / `buffered` オプション付きの `observe` / `disconnect` / `takeRecords` に対応し、`performance.mark()` / `performance.measure()` が作る `mark` / `measure` エントリと、文書の単一の `navigation` エントリ（`performance.getEntriesByType("navigation")` でも返る）を、マイクロタスクのコールバックで `PerformanceObserverEntryList`（`getEntries` / `getEntriesByType` / `getEntriesByName`）付きで配送する。`PerformanceObserver.supportedEntryTypes` は `["mark", "measure", "navigation"]`。他の型（`resource` / `paint` / `longtask` 等）のエントリは生成しない: それらを observe しても例外にはならず、単に配送されない。`PerformanceEntry` / `PerformanceObserverEntryList` はグローバルとして存在するが、エントリとリストのオブジェクトは素のオブジェクトのため、それらに対する `instanceof` は成立しない（`MutationObserver` は実装済み: `childList` / `attributes` / `characterData` に対する `observe` / `disconnect` / `takeRecords`、`subtree` / `attributeFilter` / `oldValue` 系オプションに対応し、マイクロタスクのチェックポイントでまとめて配送する。レコードは `MutationRecord` のインスタンスで（コンストラクタはグローバルとして存在し、呼ぶと例外を投げ、`record instanceof MutationRecord` が成立する）、配送はページのスクリプトが動く前に捕捉した `Promise` の組み込み関数でスケジュールするため、ページ自身の Promise のリアクションとキューに入った順序どおりに前後する（下記の `queueMicrotask` とは異なる）。`IntersectionObserver` も実装済み: `root` / `rootMargin` / `threshold` 付きの `observe` / `unobserve` / `disconnect` / `takeRecords` に対応し、ビューアではレイアウト形状から計算して DOM 変更後とビューポート変更時に再評価する。形状のないヘッドレス描画では、接続された要素は完全に見えているものとして報告する。`ResizeObserver` も実装済み（Issue #492）: `observe` / `unobserve` / `disconnect` / `takeRecords` に対応し、エントリはレイアウト形状から計算した `contentRect` / `borderBoxSize` / `contentBoxSize` を持ち、`observe()` の後と DOM 変更後・ビューポート変更時に再評価して配送する。形状のないヘッドレス描画では対象は 0×0 として報告する）。 |
| `Observable`, `Subscriber`, `EventTarget.prototype.when()` | すべてのオペレーターを含めて実装済みです（Issue #1011）。[リファレンス](reference-ja.md)の「スクリプト: Observable」を参照してください。ブラウザとの違いは次のとおりです。独自の文書を持たない `iframe`（スクリプトが挿入した空のもの）は親と同じ `Observable` を共有します。`queueMicrotask` のコールバックは保留中の promise の反応がすべて済んでから動くため、両者は交互には実行されません。`unhandledrejection` イベントがないため、非同期イテレーターの `return()` のエラーは通知されません。WPT の `dom/observable` は 247 サブテスト中 230 件合格です。 |
| `ShadowRoot` | 最小実装のみ: `attachShadow()`（open/closed）、`shadowRoot`、`attachInternals().shadowRoot`、`ShadowRoot.host` は存在し、呼んでも落ちない。シャドウ内の内容はホストの light 子要素の代わりに描画され、`<slot>` の投影（名前付き・デフォルト・フォールバック）に対応する。シャドウツリー内の要素は、UA スタイルシート、要素自身にマッチする文書のルール、インラインスタイルでスタイルが決まり、ホストから継承する。未対応: シャドウツリー内の `<style>` とシャドウ単位のスタイル隔離（文書ルールの祖先コンビネータはシャドウルートを越えない）、`:host` / `::slotted()` のスタイリング。`slot.assign()` と `slotchange` イベントを含む slot の割り当て系 API は実装済みで（`<slot>` の行を参照）、`Node.isConnected` と `getRootNode({ composed: true })` はシャドウを含むツリーに従い、シャドウツリー内のスクリプトはツリーが接続されたときに実行されます（Issue #866）。宣言的 Shadow DOM はパースした文書で対応し、`<template shadowrootmode="open">` / `"closed"`（`shadowrootclonable` があればそれも）は文書の組み立て時に親要素のシャドウルートになります。後から `innerHTML` や `DOMParser` で挿入した template は変換されません。`clonable` なシャドウルートは `cloneNode()` で子ごと複製されます（Issue #902）。slot の割り当てはスタイル計算時に決まるため、スクリプトによる変更は次の再レイアウトで反映される。`attachShadow()` は仕様どおりホストを検証し（HTML 名前空間の要素で、ローカル名が有効なシャドウホスト名か有効なカスタム要素名でなければ `NotSupportedError` DOMException を投げる）、`ShadowRoot` はシャドウルートがそのインスタンスになる実在のインターフェースグローバルである。最小実装のためブラウザより緩い点が1つ残り、`attachInternals()` はどの要素でも呼べて再呼び出しでは同じオブジェクトを返す。 |
| `CustomElementRegistry`（`customElements`） | 自律的カスタム要素について、制限付きで実装済み: `define()` / `get()` / `getName()` / `whenDefined()` / `upgrade()`、`class X extends HTMLElement`、`connectedCallback` / `disconnectedCallback` / `adoptedCallback` / `attributeChangedCallback`（`static observedAttributes`）のライフサイクルに対応する。要素は、`define()`（文書内にすでにある要素）、`document.createElement()`、`cloneNode()`、文書への挿入時にアップグレードされる。制限: カスタマイズ組み込み要素（`is=`、`{extends}`）は未対応で、`options.extends` は無視する。`ElementInternals` / `formAssociated` は未実装で、Shadow DOM は上の `ShadowRoot` 行に記した描画サブセットのみ対応。エラーは `DOMException` ではなく、名前が `SyntaxError` / `NotSupportedError` の `Error` オブジェクト。コールバックはリアクションキューではなく、きっかけとなった変更から同期的に呼ぶ。テンプレートの中身には専用の所有文書がない（中身は `<template>` の文書に属し、`<template>` を移動しても中身は adopt されない）。属性を現在と同じ値に設定した場合は `attributeChangedCallback` を呼ばない。切り離されたツリー内の要素は、`createElement()`、`cloneNode()`、`customElements.upgrade()` でのみアップグレードされる。要素ラッパ自身のプロパティ（`id` / `value` / `onclick` など）が、クラス側で定義した同名のアクセサやメソッドより優先され、クラス側の定義が隠れる場合がある。アップグレード時の `attributeChangedCallback` は、既存の監視属性を属性リストの順に呼ぶ。 |
| `DOMException` | 実装済み。`new DOMException(message, name)`（`message` / `name` / `code`）、レガシーのコード定数、`instanceof` と `Object.prototype.toString` に対応。エンジン自身の DOM API が投げるエラーは、共通のエラーファクトリを通るもの（属性・名前空間・ツリー変更の API）は `DOMException` ですが、それ以外の API では `name` 付きの通常の `Error` のままのものもあります。 |
| `DOMRect`, `DOMRectReadOnly`, `DOMPoint` | コンストラクタは未実装（`getBoundingClientRect()` は素のオブジェクトを返し、`getClientRects()` は行断片ごとではなくそのオブジェクトを最大 1 件含む `item()` 付き配列を返す（Issue #700）。ブロック要素・表・フォーム部品・画像・インライン要素（Issue #529）では実際の値を持ち、iframe などそのほかの要素では全フィールドが `0`（`getClientRects()` は空）になる。インライン要素の矩形は行ごとの断片の和集合で、内容の水平範囲に左右の padding・border を加え、垂直方向はその要素自身のフォントの content area（`line-height` ではない）に上下の padding・border を加えたもの。エンジンはインラインの padding・border の分の領域を確保しないため、これらの矩形は隣のテキストと重なることがある。空の `<span>` のように内容のないインライン要素には矩形がなく `0` を返す）。 |
| `CSS`, `CSSStyleSheet`, `CSSRule`, `CSSStyleRule`, `CSSStyleDeclaration`, `MediaQueryList` | `CSSStyleSheet` コンストラクタは実装済み（Issue #570。`new CSSStyleSheet({ media, disabled })`、`replaceSync()` / `replace()`、`document.adoptedStyleSheets` は素の配列として保持する）。ただし adopted style sheets はレイアウトには反映されない。その他の CSSOM コンストラクタは未実装。`window.getComputedStyle()` は実装済み（Issue #525）で、エンジン自身のカスケード結果から読み取り専用の宣言オブジェクトを返す。制限は次のとおり。`pseudoElt` 引数は受け取るが無視する（`::before` / `::after` ではなく要素自身のスタイルを返す）。`width` と `height` はレイアウト済みジオメトリがある場合のみ実寸になり、なければ指定値ベース（未指定は `auto`）で、パーセントはピクセルではなく `50%` のようなパーセント表記のまま返すことがある。対応プロパティ一覧にないプロパティは `getPropertyValue()` では空文字列を返す（未知の名前を直接読むと `undefined`）。書き込み（`setProperty()`、`removeProperty()`、代入）は例外を投げず無視される。文書に接続されていない要素（未挿入・除去済み）については初期値が返る。第1引数が要素でないと `TypeError` を投げる。`window.matchMedia()` は実装済み（配色はライトのみ。ビューポートが変わると `change` イベントが発火する）。ただし `MediaQueryListEvent` コンストラクタはなく、`media` は正規化されたシリアライズではなく渡されたクエリをそのまま返す。 |

### ナビゲーション・履歴・ウィンドウ・スケジューリング

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `queueMicrotask` | セッション内部のキューで実装し、各ジョブと初期スクリプトの終わりに排出する。ブラウザと違い、ネイティブ `Promise` の反応とは投入順に交互実行されず、スクリプトが投入した Promise 反応が先に（jswani 内で）走り、その後キューのマイクロタスクが走る。マイクロタスクが投入した Promise 反応は、そのマイクロタスクの復帰時に次のマイクロタスクより先に走る（各キュー内は FIFO）。キューが `Promise` を土台にしないのは意図的で、ページが species constructor を polyfill に差し替えられるため（Issue #365）。 |
| `BroadcastChannel` | コンテキスト間メッセージングは未実装。 |
| ウィンドウ操作関数 | `open()`, `close()`, `print()`, `scrollTo()`, `scrollBy()`, `focus()`, `blur()` は未実装。（`window.postMessage()` は制限つきで実装済み: 同じウィンドウ宛てに配送するほか、フレーム内の文書から `window.parent.postMessage()` で親ウィンドウへも投稿できます（Issue #866）。同一ウィンドウ内ではメッセージは構造化複製せず参照のまま渡し（MessageChannel と同じ）、ウィンドウをまたぐ場合は値を書き出して読み戻すため、プレーンなデータは複製されます。親から iframe の `contentWindow` への投稿には未対応。）（iframe の `contentWindow` と `contentDocument` は `about:blank` と `srcdoc` の iframe に対応: 子の Window / Document オブジェクトを返し、その文書へ script を差し込んで実行できる。ローダが `src` のフレーム用に取得した文書も読み戻す: 既定は HTML、参照が `.xml` で終われば XML 文書（`body` なし、`createElement` はケースを保持）、`.xhtml` なら XHTML 文書になり、ルート相対の `src` はページのベースディレクトリを基点に解決する。フレーム文書の `defaultView` はフレームの Window で、`window.frames[i]` で子 Window に文書順にアクセスでき、プロパティとして代入した `window.onload` ハンドラもリスナと同様に発火する。制限: ローダが取得しなかった `src` は空の文書になりますが、セッションがその文書をローカルで読める場合（ファイルページ、またはツリーからファイルを配信するホスト）は、フレームの挿入や `src` の変更で遷移し、`load` イベントが発火します（Issue #866）。ローダが取得しなかったリモート URL へは遷移しません。フレームのスクリプトは別レルムではなく主レルム内で動き、`window`・`document`・`self`・`parent`・`top`・`frameElement`・`location`・`navigator`・`console` だけをフレーム側のオブジェクトに差し替える。実ブラウザのフレーム Window には親と同じコンストラクタ群が見えることの近似として、フレームの Window はメインのグローバルオブジェクトをプロトタイプとして継ぐ: `fetch`・`MutationObserver`・`TextEncoder` などが参照でき、`document` や `location` などフレーム固有のプロパティが優先される。）（ブラウジングコンテキストを持たない文書（`new Document()`、`DOMImplementation.createDocument()` / `createHTMLDocument()`、`DOMParser`、複製で作られた文書）の中の iframe は `contentWindow` / `contentDocument` が null になり、その `body` / `frameset` のウィンドウイベントハンドラプロパティは null と読み取れます（Issue #866）。）（`alert()`, `confirm()`, `prompt()` は実装済み: ブラウザ窓ではモーダルダイアログを表示し、ヘッドレスなホストでは `alert()` はログのみ、`confirm()` は `false`、`prompt()` は `null` を返す。） |

### ストレージ・キャッシュ

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `StorageManager`（`navigator.storage`） | ストレージ容量照会・永続化要求は未実装。 |
| `Storage` | コンストラクタは未実装（`localStorage` / `sessionStorage` インスタンスのみ提供）。 |

### ワーカー・WebAssembly

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Worker`, `SharedWorker`, `ServiceWorker`, `ServiceWorkerContainer`（`navigator.serviceWorker`） | Web Workers / Service Worker は未実装。 |
| `WebAssembly` | `WebAssembly.Module` / `Instance` / `Memory` / `Table` / `compile` / `instantiate` 等は未実装。 |

### グラフィックス・メディア・オーディオ・アニメーション

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `CanvasRenderingContext2D`, `ImageData`, `CanvasGradient`, `CanvasPattern`, `Path2D`, `OffscreenCanvas`, `ImageBitmap`, `DOMMatrix` | 対応: 状態、変換（`DOMMatrix`、`getTransform`）、矩形、パス（`roundRect`、`Path2D`）、線端・接合・破線（`setLineDash` / `getLineDash` / `lineDashOffset`）つきの塗りと線描画、`evenodd` の塗り・クリップ規則、`isPointInPath` / `isPointInStroke`、グラデーションとパターン（`CanvasPattern.setTransform` を含む）、影、合成（Porter-Duff 系と分離可能・分離不可能なすべてのブレンドモード）、`clip`、テキスト、`imageSmoothing*` つきの `drawImage`、ピクセル操作、`canvas.toBlob`、`OffscreenCanvas.convertToBlob`、`OffscreenCanvas.transferToImageBitmap`、`createImageBitmap`。 |
| `WebGLRenderingContext`, `WebGL2RenderingContext`, `GPU` | WebGL / WebGPU は未実装。 |
| `Image`, `Audio` | `new Image()` / `new Audio()` コンストラクタは未実装。 |
| `AudioContext`, `OfflineAudioContext`, `AudioNode` | Web Audio API は未実装。 |
| `MediaStream`, `MediaRecorder`, `MediaSource`, `SpeechSynthesis`, `SpeechRecognition` | メディアキャプチャ・ストリーミング・音声合成／認識は未実装。 |
| `SVGElement` および各種 `SVG*Element` | SVG DOM インターフェースは未実装。 |
| `Animation`, `DocumentTimeline` | Web Animations API は未実装。 |

### デバイス・権限・認証・通知

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Clipboard`（`navigator.clipboard`） | GUI でテキストの `readText()` と `writeText()` のみに対応。ClipboardItem、テキスト以外の形式、ヘッドレスでのアクセスは未対応。 |
| `Geolocation`（`navigator.geolocation`） | 位置情報 API は未実装。 |
| `Permissions`（`navigator.permissions`） | 権限状態照会 API は未実装。 |
| `MediaDevices`（`navigator.mediaDevices`） | カメラ・マイク列挙／取得は未実装。 |
| `CredentialsContainer`（`navigator.credentials`）, `PublicKeyCredential` | Credential Management / WebAuthn は未実装。 |
| `Notification` | デスクトップ通知 API は未実装。 |
| `Gamepad`, `BatteryManager`, `WakeLock`, `Bluetooth`, `USB`, `HID`, `Serial`, `MIDIAccess` | ハードウェア・センサー系 Web API は未実装。 |

### Web Crypto の未実装部分

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Crypto`, `SubtleCrypto` | コンストラクタは未実装。 |
| `CryptoKey` | `instanceof` 用にグローバルとして公開（呼ぶと `TypeError: Illegal constructor`）。インスタンスは `crypto.subtle.generateKey()` からのみ得られる。 |
| `crypto.subtle`（`digest` 以外） | DPoP の範囲のみ実装: ECDSA P-256 の `generateKey`、`jwk` 形式の `exportKey`、ECDSA / SHA-256 の `sign`（出力は生の R‖S）。`encrypt`, `decrypt`, `verify`, `deriveKey`, `deriveBits`, `importKey`, `wrapKey`, `unwrapKey`、ほかのアルゴリズム、`CryptoKey` の IndexedDB への保存は未実装。 |

### ECMAScript 組み込みオブジェクト（jswani の制約）

| オブジェクト | 現状・未対応内容 |
|---|---|
| `Intl`（`DateTimeFormat`, `NumberFormat`, `RelativeTimeFormat`, `PluralRules`, `ListFormat`, `DisplayNames`, `Collator`, `getCanonicalLocales`） | en/ja サブセットとして実装済み（Issue #590）。ロケールデータは英語と日本語のみで、他の妥当なロケールはセッションの既定ロケールへ倒し、`supportedLocalesOf` は対応集合のみを返す。未実装: `Intl.Segmenter`、`Intl.Locale`、`Intl.DurationFormat`、`formatRange` / `formatRangeToParts`、NumberFormat の `unit` スタイルと科学・工学表記（通常の数値として整形）、gregory 以外の暦と latn 以外の数字体系。Collator の順序は近似（コードポイント順＋大小処理＋任意の数値照合で、UCA のテーラリングなし）、DisplayNames は地域コード＋小さな言語・通貨表のみ。 |
| `Number.prototype.toLocaleString`、`BigInt.prototype.toLocaleString` | 上書きで実装済み（Issue #548）: jswani では `toString` への別名登録になっており、ロケール引数を radix と誤解釈して RangeError を投げていた。ロケール引数は無視し（検証せず、例外も投げない）、数値は en-US 方式（3桁区切り・小数部は最大3桁）で整形する。`minimumIntegerDigits`、`minimumFractionDigits`、`maximumFractionDigits`、`useGrouping` オプションには対応する。他ロケールの区切り方や記号は再現しない。 |
| `WeakRef`, `FinalizationRegistry` | 弱参照・ファイナライザは未実装。 |
| `SharedArrayBuffer`, `Atomics` | 共有メモリ・アトミック操作は未実装。 |
| 非同期ジェネレータ関数（`async function*`） | jswani がネイティブ対応（Issue #776）。`for await...of` での消費、`yield*` 委譲、shorthand メソッド（`async *name() {}`）も含め、書いたとおりに実行される。 |

### 既存オブジェクト内の主な未実装メンバー

- **`document`**: `visibilityState`, `hidden`, `scripts`
- **違いのある実装**: `document.styleSheets` と `<style>` / `<link>` 要素の `sheet` プロパティは最小限の CSSOM を返します（Issue #490）: `cssRules`（ルールごとの生の `cssText`）、`insertRule` / `deleteRule`（`<style>` のテキストを書き換えるため挿入したルールが描画に効きます）、`ownerNode`、`href`、`disabled`、`media`。パースされた `<style>` 要素はノードツリーに含まれないため、そのシートの `ownerNode` は `null` で、外部 `<link>` シートのルールは空から始まります。
- **違いのある実装**: `document.write()` / `writeln()` は、パースした断片を body の末尾へ追加します（スクリプトはパース後に実行されるため、パーサーの挿入位置はありません）。書き込まれたマークアップ内のスクリプトは実行されません。`document.open()` を呼ばなければ文書はクリアされません。`document.open()`（`createHTMLDocument` の文書を含むすべての HTML 文書で使えます）は、すべてのノードを取り除く代わりに `html` / `head` / `body` の骨格を残して `head` と `body` を空にし、`document.close()` は open 状態を解除するだけです。ブラウジングコンテキストを持たない文書では、書き込まれたスクリプトは already started 扱いになり、ページへ移動・複製しても実行されません（Issue #907）。
- **違いのある実装**: `MessageChannel` / `MessagePort` は同一スクリプトコンテキスト内でのみ動作します（`MessagePort` はグローバルとして公開され、コンストラクタを呼ぶと `Illegal constructor` を投げます。プロトタイプに `postMessage` / `start` / `close` / `dispatchEvent` があり、各ポートは `addEventListener` / `removeEventListener` を持ち、`port instanceof MessagePort` は真になります）。データは参照のまま渡され（structured clone なし）、transfer 指定は無視され、イベントの `ports` は常に空です。ポートは `start()`、`onmessage` への代入、`message` リスナーの登録のいずれかで配送を開始し、配送は1メッセージにつき1タスクとして行われます（Issue #569）。
- **違いのある実装**: スクリプトが挿入した `rel="stylesheet"`（`alternate` を除く）または `as="style"`（`as` なしも可）の `rel="preload"` の `<link>` には、セッションが `href` を取得したあと `load` / `error` イベントが届きますが、取得した CSS はレイアウトに適用されません（ページローダーがインライン化した CSS には影響しません）。挿入後の `href` の変更は追跡されません（Issue #569）。
- **違いのある実装**: スクリプトが挿入した `<script>` は `document.currentScript` がその要素に設定された状態で実行され、外部スクリプトには実行後（例外を投げても）に `load` イベント、取得に失敗した場合は `error` イベントが届きます。インラインスクリプトには、ブラウザと同様に `load` イベントは届きません（Issue #569）。`script.async` は実装済みですが、`async = false` にしても、挿入した外部スクリプトが挿入順に実行されるようにはならず、それぞれコードが届いた時点で実行されます（Issue #907）。
- **`navigator`**: `sendBeacon()` は応答を待たない POST として実装済み（http/https のみ、本文は 64 KiB まで、credentials mode は Beacon 仕様どおり `include`）。リクエストを受理した時点で `true` を返し、結果はスクリプトに通知しません
- **`URLSearchParams`**: `sort()`（`append()` / `delete()` / `set()` / `entries()` / `keys()` / `values()` / `forEach()` / `[Symbol.iterator]` は実装済み）
- **`XMLHttpRequest`**: `responseType` の `"arraybuffer"` / `"blob"`、`upload`。`responseType = "document"` と `responseXML` は実装済み（Issue #907）: XML の応答は `""` と `"document"` のときに、HTML の応答は `"document"` のときだけパースし、その中のスクリプトは実行されません。整形式でない XML の応答は `null` ではなく `parsererror` 文書になります。http/https に加えて `data:` URL も要求でき、ネットワークを使わずにその場でデコードします。`file:` などほかのスキームは引き続き拒否します

仕様と異なる形で実装済みのもの: `innerText` は `textContent` の別名（レイアウトを考慮した改行や可視性は扱わない）、`children` は生きた `HTMLCollection` を返す（`getElementsBy*` クエリも同様。`childNodes` はノードごとに固有の永続的で生きた `NodeList` を返す）、`attributes` は要素に固有の永続的で生きた `NamedNodeMap` を属性リスト順で返す、`getAttributeNames()` は同じ順序の属性名のスナップショット配列を返す、`dataset` は `data-*` 属性の生きたビュー。フォームコントロールはフォームオーナーを解決し（`form` 属性、なければ最も近い祖先の `form`）、コントロールとフォームの `checkValidity()` / `reportValidity()` は値の欠落（value missing）の制約を評価し、`new FormData(form)` はそのフォームからエントリを初期化します（Issue #866）。要素は `window` の名前付きプロパティとしても到達でき（すべての要素の `id`、および `a` / `applet` / `area` / `embed` / `form` / `frameset` / `img` / `object` の `name`）、セッション開始時に解決され、後から追加された要素は対象になりません（Issue #866）。（棚卸しは Issue #248 でプローブにより検証済み。この一覧は `TestUnsupportedInventory248` で守られている。）
