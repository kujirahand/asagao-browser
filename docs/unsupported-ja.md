# 未実装の HTML タグ・CSS プロパティ・JS オブジェクト一覧

[English](unsupported.md)

この文書は、`asagao-browser`（レイアウトエンジン `html2pdf-go`、Gio ビューア `cmd/gio-viewer`、および `-tags asagao_js` で有効になる JavaScript ランタイム `internal/scripting`）において**現在実装されていない**主要な HTML タグ、CSS プロパティ、JavaScript オブジェクト（Web API）を一覧化したものです。

実装済みの範囲については [対応範囲リファレンス](reference-ja.md) および [ブラウザの作り方](building-a-browser-ja.md) を参照してください。

---

## 1. 未実装の HTML タグ

組み込み（UA）スタイルシート（`internal/css/cascade.go`）およびレイアウトエンジン（`internal/layout/`）に特別な処理を持たない要素は、未知の要素と同様に `display: inline` としてテキスト内容だけが描画されます（`display: none` 指定の要素は非表示）。以下は、HTML 標準の要素のうち現在未実装または要素固有の描画・機能が未対応のタグ一覧です。

### 文書メタデータ

| タグ | 現状・未対応内容 |
|---|---|
| `<base>` | 相対 URL の基準解決は未対応。 |
| `<link>`（`rel="stylesheet"` 以外） | `icon`、`preload`、`preconnect`、`canonical`、`alternate` 等は無視される。 |
| `<meta>`（`author` / `description` / `keywords` 以外） | `viewport`、`http-equiv="refresh"`、OGP 等は未対応。 |

### セクション・見出しグループ

| タグ | 現状・未対応内容 |
|---|---|
| `<main>`, `<nav>`, `<aside>`, `<search>` | UA スタイルがなく `display: block` にならない（インライン扱い）。 |
| `<hgroup>` | UA スタイルおよび見出しグループ化は未対応（インライン扱い）。 |

### グループ化・リスト・定義リスト

| タグ | 現状・未対応内容 |
|---|---|
| `<dl>`, `<dt>`, `<dd>` | 定義リストのブロック配置・インデントは未対応（インライン扱い）。 |
| `<figure>`, `<figcaption>` | ブロック配置・余白は未対応（インライン扱い）。 |
| `<menu>` | リストとしての描画・マーカーは未対応（インライン扱い）。 |

### テキスト意味づけ・ルビ・双方向

| タグ | 現状・未対応内容 |
|---|---|
| `<s>`, `<del>`, `<strike>` | 取り消し線（`line-through`）は未対応。 |
| `<mark>` | ハイライト背景色は未対応。 |
| `<small>` | フォントサイズの縮小は未対応。 |
| `<sub>`, `<sup>` | 上付き・下付き文字のサイズ縮小と垂直オフセットは未対応。 |
| `<q>` | 引用符の自動付与は未対応。 |
| `<abbr>`, `<time>`, `<data>` | ツールチップ・装飾等の専用処理は未対応。 |
| `<bdi>`, `<bdo>` | 双方向テキスト（BiDi）の隔離・上書きは未対応。 |
| `<wbr>` | 改行可能位置のヒントは未対応。 |
| `<ruby>`, `<rt>`, `<rp>` | ルビ（振り仮名）の配置は未対応。 |

### 表の補助要素

| タグ | 現状・未対応内容 |
|---|---|
| `<caption>` | UA 上は `display: table-caption` だが、表レイアウトが無視するため描画されない。 |
| `<colgroup>`, `<col>` | 列グループ・列単位のスタイルや幅指定は無視される。 |

### 埋め込み・メディア・グラフィックス

| タグ | 現状・未対応内容 |
|---|---|
| `<svg>` | インライン `<svg>` 要素は UA で `display: none` となり描画されない（`<img>` や `background-image` 経由の SVG のみラスタライズ対応）。 |
| `<math>` | MathML の数式レイアウトは未対応。 |
| `<canvas>` | 2D / WebGL 描画コンテキストおよび描画領域は未対応。 |
| `<picture>`, `<source>` | レスポンシブ画像・メディアソースの選択は未対応。 |
| `<video>`, `<audio>`, `<track>` | 動画・音声の再生、コントロール描画、字幕トラックは未対応。 |
| `<map>`, `<area>` | イメージマップのクリッカブル領域は未対応。 |
| `<object>`, `<embed>` | UA で `display: none` となり、外部オブジェクトの埋め込みは未対応。 |
| `<portal>`, `<fencedframe>` | 埋め込みコンテキストは未対応。 |

### フォーム関連

| タグ | 現状・未対応内容 |
|---|---|
| `<fieldset>`, `<legend>` | 枠線と見出しの描画は未対応（`internal/form` の `disabled` 判定のみ実装）。 |
| `<label>` | クリックによる関連コントロールのフォーカス・トグル連動は未対応。 |
| `<optgroup>` | ドロップダウン内のグループ見出し表示は未対応（`internal/form` の `disabled` 判定のみ実装）。 |
| `<datalist>` | 入力補完候補 UI は未対応（`internal/form` の送信除外のみ実装）。 |
| `<output>` | 計算結果出力要素の専用処理は未対応。 |
| `<progress>`, `<meter>` | 進捗バー・メーターのグラフィカル描画は未対応。 |

> 補足:
> - `<form>` は送信ロジック（`internal/form`）を実装済みですが、UA スタイルに `display: block` がありません。
> - `<input>` は `text` / `search` / `password` / `email` / `url` / `tel` / `number` / `checkbox` / `radio` / `submit` / `reset` / `button` / `image` / `hidden` に対応しています。`date` / `datetime-local` / `month` / `week` / `time` / `color` / `range` には専用 UI がなくテキスト欄として描画され、`file` のファイル選択 UI も未実装です。

### インタラクティブ・Web Components・スクリプト

| タグ | 現状・未対応内容 |
|---|---|
| `<details>`, `<summary>` | 折りたたみ開閉 UI と開閉マーカーは未対応。 |
| `<slot>` | Shadow DOM のスロット投影は未対応。 |
| `<dialog>`（モーダル機能） | `open` 属性による `display: none` / `block` 切替のみ対応。モーダル配置、`::backdrop`、`showModal()` / `close()` API は未対応。 |
| `<template>`（JS API） | UA で `display: none` になるが、`template.content`（`DocumentFragment`）は未実装。 |
| `<script type="module">` | ES Modules の読み込みおよび `import` / `export` は未対応。 |

---

## 2. 未実装の CSS プロパティ

対応プロパティの正本は `internal/css/supported.go` と `internal/css/style.go` にあります。ここに載っていないプロパティは適用時に無視されます（`-warn` で警告出力）。以下は主要な未実装 CSS プロパティの一覧です。

### ボックスモデル・サイズ制約・はみ出し

| カテゴリ | 未実装プロパティ |
|---|---|
| ボックス計算・サイズ制約 | `box-sizing`, `min-width`, `max-width`, `min-height`, `max-height`, `aspect-ratio` |
| 高さ（制限付き） | `height`（`img`、`iframe`、表セルの最小行高では有効だが、通常ブロックでは無視される） |
| はみ出し・クリップ | `overflow`, `overflow-x`, `overflow-y`, `overflow-clip-margin`, `clip`, `clip-path`, `resize` |
| 封じ込め | `contain`, `content-visibility` |
| 論理プロパティ | `inline-size`, `block-size`, `min-inline-size`, `max-inline-size`, `min-block-size`, `max-block-size`, `margin-inline`, `margin-inline-start`, `margin-inline-end`, `margin-block`, `margin-block-start`, `margin-block-end`, `padding-inline`, `padding-inline-start`, `padding-inline-end`, `padding-block`, `padding-block-start`, `padding-block-end`, `inset`, `inset-inline`, `inset-block`, `border-inline-*`, `border-block-*`, `border-start-start-radius` 等 |

### レイアウト・配置

| カテゴリ | 未実装プロパティ・値 |
|---|---|
| ポジショニング | `position`（`relative` / `absolute` / `fixed` / `sticky`）, `top`, `right`, `bottom`, `left`, `z-index` |
| `display` の未対応値 | `inline-block`, `flex`, `inline-flex`, `grid`, `inline-grid`, `contents`, `flow-root`, `table-column`, `table-column-group`, `table-header-group`, `table-footer-group`（いずれもインライン扱い） |
| Flexbox | `flex`, `flex-direction`, `flex-wrap`, `flex-flow`, `flex-grow`, `flex-shrink`, `flex-basis`, `order` |
| CSS Grid | `grid`, `grid-template`, `grid-template-columns`, `grid-template-rows`, `grid-template-areas`, `grid-auto-columns`, `grid-auto-rows`, `grid-auto-flow`, `grid-column`, `grid-column-start`, `grid-column-end`, `grid-row`, `grid-row-start`, `grid-row-end`, `grid-area` |
| ボックス整列・間隔 | `justify-content`, `justify-items`, `justify-self`, `align-content`, `align-items`, `align-self`, `place-content`, `place-items`, `place-self`, `gap`, `row-gap`, `column-gap` |
| マルチカラム | `columns`, `column-count`, `column-width`, `column-rule`, `column-rule-width`, `column-rule-style`, `column-rule-color`, `column-span`, `column-fill` |

### フォント・テキスト・書字方向

| カテゴリ | 未実装プロパティ |
|---|---|
| フォント詳細 | `font`（ショートハンド）, `font-variant`, `font-variant-*`, `font-stretch`, `font-feature-settings`, `font-variation-settings`, `font-kerning`, `font-optical-sizing`, `font-size-adjust`, `font-synthesis` |
| 文字・単語間隔 | `letter-spacing`, `word-spacing`, `tab-size` |
| テキスト整形 | `text-indent`, `text-transform`, `text-overflow`, `text-shadow`, `text-align-last`, `text-justify`, `text-wrap` |
| テキスト装飾詳細 | `text-decoration-color`, `text-decoration-style`, `text-decoration-thickness`, `text-decoration-skip-ink`, `text-underline-offset`, `text-underline-position`, `text-emphasis`, `text-emphasis-*`（また `text-decoration` の `line-through` / `overline`） |
| 空白・折り返し | `white-space`, `word-break`, `overflow-wrap`（`word-wrap`）, `line-break`, `hyphens` |
| 垂直揃え | `vertical-align` |
| 書字方向・縦書き | `direction`, `unicode-bidi`, `writing-mode`, `text-orientation`, `text-combine-upright` |
| 改ページ制御（行数） | `widows`, `orphans` |

### 視覚効果・背景・枠線

| カテゴリ | 未実装プロパティ |
|---|---|
| 透明度・可視性 | `opacity`, `visibility` |
| 影・アウトライン | `box-shadow`, `outline`, `outline-width`, `outline-style`, `outline-color`, `outline-offset` |
| 背景詳細 | `background-attachment`, `background-clip`, `background-origin`, `background-blend-mode`（複数レイヤー、グラデーション、`background-repeat` の `space` / `round`、`background-position` の端オフセット形式も未対応） |
| 枠線画像 | `border-image`, `border-image-source`, `border-image-slice`, `border-image-width`, `border-image-outset`, `border-image-repeat` |
| ブレンド・フィルタ・マスク | `mix-blend-mode`, `isolation`, `filter`, `backdrop-filter`, `mask`, `mask-image`, `mask-mode`, `mask-repeat`, `mask-position`, `mask-size`, `mask-origin`, `mask-clip`, `mask-composite` |
| UI 色 | `accent-color`, `color-scheme`, `caret-color` |

### 変形・アニメーション・トランジション

| カテゴリ | 未実装プロパティ |
|---|---|
| 変形（Transforms） | `transform`, `transform-origin`, `transform-style`, `transform-box`, `perspective`, `perspective-origin`, `backface-visibility`, `translate`, `rotate`, `scale` |
| トランジション | `transition`, `transition-property`, `transition-duration`, `transition-timing-function`, `transition-delay`, `transition-behavior` |
| アニメーション | `animation`, `animation-name`, `animation-duration`, `animation-timing-function`, `animation-delay`, `animation-iteration-count`, `animation-direction`, `animation-fill-mode`, `animation-play-state`, `animation-composition` |
| 最適化ヒント | `will-change` |

### 表・リスト・置換要素・生成コンテンツ

| カテゴリ | 未実装プロパティ |
|---|---|
| 表 | `border-collapse`, `border-spacing`, `table-layout`, `caption-side`, `empty-cells` |
| リスト | `list-style`, `list-style-type`, `list-style-position`, `list-style-image` |
| 置換要素 | `object-fit`, `object-position`, `image-rendering` |
| 生成コンテンツ・カウンタ | `content`, `quotes`, `counter-reset`, `counter-increment`, `counter-set` |

### ユーザー操作・スクロール

| カテゴリ | 未実装プロパティ |
|---|---|
| ポインタ・選択・外観 | `cursor`, `pointer-events`, `user-select`, `appearance`, `touch-action` |
| スクロール | `scroll-behavior`, `scroll-margin`, `scroll-margin-*`, `scroll-padding`, `scroll-padding-*`, `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop`, `overscroll-behavior`, `overscroll-behavior-*`, `scrollbar-width`, `scrollbar-color`, `scrollbar-gutter` |

### 関連する未対応の CSS 構文・機能

- **カスタムプロパティ・関数**: `--*`、`var()`、`calc()`、`min()`、`max()`、`clamp()`、`attr()`、`env()`、`linear-gradient()`、`radial-gradient()`、`conic-gradient()`
- **カスケード・キーワード**: `!important`（値から除去されるが優先度に影響しない）、`inherit`、`initial`、`unset`、`revert`、`all`
- **セレクタ**: 属性セレクタ（`[type=text]` 等）、擬似クラス（`:hover`, `:focus`, `:first-child`, `:nth-child()`, `:not()`, `:is()`, `:where()`, `:has()` 等）、擬似要素（`::before`, `::after`, `::placeholder`, `::backdrop` 等）、結合子（`>`, `+`, `~`）
- **アットルール**: `@media`, `@supports`, `@import`, `@font-face`, `@keyframes`, `@layer`, `@container`, `@property`, `@scope`, `@counter-style`、名前付き `@page` とマージンボックス（`@top-center` 等）
- **色・単位**: `hsl()` / `hsla()` / `hwb()` / `lab()` / `lch()` / `oklab()` / `oklch()` / `color-mix()`、`currentColor`、CSS 名前付き色（実装済みの 27 名以外）、ビューポート単位（`vw`, `vh`, `vmin`, `vmax`, `svh`, `dvh`, `lvh` 等）、`ch`, `ex`, `pc`, `fr`, `cqw`, `cqh`

---

## 3. 未実装の JavaScript オブジェクト・Web API

JavaScript は `-tags asagao_js` ビルド時に `goja` 上で動作します（通常ビルドでは JS 自体が無効）。現在、`window` / `document` / `Node` / `Element` / `HTMLElement` / `HTML*Element`（`instanceof` 用のプロトタイプ群）/ `console` / `screen` / `location`（読み取り専用）/ `navigator`（基本情報のみ）/ `performance` / `localStorage` / `sessionStorage` / `XMLHttpRequest` / `fetch` / `crypto`（一部）/ `URL` / `URLSearchParams`（読み取り専用）/ タイマー（`setTimeout` / `setInterval`）が実装されています。

以下は現在未実装の主な JavaScript オブジェクト・コンストラクタ・Web API の一覧です。

### Fetch・ネットワーク・リアルタイム通信

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Headers`, `Request`, `Response` | グローバルコンストラクタは未実装（`fetch()` が返すレスポンスオブジェクト自体は存在するが、`blob()` / `formData()` / `clone()` / `body` ストリームは未対応）。 |
| `AbortController`, `AbortSignal` | `fetch` 等のキャンセル制御は未実装。 |
| `FormData` | フォームデータの構築・`fetch` / `XMLHttpRequest` 送信は未実装。 |
| `WebSocket` | 双方向 WebSocket 通信は未実装。 |
| `EventSource` | Server-Sent Events（SSE）は未実装。 |
| `WebTransport` | HTTP/3 ベースの双方向通信は未実装。 |
| `RTCPeerConnection`, `RTCDataChannel`, `RTCSessionDescription` | WebRTC は未実装。 |

### バイナリ・エンコーディング・ストリーム・ファイル

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `TextEncoder`, `TextDecoder` | UTF-8 等の文字エンコーディング変換は未実装。 |
| `Blob`, `File`, `FileList`, `FileReader` | バイナリデータ・ファイル読み取り API は未実装。 |
| `ReadableStream`, `WritableStream`, `TransformStream`, `ByteLengthQueuingStrategy`, `CountQueuingStrategy` | Streams API は未実装。 |
| `CompressionStream`, `DecompressionStream` | gzip / deflate 圧縮・展開ストリームは未実装。 |
| `atob()`, `btoa()` | Base64 エンコード／デコードのグローバル関数は未実装。 |
| `structuredClone()` | 構造化複製関数は未実装。 |

### DOM・イベント・オブザーバー・CSSOM

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Event`, `CustomEvent`, `MouseEvent`, `KeyboardEvent`, `InputEvent`, `FocusEvent`, `PointerEvent`, `TouchEvent`, `WheelEvent`, `SubmitEvent`, `ProgressEvent`, `ErrorEvent`, `MessageEvent`, `HashChangeEvent`, `PopStateEvent`, `StorageEvent` | イベントコンストラクタは未実装（`dispatchEvent()` も未実装。対応イベントは `click` / `submit` / `DOMContentLoaded` / `load` と XHR のみ）。 |
| `EventTarget` | コンストラクタは未実装。 |
| `DocumentFragment`, `Text`, `Comment`, `Attr`, `NamedNodeMap`, `NodeList`, `HTMLCollection`, `DOMTokenList`, `DOMStringMap` | コンストラクタや専用コレクションは未実装（`querySelectorAll` 等は静的配列を返す。`element.dataset` は `data-*` 属性の生きたビューとして実装済み）。 |
| `DOMParser`, `XMLSerializer` | HTML / XML 文字列のパース・シリアライズ API は未実装。 |
| `Range`, `Selection`, `TreeWalker`, `NodeIterator`, `XPathEvaluator` | 選択範囲・ツリー走査・XPath は未実装。 |
| `MutationObserver`, `IntersectionObserver`, `ResizeObserver`, `PerformanceObserver`, `ReportingObserver` | 各種 Observer API は未実装。 |
| `ShadowRoot`, `CustomElementRegistry`（`customElements`） | Web Components（Shadow DOM / Custom Elements）は未実装。 |
| `DOMException`, `DOMRect`, `DOMRectReadOnly`, `DOMPoint`, `DOMMatrix` | コンストラクタは未実装（`getBoundingClientRect()` は全フィールド `0` のスタブオブジェクトを返す）。 |
| `CSS`, `CSSStyleSheet`, `CSSRule`, `CSSStyleRule`, `CSSStyleDeclaration`, `MediaQueryList` | CSSOM コンストラクタおよび `window.getComputedStyle()` / `window.matchMedia()` は未実装。 |

### ナビゲーション・履歴・ウィンドウ・スケジューリング

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `history` / `History` | `pushState`、`replaceState`、`back`、`forward`、`go`、`state` 等は未実装。 |
| `BroadcastChannel`, `MessageChannel`, `MessagePort` | コンテキスト間メッセージングは未実装。 |
| ウィンドウ操作関数 | `open()`, `close()`, `postMessage()`, `alert()`, `confirm()`, `prompt()`, `print()`, `scrollTo()`, `scrollBy()`, `focus()`, `blur()` は未実装。 |
| スケジューリング関数 | `requestAnimationFrame()`, `cancelAnimationFrame()`, `requestIdleCallback()`, `cancelIdleCallback()`, `queueMicrotask()` は未実装。 |

### ストレージ・キャッシュ

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `indexedDB`（`IDBFactory`, `IDBDatabase`, `IDBTransaction`, `IDBObjectStore`, `IDBRequest` 等） | IndexedDB は未実装。 |
| `caches`（`CacheStorage`, `Cache`） | Cache API は未実装。 |
| `cookieStore`（`CookieStore`） | Cookie Store API は未実装（`document.cookie` も未実装）。 |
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
| `CanvasRenderingContext2D`, `Path2D`, `ImageData`, `ImageBitmap`, `OffscreenCanvas` | Canvas 2D API は未実装。 |
| `WebGLRenderingContext`, `WebGL2RenderingContext`, `GPU` | WebGL / WebGPU は未実装。 |
| `Image`, `Audio` | `new Image()` / `new Audio()` コンストラクタは未実装。 |
| `AudioContext`, `OfflineAudioContext`, `AudioNode` | Web Audio API は未実装。 |
| `MediaStream`, `MediaRecorder`, `MediaSource`, `SpeechSynthesis`, `SpeechRecognition` | メディアキャプチャ・ストリーミング・音声合成／認識は未実装。 |
| `SVGElement` および各種 `SVG*Element` | SVG DOM インターフェースは未実装。 |
| `Animation`, `DocumentTimeline` | Web Animations API は未実装。 |

### デバイス・権限・認証・通知

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Clipboard`（`navigator.clipboard`） | クリップボード読み書き API は未実装。 |
| `Geolocation`（`navigator.geolocation`） | 位置情報 API は未実装。 |
| `Permissions`（`navigator.permissions`） | 権限状態照会 API は未実装。 |
| `MediaDevices`（`navigator.mediaDevices`） | カメラ・マイク列挙／取得は未実装。 |
| `CredentialsContainer`（`navigator.credentials`）, `PublicKeyCredential` | Credential Management / WebAuthn は未実装。 |
| `Notification` | デスクトップ通知 API は未実装。 |
| `Gamepad`, `BatteryManager`, `WakeLock`, `Bluetooth`, `USB`, `HID`, `Serial`, `MIDIAccess` | ハードウェア・センサー系 Web API は未実装。 |

### Web Crypto の未実装部分

| オブジェクト / API | 現状・未対応内容 |
|---|---|
| `Crypto`, `SubtleCrypto`, `CryptoKey` | コンストラクタは未実装。 |
| `crypto.subtle`（`digest` 以外） | `encrypt`, `decrypt`, `sign`, `verify`, `generateKey`, `deriveKey`, `deriveBits`, `importKey`, `exportKey`, `wrapKey`, `unwrapKey` は未実装。 |

### ECMAScript 組み込みオブジェクト（goja の制約）

| オブジェクト | 現状・未対応内容 |
|---|---|
| `Intl`（`Intl.DateTimeFormat`, `Intl.NumberFormat`, `Intl.Collator`, `Intl.PluralRules`, `Intl.RelativeTimeFormat`, `Intl.Segmenter` 等） | ECMAScript 国際化 API（ECMA-402）は未実装。 |
| `WeakRef`, `FinalizationRegistry` | 弱参照・ファイナライザは未実装。 |
| `SharedArrayBuffer`, `Atomics` | 共有メモリ・アトミック操作は未実装。 |

### 既存オブジェクト内の主な未実装メンバー

- **`document`**: `cookie`, `referrer`, `readyState`, `visibilityState`, `hidden`, `activeElement`, `forms`, `images`, `links`, `scripts`, `styleSheets`, `getElementsByClassName()`, `getElementsByName()`, `createDocumentFragment()`, `createComment()`, `createElementNS()`, `write()`, `writeln()`, `hasFocus()`
- **`Element` / `Node`**: `outerHTML`, `innerText`, `children`, `childNodes`, `firstChild`, `lastChild`, `firstElementChild`, `lastElementChild`, `nextSibling`, `previousSibling`, `nextElementSibling`, `previousElementSibling`, `matches()`, `closest()`, `contains()`, `cloneNode()`, `replaceChild()`, `replaceWith()`, `append()`, `prepend()`, `before()`, `after()`, `insertAdjacentHTML()`, `insertAdjacentElement()`, `getElementsByClassName()`, `attributes`, `getAttributeNames()`, `dataset`, `focus()`, `blur()`, `click()`, `dispatchEvent()`
- **`location`**: `href` 代入、`assign()`, `replace()`, `reload()`（いずれも警告ログのみで遷移しない）
- **`navigator`**: `sendBeacon()`（警告ログのみで `false` を返す）
- **`URLSearchParams`**: `append()`, `delete()`, `set()`, `sort()`, `entries()`, `keys()`, `values()`, `forEach()`, `[Symbol.iterator]`（現在は読み取り系のみ）
- **`XMLHttpRequest`**: `responseType` の `"arraybuffer"` / `"blob"` / `"document"`、`responseXML`（常に `null`）、`upload`
