# 対応範囲リファレンス

[English](reference.md)

このマニュアルは html2pdf-go が対応する範囲の一覧です。内容はすべてソースコードで裏付けたものです。ここに書かれていない機能は**未対応**として扱ってください。

## 1. 概要

- 描画されるのは `<body>` の中身だけです（`<frameset>` 文書ではフレームの内容。「フレーム」を参照）。それ以外（`<head>`、`<title>`、`<meta>` など）は表示されません。
- スタイルの指定方法は次の 3 つです。
  - 文書内のどこにある `<style>` 要素でも読み込まれます（すべて、出現順）。
  - `<link rel="stylesheet" href="...">` 要素。`<style>` 要素と合わせて出現順に適用されます。読み込まれるのはローカルファイルだけで、相対パスはベースディレクトリが基準です。`AllowExternalFiles` を指定しない限りファイルはベースディレクトリの内側になければならず（`BaseDir` と `AllowExternalFiles` のオプションを参照）、通常のファイルで、サイズは 32 MiB 以下でなければなりません。`href` に `://` を含むものと `data:` で始まるものは無視され（リモート CSS は取得しません）、`rel` に `alternate` を含むものも無視されます。読み込めないローカルファイルを指す場合は、変換がエラーになります。
  - 要素の `style` 属性。
- スタイルシートの最上位にあるローカルファイルの `@import "file.css"` / `@import url(file.css)` は読み込まれます（`<style>` 要素の中でも外部 CSS ファイルの中でも同じで、それを含むファイルが基準の相対パスです。入れ子は最大 8 段、1 文書あたり最大 64 ファイルで、`<link>` と同じディレクトリの制限があります）。インポートされたルールは、インポートしたシートのルールより前に置かれ、URL の後ろのメディアクエリリストでそのルールをさらに制限できます（インポートする側のシート自身のメディア条件と AND で組み合わされます。`layer(...)` と `supports(...)` の条件は無視されます）。リモートのインポート（URL）と読み込めないインポートはスキップされ、リモートのものはリモートの `<link>` と同様に `-warn` で報告されます。未解決のまま届いた `@import`（例: ファイル解決をせずにライブラリへスタイルシートのテキストだけを渡した場合）は、未対応のアットルールとして報告されます。
- `<script>` は破棄され、JavaScript は実行されません。
- CSS コメント（`/* ... */`）は除去されます。未知のプロパティや不正な値は黙って無視されます。
- アットルールのブロックは、中に入れ子になったルールも含めて丸ごと読み飛ばされます。例外は次のとおりです。`@media`・`@supports`・`@layer`・`@container`・`@scope` は条件が成り立つときにルールが適用されます（下記の「メディアクエリ（`@media`）」と「アットルール」を参照）。名前のない `@page` 規則も例外で、その `size` と `margin`（`margin-top`、`margin-right`、`margin-bottom`、`margin-left` を含む）は適用され、中のマージンボックスは読み飛ばされます。下記の「ページボックス（`@page`）」を参照してください。`@property` と `@font-face` は解釈されて記録され、`@keyframes` と `@counter-style` は解釈されますが効果はありません（この 4 つは警告されません）。それ以外のアットルールは未対応として報告されます。
- `!important` は宣言の優先順位を上げます。宣言全体の値としてのキーワード `inherit`・`initial`・`unset`・`revert` と、ショートハンド `all` に対応しています（5 章「カスケード」を参照）。カスタムプロパティ（`--name`）、`var()`、`calc()`、`min()`、`max()`、`clamp()`、`attr()`、`env()` に対応しています（下記の「カスタムプロパティ（`var()`）」「`calc()`」「`min()`・`max()`・`clamp()`・`attr()`・`env()`」を参照）。
- GUI ブラウザでは、`<meta http-equiv="refresh" content="0;URL=index.php">` で文書の基準 URL から解決した URL に移動します。先頭の数値は待ち時間（秒）で、数値だけを指定すると現在のページを再読み込みします。JavaScript は不要です。ヘッドレスコマンドはこの指定による遷移を行いません。

### ページボックス（`@page`）

名前のない `@page` 規則は、`Options` と CLI が指定していないときにページサイズとページ余白を決めます。

書き方は簡単で、HTML の `<style>` の中に `@page` を書くだけです。次の例は、ページを A5 の横向きにして、周囲に 15mm の余白を付けます。

```html
<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  @page {
    size: A5 landscape;
    margin: 15mm;
  }
</style>
</head>
<body>
  <h1>見出し</h1>
  <p>この文書は A5 横向き、余白 15mm で出力されます。</p>
</body>
</html>
```

辺ごとに余白を変えたいときは、`margin-top` などを書き足します。

```css
@page {
  size: A4;
  margin: 20mm 15mm;      /* 上下 20mm、左右 15mm */
  margin-bottom: 25mm;    /* 下だけ 25mm に上書き */
}
```

`size` に書けるものは次のとおりです。

- 名前付きサイズ。`landscape` または `portrait` を前後どちらにも付けられます。例: `A4`、`A4 landscape`、`landscape A4`
- `landscape` または `portrait` だけ。ほかにサイズが無ければ A4 を使います
- 長さ 1 つ（正方形）または長さ 2 つ（幅、高さの順）。例: `10cm 20cm`

長さの単位はほかの CSS の長さと同じです（`px`、`pt`、`mm`、`cm`、`in`、`em`、`rem`）。パーセントと `auto` は無視します。

`margin` は CSS の margin と同じく 1〜4 個の値を取ります。`margin-top`、`margin-right`、`margin-bottom`、`margin-left` はその辺だけを上書きします。`auto` は 0 です。パーセントは無視します。

優先順位は、高い方から次のとおりです。

1. 明示した `Options` の値、または実際に渡した CLI フラグ。
2. `@page`。
3. 既定。A4、ページ余白 0（`body` 要素自身の margin とは別です）。

空の `PageSize` と余白 0 は未指定であり、明示した A4 や明示した 0 ではありません。CLI で `-page-size` を省略するとサイズは未指定のままで、`@page` が既定の A4 を置き換えられます。`-page-size A4` を渡すと `@page` より優先します。`-page-width` と `-page-height` は 0 より大きいとき、その辺の長さを上書きします。`MarginTop`、`MarginRight`、`MarginBottom`、`MarginLeft`（および `-margin-top`、`-margin-right`、`-margin-bottom`、`-margin-left`）は 0 でないとき、その辺の `Margin` を上書きします。辺ごとの値が 0 のときは、`Margin` や `@page` が別の値を指定していても、その辺を 0 にはしません。

`Options.Landscape` / `-landscape` はページを一度だけ入れ替え、`@page` の `portrait` または `landscape` より優先します。false のままなら、`@page` の `landscape` は適用されます。`PageWidth` と `PageHeight` を両方指定すると、その寸法をそのまま使い、`Landscape` と `@page` の `size` は無視します。

名前付きページとページセレクタ（`@page :left`、`:right`、`:first`、`:blank`、名前付きページ）は無視します。入れ子のマージンボックス（`@top-center`、`@bottom-left` など）は読み飛ばします。ヘッダーやフッターは描かず、変換も止めません。`@media` など別のアットルールの中にある `@page` は読みません。フレーム文書はこれまでどおりセルの大きさ・余白 0 でレイアウトされ、その文書自身の `@page` は適用しません。

## メディアクエリ（`@media`）

`@media` ブロックは出力メディアに対して評価され、一致したものが適用されます。`@media` は入れ子にでき、スタイルシートの `media` 属性も同じように扱います。環境は出力経路ごとに固定です。

- PDF・PNG 出力: 種別 `print`、幅と高さはページの内容ボックス（ページから余白を除いた部分）の CSS px。
- GUI ビューア: 種別 `screen`、ウィンドウのページ領域の CSS px（1 dp を 1 CSS px とし、幅は最低 320px）。ウィンドウの大きさが変わるとページを組み直します（Issue #347）。
- フレーム文書: 連続レイアウトでは `screen`、それ以外は `print` で、大きさはフレームのセル。

対応するクエリ構文は、メディア種別（`screen`・`print`・`all` と、不明な種別＝`not` の下でだけ一致）、`only` と `not` の前置、`and` の連結、カンマ区切りのリスト、特徴 `width`・`min-width`・`max-width`・`height`・`min-height`・`max-height`・`orientation` で、Media Queries 4 の範囲形式 `(width >= 600px)` や `(400px <= width <= 800px)` も含みます（範囲形式は width のみ。height 系の特徴は高さが分かっているときだけ一致します）。`em` と `rem` の長さは初期フォントサイズ 16px で解釈します。長さには `calc()`・`min()`・`max()`・`clamp()` も使えます。ただしパーセント項を含むものは除きます（メディア特徴にはパーセントの基準がありません）。MediaWiki のブレークポイント `calc(1120px - 1px)` はこの形で評価されます。特徴 `prefers-color-scheme` と `prefers-reduced-motion` も解釈しますが、エンジンは常にライト配色・動きの低減なしで描画するため、`(prefers-color-scheme: dark)` と `(prefers-reduced-motion: reduce)` は決して一致しません。スクリプトからは `window.matchMedia()` でクエリを評価でき、返る `MediaQueryList` はビューポートの変化で結果が反転すると `change` イベントを発火します。それ以外の特徴（height の範囲形式を含む）は、そのクエリを決して一致させません（不明な特徴に対する CSS の規定どおり）。

## アットルール

- **`@supports`**: 条件は、括弧内の宣言 `(property: value)`、`selector(...)` のテスト、またはそれらを `not`・`and`・`or` で組み合わせたものです（`and` と `or` の混在には、CSS と同様に括弧が必要です）。宣言は、エンジンがそのプロパティと値に対応しているときに成り立ちます。判定には `-warn` と同じチェッカーを使います（そのため `@supports (display: grid)` は真です）。カスタムプロパティは常に成り立ちます。ブロックのルールは条件が成り立つときだけ適用され、ブロックは入れ子にできます。
- **`@layer`**: `@layer a, b;` は順序を宣言し、`@layer name { ... }` と無名の `@layer { ... }` がルールを持ちます。レイヤーはすべてのスタイルシートを通じて最初の宣言順に並び、後のレイヤーは詳細度に関係なく前のレイヤーに勝ち、レイヤーの外のルールはすべてのレイヤーに勝ちます（通常の宣言の場合）。レイヤー内では詳細度と出現順が通常どおり働き、レイヤーは後から再度開けます。未実装: レイヤー間での `!important` 宣言の逆転（CSS では前のレイヤーの important が後のレイヤーの important に勝ち、レイヤー内の important がレイヤー外の important に勝ちますが、ここでは important も通常のレイヤー順に従うため、後のレイヤーとレイヤー外のルールが勝ちます）、およびネストしたレイヤーは平坦化されます（`outer.inner` は親の内側ではなく、他の名前と同じく最初の出現順で順位が決まります）。
- **`@container`**: サイズクエリ（`min-width`・`max-width`・`width`・`height`・`min-height`・`max-height`・`inline-size`・`block-size` とその `min-` / `max-` 形式、width の `(width >= 400px)` 範囲形式、`and`、`not`）は、実際のコンテナではなくメディア環境（ビューポートまたはページの内容ボックス）に対して評価されます。そのため封じ込めはなく、すべてのコンテナクエリが同じサイズを見ます。コンテナ名は省略可能で無視されます。`style()` と `scroll-state()` のクエリは決して一致しません。
- **`@scope`**: `@scope (root) { ... }` と `@scope (root) to (limit) { ... }` は、各セレクタの前にルートセレクタを祖先（子孫結合子）として付けたものとしてルールを適用します。`:scope` はルート自身を指します。limit は無視され、ルートがリストの場合は最初のセレクタだけを使います。
- **`@property`**: 登録されたカスタムプロパティ（`@property --name { syntax: ...; inherits: ...; initial-value: ... }`）の `initial-value` は、`var(--name)` がそのプロパティを参照していて、どの宣言も値を設定していないときに使われます（CSS と同様に、`var()` にフォールバックがあっても同じです）。`syntax` と `inherits` は記録されるだけで強制されません。値の型検査はなく、`inherits: false` で登録しても継承されます。
- **`@font-face`**: ルールは解釈されて記録されます（`Computed.FontFaces`: ファミリー名、`src` の URL、weight、style）が、フォントファイルは読み込まれません。テキストはエンジンの通常のフォント選択を使い続けます。
- **`@keyframes`・`@counter-style`**: 解釈されますが無視されます（アニメーションも独自カウンタもありません）。

## カスタムプロパティ（`var()`）

`--` で始まる名前の宣言がカスタムプロパティを定義します。他の継承プロパティと同じように継承され、任意のルール（`html` 要素に一致する `:root` を含む）やインライン `style` で設定でき、値の中で他のカスタムプロパティを参照できます。任意の宣言値の中の `var(--name)` と `var(--name, fallback)` は、値が適用される前に置換されます。フォールバックは入れ子にできます。名前の大文字小文字は区別します。参照の循環は、その循環に関わる名前をすべて無効にします。置換に失敗した宣言（フォールバックのない未定義・無効な名前）は捨てられ、前の宣言が残ります。これは CSS の「計算値の時点で無効」（本来は `unset` の値になる）の近似です。

| 名前 | 幅 × 高さ（pt） | 定義 |
|---|---|---|
| `A3` | 841.89 × 1190.55 | 297 × 420 mm |
| `A4` | 595.28 × 841.89 | 210 × 297 mm |
| `A5` | 419.53 × 595.28 | 148 × 210 mm |
| `A6` | 297.64 × 419.53 | 105 × 148 mm |
| `B4` | 728.50 × 1031.81 | JIS 257 × 364 mm |
| `B5` | 515.91 × 728.50 | JIS 182 × 257 mm |
| `B6` | 362.83 × 515.91 | JIS 128 × 182 mm |
| `Letter` | 612 × 792 | 8.5 × 11 in |
| `Legal` | 612 × 1008 | 8.5 × 14 in |
| `Tabloid` | 792 × 1224 | 11 × 17 in |
| `Executive` | 522 × 756 | 7.25 × 10.5 in |

A 判と JIS B 判のポイントは、ミリメートル × 72 / 25.4 を 0.01 pt に丸めた値です。`Letter`、`Legal`、`Tabloid`、`Executive` はインチの寸法そのものです。名前の大文字小文字は区別しません。これ以外の名前はエラーです。

## `calc()`

`calc()` は、通常の宣言で長さを受け付ける場所（`width`、`margin`、`padding`、`font-size`、`gap`、`flex-basis` など）で使えます。`var()` の置換後の値にも使えます。演算子は `+`、`-`、`*`、`/` で、括弧と入れ子の `calc()` に対応します。絶対単位（`px`、`pt`、`mm`、`cm`、`in`）、`em`、`rem`、`%` を 1 つの式に混在させられます。各項は解析時に畳み込まれ、値が使われるときに合計が解決されます（`em` は要素のフォントサイズ、`%` はそのプロパティで通常の百分率が使うのと同じ基準）。規則は次のとおりです。

- `+` と `-` は同じ種類同士（長さと長さ、数値と数値）のみ。長さと裸の数値の加減算は無効です。
- `*` は少なくとも片方が裸の数値であること（長さ × 長さは無効）。`/` は右辺が 0 でない裸の数値であること。
- 結果が裸の数値になる式は、その数値と同じ扱いになります。
- `%` の項を含む `calc()` は、百分率が不定になる場所では百分率と同じ扱いです。通常フローの `height` では無視され（親の高さが不定のため）、`%` に依存する `flex-basis` はコンテナの高さが確定しているときだけ解決されます。一方、位置指定ボックス（`absolute` / `fixed`）では、パーセントの `height`（`calc()` 内のパーセントを含む）は包含ブロックの高さに対して解決されます。
- 不正な式は、他の不正な値と同様に宣言全体が無効になります。
- `@page` と HTML 属性では `calc()` を受け付けません（メディアクエリでは使えます。上記「メディアクエリ」を参照）。
- `min()`、`max()`、`clamp()` は `calc()` の中では受け付けません。単独では使えます（下記を参照）。
- ビューポート単位、`ch`、`ex`、`pc` は `calc()` の中で使えます（6 章「長さ」を参照）。

## `min()`・`max()`・`clamp()`・`attr()`・`env()`

**`min()`・`max()`・`clamp()`** は、通常の宣言で長さを受け付ける場所で使えます。`var()` の置換後の値にも使えます（`@page` と HTML 属性では使えません）。`min(a, b, ...)` と `max(a, b, ...)` は 1 つ以上の引数、`clamp(lo, value, hi)` はちょうど 3 つの引数を取ります。各引数は、長さ、`calc()`、`100% - 20px` のような `calc()` なしの計算式、または別の `min()` / `max()` / `clamp()` です。引数は値が使われるときに、同じフォントサイズと百分率の基準で解決され、結果は最小値、最大値、または `max(lo, min(value, hi))` になります。すべての引数が裸の数値の場合は数値に畳み込まれます。数値と長さは混在できません。負の値を拒否するガード（`width`、`font-size` など）では、`min()` はいずれかの引数が負なら負、`max()` はすべてが負のときに負と見なします。`clamp()` は負とは判定されません。

**`attr()`** は、宣言の値の中で、値が適用される前に要素の属性テキストに置換されます。`attr(data-w)` は属性をそのまま挿入し、`attr(data-n px)` は属性が単位のない数値のときに単位キーワード（`px`、`em`、`%` など）を付け足し（`abc` や `3px` のような値は変換に失敗します）、`attr(data-x, fallback)` は属性がないとき、または型付き変換に失敗したときにフォールバックを使います。呼び出しの前後のテキストは保たれるので、`data-n="12"` のときの `attr(data-n)pt` は `12pt` です。使える値がなくフォールバックもない参照は、その宣言を「計算値の時点で無効」にします（プロパティは unset の値になります）。属性名の大文字小文字は区別しません。CSS Values 5 の `type()` 形式には対応していません。

**`env()`**: `env(safe-area-inset-top)`（および `-right`、`-bottom`、`-left`、`keyboard-inset-*` の名前）は `0px` です。それ以外の名前はフォールバック `env(name, fallback)` を使い、フォールバックがなければ失敗した `var()` と同様に宣言が無効になります。

## 2. 対応 HTML 要素

ここに載っていない要素や未知の要素は `display: inline` となり、インラインのテキストとして描かれます（テキストは表示されますが、特別なスタイルは付きません）。

### 文書構造

| 要素 | 描画方法 | 備考 |
|---|---|---|
| `body` | ブロック、margin 8px | 描画の起点。 |
| `div`, `section`, `article`, `header`, `footer`, `address` | ブロック | `address` は斜体です。 |
| `center` | ブロック、`text-align: center` | |
| `page-break` | ブロック、その位置で強制改ページ | 次のページを始めたい位置に `<page-break></page-break>`（または `<page-break>` だけ）を置きます。閉じていない `<page-break>` の後ろに書いた内容は、要素の後ろへ移されます。9 章を参照。 |
| `frameset` | フレームのグリッド | 下の「フレーム」を参照。 |
| `frame` | グリッドの 1 セル | 下の「フレーム」を参照。`noframes` の中身は描画されません。 |
| `iframe` | ブロックレベルの埋め込み文書 | 下の「インラインフレーム」を参照。 |
| `head`, `style`, `script`, `title`, `meta`, `link`, `noscript`, `template`, `object`, `embed` | 非表示（`display: none`） | 子要素を含めて一切描画されません。 |
| `dialog` | `open` なしのときは非表示（`display: none`）、`open` ありのときはブロック | 作者 CSS の `display` で上書きできます。 |

### フレーム

`<frameset>` を含む文書（複数ある場合は最初の 1 つが使われます）は、`<body>` の代わりにフレームを並べた 1 ページとして描画されます。

- `rows` と `cols` はカンマ区切りのリストです。各トークンは px 数値（× 0.75 ポイント）、全体に対する割合（`30%`）、相対長（`*` は重み 1、`2*` は重み 2。ほかのトークンの残りを分け合う）のいずれかです。属性が無い方向は `100%` として扱います。領域は余白の内側のページ全体です。
- セルの数は行数 × 列数で、`frame` 要素が出現順に割り当てられます。余ったセルは空になり、余った frame は無視されます。
- `frame` の `src` は、ベースディレクトリ基準のローカルファイルとして読み込まれます。読めない場合は変換がエラーになります。URL である `src`（`//` で始まるもの、または `https:`、`data:`、`about:`、`blob:` などのスキーム付きのもの）と、`src` の無い frame は空のセルになります。
- 各フレーム文書は、セルの大きさをページサイズ、余白 0、外側と同じ Scale で個別にレイアウトされます。その文書の外部 CSS や画像は、そのファイルのあるディレクトリが基準になり、フレーム文書自体が frameset でもかまいません。
- フレーム文書の最初のページだけが表示され、内容はセルでクリップされます。
- `px` と `%` のトラックの合計が領域を超える場合は、すべてが比例して縮んで領域に収まり、相対長のトラックは 0 になります。
- 上限（入れ子 8 段、フレーム文書の総数 1000。frame、iframe、`srcdoc` を数える）を超えると変換エラーになります。

### インラインフレーム

ブロックレベルの子要素として現れた `iframe` は、文書を埋め込んだボックスとして描画されます。

- ボックスの大きさは、CSS の `width` / `height`、次に `width` / `height` 属性（ピクセル。`width` の % は親のコンテンツ幅に対する割合で、`height` の % は既定値にフォールバック）、最後に HTML の既定値 300x150 px の順で決まります。マージン、パディング、罫線は他のブロックと同じ扱いで、フレーム文書はコンテンツ領域に収まります。
- `srcdoc` があればその HTML を文書として使います（HTML の仕様どおり `src` より優先）。ローカルの `src` は基準ディレクトリから読み、読めない場合は変換エラーになります。URL である `src`（「フレーム」を参照）や、ソースが無い場合は空のボックスになります。
- フレーム文書はコンテンツ領域の大きさでレイアウトされ、最初のページだけがボックスでクリップされて表示されます。フレームと iframe は、入れ子 8 段、フレーム文書の総数 1000 の上限を共有し、どちらかを超えると変換エラーになります。
- `span` や `a` などのインライン要素の中にある `iframe` もブロックとして描画されます。そのインライン要素がブロックコンテナになります（`display` を参照）。ブロックの流れの直接の子である `iframe`（`p` の直接の子を含む）は、ブロックとして描画されます。
- 表のセル内の `iframe` は、列幅の計算で解決済みの幅（上のサイズの決め方）として数えられます。

### ブロックのテキスト

| 要素 | 描画方法 | 備考 |
|---|---|---|
| `p` | ブロック、margin `1em 0` | |
| `h1` – `h6` | ブロック、太字。サイズと余白は組み込みの既定値（8 章） | |
| `hr` | ブロック、margin `0.5em auto`、border `1px inset #808080` | 水平線。`inset` スタイルは実線で描かれます。 |
| `blockquote` | ブロック、margin `1em 0` | インデントなし。 |
| `pre` | ブロック、等幅 | 等幅フォントで描かれます。空白・改行は引き続き畳まれます。 |
| `code`, `kbd`, `samp`, `tt` | インライン、等幅、背景 `#f0f0f0` | |
| `i`, `em`, `cite`, `dfn`, `var` | 斜体 | |
| `br` | 強制改行 | |
| `wbr` | 改行可能位置 | 幅はゼロで描画されません。 |
| `b`, `strong` | 太字 | |
| `u`, `ins` | 下線 | |
| `s`, `del`, `strike` | 取り消し線 | |
| `small` | 小さい文字（0.83em） | 入れ子にすると親要素に対して縮小されます。 |
| `sub`, `sup` | 小さい文字（0.83em）でベースラインを下げる／上げる | UA スタイルの `sub { vertical-align: sub }` と `sup { vertical-align: super }` で実現しています。作者 CSS で上書きできます（例: `sup { vertical-align: baseline }`）。 |
| `mark` | 黄色のハイライト背景 | |
| `q` | 引用符で囲まれたインライン引用 | 前後に自動で `“…”`（入れ子では `‘…’`）を付与します。`lang` 属性による言語別の引用符切り替えと CSS の `quotes` プロパティは未対応です。 |
| `ruby`, `rt`, `rp` | ベーステキストの上に注釈 | 注釈はベースの半分のサイズで、行の高さは注釈に合わせて広がります。`rp` のフォールバック括弧は描画されません。注釈はベース区間ごとに割り当てられます。各 `rb`（または `rt` の間のベースの並び）が1区間となり、各 `rt` は自分の区間の中央に配置され、`rbc`/`rtc` の組は順番に対応します。ベースが1区間だけのときは、複数の `rt` が1つのグループ注釈にまとまります。入れ子の `ruby` は外側のベースの中で自身の注釈を描画します。縦書きでのルビは未対応です。 |
| `a` | 青色・下線 | PDF では `http`、`https`、`mailto`、同一文書のフラグメントがクリック可能です。他のスキームは無視し、URL は取得しません。 |

### リスト

| 要素 | 描画方法 | 備考 |
|---|---|---|
| `ul`, `ol` | ブロック、margin `1em 0`、`padding-left: 40px` | 別のリストの中では margin 0。 |
| `li` | マーカー付きのリスト項目 | マーカーの規則は 9 章。 |

### 表

| 要素 | 描画方法 | 備考 |
|---|---|---|
| `table` | 表 | 入れ子の表も使えます。 |
| `thead`, `tbody`, `tfoot` | 行グループ | 行はソース順に配置されます（`tfoot` は末尾に移動しません）。最初の `thead` は改ページ時に繰り返されます。 |
| `tr` | 表の行 | |
| `td` | セル、padding 1px | |
| `th` | セル、padding 1px、太字、中央寄せ | |
| `caption` | — | 表の上に描画します。 |
| `colgroup`, `col` | — | 列幅は有効です。`width` 属性と CSS の `width` が `span` とともに列幅の決定に使われます（セル側のより広い指定が優先）。幅以外の列単位のスタイルは適用されません。 |

`table`・行グループ・`tr` の直下に置かれたテキストや、行以外の要素は描画されません。

### 画像

| 要素 | 描画方法 | 備考 |
|---|---|---|
| `svg` | インライン画像 | 埋め込みのベクター図形を SVG 画像レンダラーでラスタライズします。プレゼンテーション属性の `currentColor` は計算済みの文字色を使います。SVG の CSS 全般とテキスト描画はこの対応範囲に含みません。 |
| `img` | インライン画像 | `src` を使用。PNG・JPEG・GIF・SVG（ラスタライズ）。9 章を参照。 |
| `canvas` | インライン画像 | サイズは `width` / `height`（既定 300 × 150 px）と CSS で決まる。スクリプトが Canvas 2D API で描いた内容を表示し、描かなければ空白。「スクリプト: Canvas 2D」を参照。 |

### 非表示要素

「文書構造」の `display: none` の一覧を参照してください。CSS の `display: none` で任意の要素を非表示にもできます。

## 3. 対応属性

実装が読む属性は次のものだけです。それ以外の属性（`alt`、`align`、`bgcolor`、`border`、`cellpadding`、`cellspacing`、`start` など）は効果がありません。属性名は大文字小文字を区別しません。

| 属性 | 対象要素 | 効果 |
|---|---|---|
| `class` | すべての要素 | `.class` セレクタのマッチに使われます（空白区切りの複数指定可）。 |
| `id` | すべての要素 | `#id` セレクタのマッチと、レイアウトされた位置への PDF リンクに使われます（大文字小文字を区別する）。 |
| `href` | `a` | 対応 URL とフラグメントの PDF リンク先。 |
| `style` | すべての要素 | インラインの宣言。優先順位は最高です。 |
| `src` | `iframe`、`frame` | ローカルの HTML ファイルのパス（`BaseDir` 基準。`AllowExternalFiles` を指定しない限り `BaseDir` の内側に限られ、サイズは 32 MiB 以下）。URL（`//` で始まるもの、または `https:`、`data:`、`about:` などのスキーム付きのもの）は読み込まれず、空のボックス／セルになります。読めないファイルはエラーです。`iframe` では `srcdoc` が優先されます。 |
| `srcdoc` | `iframe` | 埋め込む文書の HTML ソース。`src` より優先されます。 |
| `rows`、`cols` | `frameset` | カンマ区切りのトラックの大きさ（px、割合、相対長 `*` / `2*`）。`px` と `%` のトラックが領域を超える場合は、比例して縮んで領域に収まります。 |
| `src` | `img` | 画像ファイルのパス、または `data:` URI。相対パスは `BaseDir` を基準に解決され、`AllowExternalFiles` を指定しない限り `BaseDir` の内側に限られます。`//` や `\\` で始まるパスは読み込まれません。1 つの PDF に含まれるデコード後の画像は合計 1 億ピクセルまでで、予算を超える画像はスキップされます。`data:` URI は base64 形式（`data:image/png;base64,...`）とパーセントエンコード形式（`data:image/gif,...`）に対応し、メディアタイプを指定する場合は `image/*` でなければなりません。デコードできるのは PNG・JPEG・GIF で、SVG は width/height/viewBox から決まる固有サイズでラスタライズされます。`http(s)://` の URL（`://` を含むもの）は読み込まれません。 |
| `width` | すべての要素（意味があるのは `img`、`iframe`、`table`、`td`、`th`、ブロック要素） | CSS の長さとして解釈され、単位なしの数値は px。最も優先順位の低い `width` として扱われ、CSS の `width` があればそちらが優先されます。負の値や不正な値は無視されます。 |
| `height` | `iframe`、`img` | 単位なしの px 数値のみ（% は無視）。最も優先順位の低い `height` として扱われ、CSS の `height` があればそちらが優先されます。`img` では「画像」を参照。 |
| `rowspan` | `td`, `th` | 結合する行数。1 以下や数値でない値は 1。上限は 1000 で、行グループの残り行数に制限されます。 |
| `colspan` | `td`, `th` | 結合する列数。1 以下や数値でない値は 1 として扱われます。上限は 1000。 |

## 4. CSS セレクタ

| 対応するもの | 例 |
|---|---|
| ユニバーサル | `*` |
| 要素（大文字小文字を区別しない） | `p` |
| クラス（大文字小文字を区別する） | `.note` |
| 要素 + クラス | `p.note` |
| 複合クラス | `.a.b`, `td.a.b` |
| ID（大文字小文字を区別する。1 つの複合セレクタに最大 1 つ） | `#main` |
| 要素 + ID、クラス + ID | `div#main`, `.a#b`, `div.note#main` |
| 子孫（空白） | `.total td`, `div p span` |
| セレクタリスト（カンマ） | `h1, h2, .title` |
| 属性セレクタ: 存在、`=`、`~=`、`\|=`、`^=`、`$=`、`*=`（任意の `i` / `s` フラグ付き） | `[type]`, `[type=text]`, `[title~="a b"]`, `[lang\|=en]`, `[href$=".pdf" i]` |
| 子・隣接兄弟・一般兄弟コンビネータ | `ul > li`, `h1 + p`, `h1 ~ p` |
| 構造擬似クラス | `:root`, `:first-child`, `:last-child`, `:only-child`, `:nth-child()`, `:nth-last-child()`, `:nth-of-type()`, `:nth-last-of-type()`, `:first-of-type`, `:last-of-type`, `:only-of-type`, `:empty` |
| 否定 | `:not(.a)`, `:not(.a, #b)`（複合セレクタのみ） |
| いずれかに一致 | `:is(.a, .b)`, `:where(.a, .b)`: 引数はセレクタリストで、各引数は結合子を含む複合セレクタでもよい（`:is(div > p, section p)`）。寛容なリストで、解釈できない引数は捨てられ、残りで照合します（すべて解釈できないときだけ無効） |
| 関係セレクタ | `:has(b)`, `:has(> img)`, `:has(+ p)`, `:has(~ p)`, `:has(> p > b, em)`: 相対セレクタで、それぞれ任意の結合子（`>`, `+`, `~`。なければ子孫）で始まる。`:is()` と同じく寛容なリストで、解釈できない引数は捨てられます。`:has()` の内側に入れ子になった `:has()`（深さによらない）は無効で、その分岐は捨てられます |
| `an+b of S` | `:nth-child(2 of .x)`, `:nth-last-child(odd of li:not(.hidden))`: まず兄弟を `S` で絞り込み、その一覧の中で `an+b` を数える |

| 対応しないもの | 例 |
|---|---|
| 動的擬似クラス（解釈はするが一致しない） | `:hover`, `:focus`, `:active`, `:visited`。セレクタ単体としては無効ですが、`:not()` の引数では、利用者操作の状態（`:hover`、`:focus`、`:focus-within`、`:focus-visible`、`:active`、`:visited`、`:target` など）は決して一致せず何も除外しないため、`.x:not(:focus)` はすべての `.x` に一致します |
| その他の擬似クラス（一致しない） | `:link`, `:checked`, `:disabled`, `:target`, `:lang()`, `:host` など |
| 擬似要素（解釈はするが一致しない。下記を参照） | `::before`, `::after`, `::placeholder`, `::backdrop`, `::marker` |

未対応の構文を使うセレクタ、空の断片（`#`、`div#`、`a..b`）を含むセレクタ、不正な形（閉じていない `[`、先頭や末尾の結合子）のセレクタは**無効**となり、どの要素にもマッチしません。無効なセレクタはエラーにならず、カンマ区切りの他のセレクタやルールの残りは有効なままです。スタイルシートと `querySelector` は同じセレクタエンジンを使います（`querySelector` は擬似要素を拒否します）。

GUI ビューアは `::selection` の `color` と `background-color` に対応します。
`user-select: none` を指定すると、その要素と子孫のテキストが選択範囲から除外されます。
子孫に `user-select: text` を指定すると、そのテキストを選択できます。

セレクタがそれ以外の擬似要素（`p::before`、`input::placeholder`、`::backdrop`、および旧来のコロン 1 つの `:before` / `:after`）で終わるスタイルシートのルールは、解釈され（擬似要素は詳細度の要素数に加算されます）ますが、どの要素にも一致しないため、その宣言は何も行いません。`content` は描画されず、その他の擬似要素にもスタイルは適用されません。`-warn` は宣言ごとではなく擬似要素そのもの（`css-pseudo-element`）を報告し、シートの残りは影響を受けません。

nth 系の擬似クラスは要素を 1 から数え、テキストとコメントは数えません。`-of-type` 系は同じタグ名の兄弟要素のみを数えます。`an+b`（例: `2n+1`、`-n+3`）、整数、`odd`、`even` に対応します。`:nth-child()` と `:nth-last-child()` は `of <selector-list>` 句にも対応します（`-of-type` 系は対応しません）。`:empty` は Selectors Level 4 に従い、コメントと空白文字（スペース、タブ、LF、CR、フォームフィード）だけのテキストを無視します。空白だけのテキストも内容として扱うブラウザがあります。

## 5. カスケード

宣言は次の順に適用され、後の段階が前の段階を上書きします。

1. `width` 属性のヒント
2. 組み込み（UA）スタイルシート（8 章）の通常の宣言
3. 作者スタイルシート（`<style>` 要素）の通常の宣言。カスケードレイヤー順（レイヤー外のルールはレイヤー内に勝ち、後のレイヤーは前のレイヤーに勝つ）、次に specificity の昇順、同じなら出現順（後のルールが勝つ）。作者のルールは specificity に関係なく UA のルールより優先されます。
4. インラインの `style` 属性の通常の宣言
5. 作者の `!important` 宣言（順序は 3 と同じ）
6. インラインの `!important` 宣言
7. UA の `!important` 宣言（組み込みスタイルシートにはありません）

1 つのルール内では後の宣言が勝ちます。`!important`（`! important` と書いても同じ）は値の末尾から読み取られ、カスタムプロパティとショートハンドにも働きます。`@layer` については「アットルール」を参照してください（レイヤー間での important 宣言の逆転は未実装です）。

**CSS 全体キーワード。** 宣言の値全体が `inherit`・`initial`・`unset`・`revert` のとき（`var()` から得られた場合も同じ）、ロングハンドごとに適用されます。`inherit` は（どのプロパティでも）親の計算値を取り、`initial` はそのプロパティの初期値、`unset` は継承されるプロパティでは `inherit`、それ以外では `initial` になり、`revert` はユーザーエージェントのスタイルシートが残した値に戻します（作者・インラインの `revert` はそれより前の作者宣言を無視します。継承されるプロパティではその値は継承値です）。`all: inherit | initial | unset | revert` は、エンジンが対応するすべてのプロパティにそのキーワードを適用します。カスタムプロパティは影響を受けず、`revert-layer` には対応していません。より長い値の中に書いたキーワード（`margin: 0 inherit`）は無効です。

**specificity** は左から順に比較する 3 つの数の組です。

1. セレクタ内の ID の数（すべての複合セレクタの合計）
2. クラス名・属性セレクタ・擬似クラスの数（同じく合計）。`:root` は 1 と数え、`:not()`・`:is()`・`:has()` 自体は数えず、引数のうち最も specificity が大きいものに置き換えます。`:where()` は何も数えません。`:nth-child(an+b of S)` は擬似クラス 1 つに、最も specificity が大きい `S` を加えて数えます。
3. 要素名の数（同じく合計）。`*` は 0 と数えます。

例: `#a` = (1, 0, 0)、`div#a.b` = (1, 1, 1)、`td.a.b` = (0, 2, 1)、`.total td` = (0, 1, 1)、`p` = (0, 0, 1)、`input[type=text]` = (0, 1, 1)、`li:first-child` = (0, 1, 1)、`p:not(#a)` = (1, 0, 1)。ID はクラスがいくつあっても常に優先されます。

**継承。** 継承されるプロパティは `font-size`、`font-weight`、`font-style`、`font-family`、`color`、`text-align`、`text-decoration`、`line-height` だけです。それ以外は要素ごとに初期値から始まります。

## 6. 値の形式

### 長さ

| 単位 | 意味 |
|---|---|
| `px` | 0.75pt（1/96 インチ） |
| `pt` | 1/72 インチ |
| `mm` | ミリメートル |
| `cm` | センチメートル |
| `in` | インチ（72pt） |
| `em` | その要素自身の `font-size`。`font-size` プロパティでは親の `font-size` |
| `rem` | ルートのフォントサイズ（16px = 12pt） |
| `pc` | パイカ、12pt |
| `ch`, `ex` | 要素の `font-size` の半分（0.5em）で近似します。フォントの「0」の幅や x 高さは読みません |
| `vw`, `vh`, `vmin`, `vmax` | ビューポートの幅、高さ、短辺、長辺の 1%。ビューポートはメディア環境（「メディアクエリ」を参照）で、PDF・PNG 出力ではページの内容ボックス、GUI ビューアではウィンドウのページ領域です。メディア環境を渡さないライブラリ呼び出しは既定値（余白なしの A4）を使います。スモール・ダイナミック・ラージ版（`svw`、`dvh`、`lvmin` など）は通常のものと同じです。 |
| `cqw`, `cqh`, `cqmin`, `cqmax` | コンテナクエリ単位は `vw`、`vh`、`vmin`、`vmax` に代替されます（`@container` と同様に実際のコンテナはありません） |
| `%` | プロパティごとに基準が異なる。`width`・`margin`・`padding`・罫線の太さは包含ブロックの幅、`font-size` は親の `font-size`、`line-height` はフォントサイズ、`border-radius` はボックスの幅（X）・高さ（Y） |
| 単位なし | px として扱う（例: `margin: 5`）。例外は `line-height`（倍率）、`font-weight`（太さ）、`font-size`（拒否される） |

それ以外の単位（`fr`、`vi`、`vb`、`lh`、`rlh`、`cap`、`ic`、`Q` など）は未対応です。`fr` は長さではなく（グリッドのもの）、常に無効です。先頭の `+` / `-` は受け付けます。`2.em` のような不正な数値は拒否されます。ビューポート単位は、変換する文書のメディア環境に対して解決されます。メディア環境は計算済みスタイルと一緒に運ばれるため、異なるメディア環境の文書を同時に変換できます。`calc()` の中では、`ch` と `ex` は `em` の項に、`pc` はポイントに、`vw` / `vh` / `vmin` / `vmax` はそれぞれ独自の項に畳み込まれ、`vmin` と `vmax` は式の解析時ではなく長さの解決時に短辺か長辺が選ばれます。上記の `min()`・`max()`・`clamp()` も参照してください。

### 色

| 形式 | 備考 |
|---|---|
| `#rgb`, `#rrggbb` | 16 進。不透明です。 |
| `#rgba`, `#rrggbbaa` | アルファ付き 16 進。`#rgba` は各桁を繰り返します（`#f008` は `#ff000088`）。`00` は完全な透明、`ff` は不透明です。 |
| `rgb()` / `rgba()` | `rgb(r, g, b)`、`rgba(r, g, b, a)`、およびスラッシュ形式 `rgb(r g b / a)`（`rgba(...)` も同じ形式を受け付けます）。RGB 成分は 0–255 またはパーセント。アルファは 0 から 1 の数値、またはパーセント（`0.5` または `50%`）です。区切りはカンマ・空白・`/`。範囲外は丸められます。アルファを省くと不透明です。 |
| 名前付き色 | CSS の 148 個の色キーワードすべて（`rebeccapurple`、`aliceblue`、`lightgoldenrodyellow` など。`gray` / `grey` の両方の綴りを含む）。いずれも不透明です。大文字小文字は区別しません。 |
| `hsl()` / `hsla()` | `hsl(120, 100%, 50%)`、`hsl(120 100% 50% / 0.5)`、4 番目の引数を取る `hsla(...)`。色相は度数の数値または角度（`deg`・`grad`・`rad`・`turn`）、彩度と明度はパーセント（または `none`）で、単位のない数値は無効です。 |
| `hwb()` | `hwb(120 20% 20% / 50%)`: 色相・白・黒。白と黒はパーセント（または `none`）で、単位のない数値は無効です。 |
| `lab()`, `lch()` | CIE Lab / LCH（D50）を sRGB に変換します: `lab(54.29 80.8 69.89)`、`lch(54.29% 106.84 40.85 / 0.8)`。L は 0–100（またはパーセント）で、`a` / `b` のパーセントは 100% あたり 125、彩度は 100% あたり 150 です。 |
| `oklab()`, `oklch()` | Oklab / Oklch を sRGB に変換します: `oklab(0.628 0.225 0.126)`、`oklch(62.8% 0.258 29.2)`。L は 0–1（またはパーセント）で、`a`・`b`・彩度のパーセントは 100% あたり 0.4 です。 |
| `color-mix()` | `color-mix(in srgb, red 30%, blue)`。補間色空間は `srgb` と `srgb-linear` のみです（色相の補間方法は未対応）。各色の前または後ろに任意のパーセントを付けられます。両方省略すると 50% / 50%、片方だけ省略すると 100% の残り、両方を指定して合計が 100% でないときは合計が 100% になるよう比例して調整され、合計が 100% 未満のときはその合計をアルファに掛けます。チャンネルはアルファで事前乗算して混合します。`currentColor` は混合できません。 |
| `currentColor` | 要素の計算済みの `color`。`color` プロパティ自身では継承された色。`color`、`background-color`、`border` の色、グラデーションのストップで有効で、要素のすべての宣言が適用された後に解決されます（宣言の順序は関係ありません）。 |

sRGB の色域の外にある `lab()`・`lch()`・`oklab()`・`oklch()` の色は、チャンネルごとに切り詰められます（色域マッピングはありません）。成分としての `none` は 0 と読みます。色関数の区切りは `rgb()` と同じくカンマ・空白・`/` です。

アルファは色を受け付けるすべての箇所（`color`、`background-color`、`border-color`、および色を取るショートハンド）で有効です。PDF と PNG のどちらでも、すでに描かれたものの上に合成されます。不透明な色は、アルファを書かなかった色と同じ方法で描かれます。

未対応: 色の値としての `transparent`（`transparent` は引き続き `background-color` をクリアします）、`color()`、`light-dark()`、相対色構文（`rgb(from red r g b)`）、システムカラー、他の色空間での `color-mix()`。文字色の既定は黒（`color` の初期値）です。

## 7. 対応 CSS プロパティ

ここに載っていないプロパティは無視されます。

| プロパティ | 値 | 備考 |
|---|---|---|
| `display` | 任意のキーワード | レイアウトが認識するのは `none`、`block`、`list-item`、`table`、`table-row-group`、`table-row`、`table-cell`、`table-caption`、`grid`、`flex`、`inline-flex`（ブロックレベルの flex コンテナとしてレイアウト。エンジンには atomic なインラインボックスがありません）。それ以外の値（`inline`、`inline-block` など）はすべてインライン扱い。`display: inline`（未知の要素や `<react-app>` のようなカスタム要素の既定値）または `display: contents` の要素で、フロー内の内容にブロックレベルのボックスを含むものは、ブロックコンテナとしてレイアウトされ、そのブロックは自分のボックスを保ちます（CSS 2.2 §9.2.1.1「インラインボックス内のブロックレベルボックス」の近似。インライン要素自身の装飾はブロックとして扱われます）。値の検証はありません。 |
| `grid-template`, `grid-template-areas`, `grid-area` | 引用符で囲まれた長方形の領域と明示列、およびアイテム上の単一の領域名 | 名前で配置し、複数の行や列にまたがる領域を扱います。列には単純な長さ、`auto`、`min-content`、`max-content`、`1fr`、`minmax(0, auto)`、`minmax(0, max-content)`、`minmax(<length>, 1fr)` を指定できます。列は `grid-template-columns` でも指定できます。行の高さは内容に合わせます。 |
| `grid-template-columns` | `none`、`1fr`、`repeat(auto-fill, minmax(<length>, 1fr))`、`repeat(auto-fit, minmax(<length>, 1fr))`、または明示的なトラックの並び | 等幅の列に文書順で配置し、行の高さは内容に合わせます。`auto-fit` は空の列を折りたたみます。最小幅には非負の単純な長さまたはパーセントを指定できます。明示的なトラックの並び（`grid-template` に挙げた種類のトラックを 32 個まで）では列ごとに幅を決め、名前付き領域を持たないアイテムは空いているセルに文書順で配置します。 |
| `float` | `none`, `left`, `right` | 継承されません。float した要素はブロックとしてレイアウトされ（`img` はその大きさのボックス、`width` が無いほかの要素は内容に合わせて縮みます）、コンテナの左端または右端に寄ります。前の float で場所が足りなければその下に置かれます。後続のテキストやインライン内容は float の脇で幅が狭まり、先頭の単語が収まらない行は float の下へ送られます。float は親の高さを増やしませんが、ページの長さには含まれます。テーブルセル内の float はそのセルの中に収まります。未対応: `input`・`select`・`textarea`・`button`・`iframe` の float（インライン扱い）、float の脇に置かれたブロックボックス・テーブル・`iframe`（float と重なり、テキストだけが回り込みます）。 |
| `clear` | `none`, `left`, `right`, `both` | 継承されません。ブロックレベルの要素を、指定した側の float の下へ送ります。インライン要素では無視されます。 |
| `clip` | `auto`、空の `rect(top, right, bottom, left)` | 矩形の左右または上下が同じ位置の場合、absolute または fixed のボックスとその子孫を描画しません。テキストは文書ツリーに残ります。 |
| `clip-path` | `none`、面積のない基本図形: 向かい合う辺が同じ位置の `rect()`（`rect(0 0 0 0)`）、向かい合う inset の和が 100% 以上の `inset()`（`inset(50%)`）、半径 0 の `circle()` / `ellipse()` | 継承されません。ボックスとその子孫を描画しません（ボックスはフロー上の場所を保ちます）。それ以外の図形には対応しておらず、クリップせずに描画します。 |
| `visibility` | `visible`、`hidden`、`collapse` | 継承されます。`hidden`（または `collapse`）のボックスはレイアウト上の場所を保ちますが、テキスト・画像・背景は描画されません。`visibility: visible` の子孫は描画されます。可視な子孫を持たない hidden の absolute / fixed ボックスはレイアウトそのものを行いません。フロー内の hidden ボックスの罫線とフォームコントロールは描画されます。 |
| `position` | `static`, `relative`, `absolute`, `fixed`, `sticky` | 継承されません。`static` は通常フローです。`relative` はボックスをフローに残したまま、描画だけを inset の分ずらします（`left` が `right` より優先、`top` が `bottom` より優先。`top` / `bottom` のパーセンテージは、包含ブロックの高さが確定している場合（明示的な `height`、flex の stretch、初期包含ブロック）はその高さに対して解決し、不定の間は 0 として解決します）。`absolute` はボックスをフローから外し（後続の内容が詰まります）、最も近い位置指定祖先のパディングボックス、無ければページのコンテンツボックスを基準に配置します。`fixed` はページのコンテンツボックス基準で同じように配置し、ページ分割出力では各ページに同じページ内位置で繰り返し描き、ビューアではスクロールしてもビューポートにピン留めされます。`sticky` はボックスをフロー内の自然な位置に残し、他の位置指定値と同様に、その子孫の位置指定要素の包含ブロックになります。ビューアでは、包含ブロックがスクロールして過ぎる間、`top`（または `bottom`）の inset の端に貼り付き、そのブロックの範囲内にクランプされます。ピン留めはブロックレベルのボックスが対象で、ピン留めされたサブツリー内のリンクやフォームコントロールも、当たり判定ごと追従します。ピン留めされた要素の中に入れ子になったピン留め要素は単独ではピン留めされず、サブツリー全体が最も外側のピン留めと一体で動きます。横方向の貼り付き（`left` / `right`）は適用されません（ビューアは縦スクロールのみで、ページをウィンドウ幅に合わせるため）。位置指定されたボックスは、その子孫の位置指定要素の包含ブロックになります。描画順は `z-index` に従います（`z-index` の行を参照）。 |
| `z-index` | 整数、`auto` | 継承されません。位置指定ボックスに適用されます。描画は4つの層の順序で行われます: 負の `z-index` の位置指定ボックス（昇順、最も負のものが最初）がフロー内コンテンツの背後に描かれ、次にフロー内の非位置指定コンテンツ、次に `z-index: auto` または `0` の位置指定ボックスがツリー順、最後に正の `z-index` の位置指定ボックスが昇順に描かれます。整数の `z-index` を持つ最も近い位置指定祖先が、その部分ツリー全体の順序を決めます（簡略化したスタッキングモデルで、他の理由によるスタッキングコンテキストは形成されません）。`static` のボックスでは値に効果はありません。 |
| `top`, `right`, `bottom`, `left` | 長さ、パーセンテージ、`auto` | 継承されません。位置指定ボックスの inset です。`absolute` / `fixed` では `left` / `right` のパーセンテージは包含ブロックの幅、`top` / `bottom` は高さに対する割合です。`left` と `right` の両方を指定して `width` が auto の場合、ボックスはその間いっぱいに伸びます。片方だけの場合は auto の幅は内容に合わせて縮みます。軸の両 inset が auto の場合は、その軸ではフローに置かれたはずの位置を取ります（flex コンテナの子では、その子だけが flex アイテムだった場合の位置を `justify-content` と `align-items` / `align-self` に従って使います）。`top` と `bottom` の両方を指定して `height` が auto の場合、ボックスはその間いっぱいに伸びます（横方向と同じ）。明示した `height` は位置指定ボックスに適用されます（内容がそれより高ければ内容に合わせて伸びます）。インライン要素の中に入れ子になった絶対配置ボックスも同様にフローから外れます。その静的配置位置は、それを含むインラインの流れ（run）の開始位置で近似します。 |
| `inset` | 1〜4 個の長さ / パーセンテージ / `auto` | `top`、`right`、`bottom`、`left` の一括指定で、`margin` と同じ展開をします。継承されません。 |
| `flex-direction` | `row`、`row-reverse`、`column`、`column-reverse` | flex コンテナ用。継承されません。column 方向ではアイテムが自然な高さで縦に積まれます。 |
| `flex-wrap` | `nowrap`、`wrap`、`wrap-reverse` | flex コンテナ用。継承されません。 |
| `flex-flow` | 方向と折り返しの値（どちらか一方でも可） | `flex-direction` と `flex-wrap` のショートハンド。継承されません。 |
| `flex` | `none`、`auto`、`initial`、または grow/shrink の数値と basis | `flex-grow`、`flex-shrink`、`flex-basis` の一括指定。数値だけの場合は grow がその値で basis は `0%`。継承されません。 |
| `flex-grow`、`flex-shrink` | 数値 | 余りは `flex-grow` の比で配分し、不足は `flex-shrink` × basis の比で差し引きます。どのアイテムも min-content サイズを下回りません（row では min-content 幅、確定高さのある column では min-content 高さ）。継承されません。 |
| `flex-basis` | 長さ、`auto`、`content` | 伸縮前のアイテムの基準サイズ。`auto` のときは `width` か内容で決まります。継承されません。 |
| `justify-content` | `flex-start`、`flex-end`、`center`、`space-between`、`space-around`、`space-evenly` | `start`/`left` は `flex-start`、`end`/`right` は `flex-end` として読みます。row 方向のみ。auto マージンが余りを先に吸収します。継承されません。 |
| `align-items`、`align-self` | `stretch`、`flex-start`、`flex-end`、`center`、`baseline` | `baseline` は `flex-start` として読みます。`align-self: auto` のときはコンテナの `align-items` を使います。継承されません。 |
| `gap`、`row-gap`、`column-gap` | 長さ、`normal` | flex アイテム間と flex ライン間、または grid の行間と列間の間隔。grid の行間のパーセントは内容の高さが確定していればその高さに対して解決し、不定なら 0 になります。継承されません。 |
| `font-size` | 長さ、または `xx-small` `x-small` `small` `medium` `large` `x-large` `xx-large` `smaller` `larger` | キーワードは 9, 10, 13, 16, 18, 24, 32px。`smaller` = 0.8333em、`larger` = 1.2em。単位なしの数値や負の値は無視。継承されます。 |
| `font-weight` | `bold`, `bolder`, `normal`, `lighter`, 数値 | `bold`/`bolder` = 700、`normal`/`lighter` = 400。数値は 700 以上なら太字、未満なら通常。継承されます。 |
| `font-style` | `normal`, `italic`, `oblique` | 継承されます。`oblique` は `italic` と同じフェイスを使います。 |
| `font-family` | カンマ区切りのファミリー名 | 各名前から前後の空白と引用符（`'` または `"`）を取り除きます。名前は先頭から順に、インストール済みフォントのファミリー名（大文字小文字を区別せず、name テーブルのみ。ファイル名では照合しない）と照合され、最初に一致したものが使われます（必要に応じて太字・斜体・太字斜体のフェイス。ファミリーに無いスタイルは通常または太字のフェイスにフォールバックします）。汎用名 `monospace` は、Webブラウザの等幅フォントのデフォルトと同じ考え方で、OSと言語環境によって解決されます。日本語の Windows では MS Gothic、英語の Windows では Courier New、日本語の macOS では Osaka-Mono、英語の macOS では Courier、Linux では fontconfig の一般的な選択（日本語なら Noto Sans Mono CJK JP、それ以外は DejaVu Sans Mono や Liberation Mono）です。言語環境は LC_ALL、LC_CTYPE、LANG の順に読み、判定できない場合はその OS の日本語候補と欧文候補の両方を試します。ブラウザのデフォルト候補がどれもインストールされていない場合は、ファミリー名に "Mono" を含むインストール済みフォント（日本語対応のものを優先）を使い、等幅フォントが全く無ければ基本フォントにフォールバックします。解決されたフォントにグリフが無い文字は、基本フォント（同じ太さ）にグリフがあれば文字単位で基本フォントで描かれます。そのため、等幅フォントに日本語グリフが無くても、`<pre>` や `<code>` 内の日本語は表示されます。斜体のフェイスに日本語グリフが無い場合も、斜体の日本語は同様にフォールバックします。どちらのフォントにも無い文字は描かれません。それ以外の汎用名（`serif`、`sans-serif`、`cursive`、`fantasy`、`system-ui`、`ui-serif`、`ui-sans-serif`、`ui-monospace`、`ui-rounded`）は読み飛ばされます。一致がなければ基本フォントを使います。継承されます。 |
| `color` | 色 | 継承されます。罫線色の既定値でもあります。 |
| `background-color` | 色、`transparent`、`none` | ブロック、表、行（`tr`）、セルに描かれます。インライン要素にも、行ごとにテキストの背面へ描かれます。`transparent` と `none` はクリアします。背景画像はこの色の上に描かれます。 |
| `background-image` | `url(...)`、`linear-gradient(...)`、`radial-gradient(...)`、`conic-gradient(...)`、`repeating-` 系、`none` | 画像 1 枚、またはグラデーション 1 つ。`radial-gradient()` は、省略可能な `circle` または `ellipse`（既定は `ellipse`）、サイズ（`closest-side`・`farthest-side`・`closest-corner`・`farthest-corner`。既定は `farthest-corner`。円の半径は長さ 1 つ、楕円の半径は長さ 2 つで、領域に対するパーセントも可）、`at <position>`（既定は `center`）を取り、その後にカラーストップが続きます。`conic-gradient()` は、省略可能な `from <angle>` と `at <position>` を取り、その後に角度またはパーセント（全周に対する）で位置を指定したカラーストップが続きます。`repeating-linear-gradient()`・`repeating-radial-gradient()`・`repeating-conic-gradient()` は、最初のストップから最後のストップまでの区間でストップを繰り返します。カラーヒント（ストップの間に置く単独のパーセント）、位置が 2 つあるストップ、ストップの色としての `transparent` キーワードは拒否されます（`rgba(r, g, b, 0)` と書いてください）。この行のこのあとの説明はすべての種類のグラデーションに当てはまり、`background-size`・`background-position`・`background-repeat` は適用されず、padding ボックスを塗ります。`linear-gradient()` は、省略可能な方向（`deg`・`grad`・`rad`・`turn` の角度、単独の `0`、`to top` / `to right` / `to bottom` / `to left`、`to top right` のような隅指定。既定は `to bottom`）と、2 つ以上のカラーストップを取ります。カラーストップは色と、省略可能な位置（パーセントまたは長さ）です。位置のないストップは、位置のある前後のストップの間に等間隔で置かれます（先頭の既定は 0%、末尾は 100%）。前のストップより手前に書かれたストップは、前のストップの位置まで引き上げられます。位置が 2 つあるストップや、不正な引数が 1 つでもあると、グラデーション全体が拒否されます。`background-size`、`background-position`、`background-repeat` はグラデーションには適用されません。常に padding ボックス全体を塗り、border ボックス（角丸があれば丸め）でクリップされます。グラデーションと `url(...)` は排他です（最後に指定したものが有効）。この行の残りは画像についての説明です: 画像 1 枚。PNG / JPEG / GIF / SVG（ラスタライズ）で、`<img>` と同じ読み込みです（`data:` URI を含む。`BaseDir` / `AllowExternalFiles`。リモートは取得しない）。同じ URL は、レイアウト中に文書あたり 1 回だけ読まれます。繰り返される `thead` が毎ページに描く場合も同様です。ページの描画では、その URL を文書全体でさらにもう 1 回読みます。ブロック、表、行、セル、iframe に、背景色の上へ描かれます。`url(...)` の画像はインライン要素には描かれませんが、グラデーションはインライン要素にも、padding ボックスの代わりにテキストの範囲を領域として描かれます。`none` はクリアします。 |
| `background-repeat` | `repeat`、`no-repeat`、`repeat-x`、`repeat-y`、または `repeat` / `no-repeat` を 2 つ | 初期値は `repeat`。`space` と `round` は拒否されます。 |
| `background-position` | `left` `right` `top` `bottom` `center` と長さ / パーセントを 1 つまたは 2 つ | 初期値は `0% 0%`（padding ボックスの左上）。値が 1 つのときは、もう一方の軸は `center` です。パーセントは、画像のその位置を padding ボックスの同じ位置に合わせます。キーワードは順不同です（`top left`）。端からのオフセット形式（`right 10px bottom 20px`、およびインセットとしての `top 10px`）は拒否されます。 |
| `background-size` | `auto`、`cover`、`contain`、または長さ / `auto` を 1 つまたは 2 つ | 初期値 `auto` は画像のピクセルサイズ × 0.75 で、`<img>` と同じ倍率です。`cover` と `contain` は padding ボックスに対して縦横比を保ちます。長さ 1 つは幅で、高さは縦横比に従います。一方の軸の `auto` も同様です。パーセントは padding ボックスが基準です。負の長さは拒否されます。 |
| `background` | ショートハンド | 色・画像・繰り返し・位置・サイズを初期値に戻してから、1 層を適用します。`url(...)` またはグラデーション関数（`linear-gradient(...)`、`radial-gradient(...)`、`conic-gradient(...)`、`repeating-` 系）が画像です（両方は不可）。`/` は位置とサイズの区切りです（`center / cover` または `center/cover`）。`transparent` と `none` は色をクリアしたままにし、`none` は画像もクリアしたままにします。カンマ区切りの複数層は未対応で、`-warn` が値を報告します。書かれた場合は最初の層だけを使います。`scroll`、`fixed`、`local`、`border-box`、`padding-box`、`content-box` は無視され、描画は常に `scroll`、クリップは border ボックス、配置の基準は padding ボックスです。 |
| `mask-image` | `url(...)`、`none` | 対応するのはアイコンのパターンだけです。背景の描画が `background-color` のみ（`background-image` もグラデーションも無い）の要素では、その色がマスク画像のアルファチャネルで切り抜かれて描かれます（色は background-color で着色）。Wikimedia Codex などのアイコン方式がこの形です。`-webkit-mask-image` の綴りも別名として受け付けます。層は 1 つだけです。カンマ区切りの複数層やグラデーションは未対応として扱い、その要素は通常の描画のままになります。サイズと位置の基準は border ボックスです。マスク画像が読み込めない場合は、その色については何も描きません（ベタ塗りへのフォールバックはしません）。要素の内容へのマスク適用、`mask-mode`、`mask-origin`、`mask-clip`、輝度マスクは未対応です。 |
| `mask-repeat` | `repeat`、`no-repeat`、`repeat-x`、`repeat-y`、または `repeat` / `no-repeat` の 2 つ | 初期値は `repeat`。`space` と `round` は拒否されます。`-webkit-` の綴りは別名です。 |
| `mask-position` | `left` `right` `top` `bottom` `center` と長さ / パーセントの 1 つまたは 2 つ | 初期値は `0% 0%`（border ボックスの左上）。規則は `background-position` と同じで、基準は border ボックスです。`-webkit-` の綴りは別名です。 |
| `mask-size` | `auto`、`cover`、`contain`、または長さ / `auto` の 1 つまたは 2 つ | 初期値 `auto` は画像のピクセルサイズ × 0.75。規則は `background-size` と同じで、基準は border ボックスです。`-webkit-` の綴りは別名です。 |
| `mask` | ショートハンド | マスク画像・繰り返し・位置・サイズを初期値に戻してから、1 層を適用します（`url(...)`、繰り返し、位置、`/` の後のサイズ）。 |
| `text-align` | `left`, `right`, `center` | `justify` と `start` は `left`、`end` は `right` になります。継承されます。親より狭い表の中央寄せにも使われます。 |
| `text-decoration`, `text-decoration-line` | `none`、または `underline` と `line-through` の組み合わせ | `overline` は無視されます。継承されます。 |
| `font` | `[style] [weight] [variant] [stretch] size[/line-height] family` | `font-style`、`font-weight`、`font-size`、`line-height`、`font-family` のショートハンド。`size` と `family` は必須で、`size` と `line-height` は個別のプロパティと同じ規則で読み、ファミリー一覧には引用符付きの名前を含められます。サイズより前には `italic`/`oblique`、`bold`/`bolder`/`lighter` または数値（1〜1000）と `normal` を置けます。`font-variant` の語（`small-caps` など）と `font-stretch` の語（`condensed`、`expanded` など）は受け付けますが無視されます。省略したサブプロパティは初期値（`normal`、太さ 400、`line-height: normal`）に戻ります。不正な値やシステムフォント名（`caption`、`menu` など）は宣言全体が無視されます。 |
| `line-height` | `normal`, 数値, 長さ | 数値はフォントサイズの倍率、長さ（`%` を含む）は絶対値。継承されます。 |
| `vertical-align` | `baseline`, `sub`, `super`, `text-top`, `text-bottom`, `middle`, `top`, `bottom`, 長さ, `%` | インライン要素・画像・コントロールに効きます。長さは正で持ち上げ（負で下げ）、`%` は要素自身の `line-height` が基準です。`sub` / `super` はフォントサイズの 0.2 / 0.35 倍ずらします。`middle`・`text-top`・`text-bottom` は親のフォントが基準です（`middle` は x-height を親フォントサイズの半分で近似）。`top` / `bottom` はボックスを行ボックスの上端／下端に揃えます（近似: 行の高さの計算では通常のボックスとして先に数えます）。継承されません。表のセルには適用されません。 |
| `margin` | 1〜4 個の長さ、`auto` | 通常フローのブロックでは、左右とも auto のマージンはコンテナより狭いボックス（`width` または `max-width` による）を中央寄せし、左だけ auto なら右寄せします。それ以外では `auto` は 0 として扱われます。flex レイアウトでは auto マージンが余りを吸収します。負の値も可。 |
| `margin-top`, `margin-right`, `margin-bottom`, `margin-left` | 長さ、`auto` | `margin` の各辺のロングハンド。 |
| `padding` | 1〜4 個の長さ | 負の値は 0 として扱われます。 |
| `padding-top`, `padding-right`, `padding-bottom`, `padding-left` | 長さ | `padding` の各辺のロングハンド。 |
| `width` | 長さ、`auto` | ブロックでは content 幅（`box-sizing: border-box` では border-box の幅）。表では表自身の padding と罫線を含む幅。パーセントは包含ブロックの幅が基準。 |
| `min-width`、`max-width` | 長さ、パーセンテージ、`auto`（min）/ `none`（max） | 継承されません。ブロック、フロート、位置指定ボックス、grid アイテム、flex アイテムの使用幅を制限します（`min-width` が `max-width` より優先）。flex アイテムでは、明示した `min-width` が縮小の下限である min-content 幅に代わるため、`min-width: 0` で内容より小さく縮められます。表、画像、フォームコントロールには適用しません。 |
| `box-sizing` | `content-box`、`border-box` | 継承されません。`border-box` では、ブロック、フロート、位置指定ボックス、flex / grid アイテムの `width`、`min-width`、`max-width` が border-box の幅を表します。 |
| 論理プロパティ | `margin-inline` / `-block`（`-start` / `-end`）、`padding-inline` / `-block`（同）、`inset-inline` / `-block`（同）、`border-inline` / `-block`（`-start` / `-end`、`-width`、`-style`、`-color` 形を含む）、`border-start-start-radius` など、`inline-size`、`block-size`、`min-inline-size`、`max-inline-size` | 横書き・左から右のテキストを前提に物理プロパティへ対応付けます: インライン開始 = 左、インライン終了 = 右、ブロック開始 = 上、ブロック終了 = 下。両側の形は値 1 つ（両側）または 2 つ（開始、終了）を取ります。 |
| `height` | 長さ、`auto` | `img` では画像の高さ（「画像」を参照）。高さだけなら幅は縦横比、`width` と両方なら両方を使う。`iframe` ではボックスの高さ。表のセルでは行の高さの最小値（border-box）。位置指定ボックス（`absolute` / `fixed`）ではボックスの高さで、パーセントは包含ブロックの高さに対して解決。それ以外ではパーセントは無視。それ以外の要素では無視。 |
| `border` | 太さ・スタイル・色（順不同） | 4 辺すべてに設定。太さ省略 = `medium`（3px）、色省略 = 要素の `color`、スタイル省略 = `none` なので、**`border: 1px red` は何も描きません**。 |
| `border-top`, `border-right`, `border-bottom`, `border-left` | `border` と同じ | 1 辺だけ。 |
| `border-width` | `thin`（1px）、`medium`（3px）、`thick`（5px）、長さを 1〜4 個 | |
| `border-style` | `none`, `hidden`, `solid`, `dashed`, `dotted`, `double`, `groove`, `ridge`, `inset`, `outset` を 1〜4 個 | `hidden` は `none`。`groove`・`ridge`・`inset`・`outset` は `solid` として描かれます。1 つでも不正な値があれば宣言全体が無視されます。 |
| `border-color` | 色を 1〜4 個 | 1 つでも不正な値があれば宣言全体が無視されます。 |
| `border-top-width`, `border-right-width`, `border-bottom-width`, `border-left-width` | 太さ | `border-width` の各辺のロングハンド。 |
| `border-top-style`, ... `border-left-style` | スタイル | `border-style` の各辺のロングハンド。 |
| `border-top-color`, ... `border-left-color` | 色 | `border-color` の各辺のロングハンド。 |
| `border-radius` | 長さ 1〜4 個、必要なら `/` に続けてさらに 1〜4 個 | 水平半径、`/` の後に垂直半径（省略時は水平と同じ）。順序は左上・右上・右下・左下。負の値は無視。パーセントはボックスの幅（X）・高さ（Y）が基準。 |
| `border-top-left-radius`, `border-top-right-radius`, `border-bottom-right-radius`, `border-bottom-left-radius` | 長さ [長さ] | `border-radius` の各隅のロングハンド。 |
| `page-break-before`, `break-before` | `always`, `page`, `left`, `right`, `auto`, `avoid` | 最初の 4 つは要素の前で強制改ページします。`left` と `right` は `always` と同じです（左右のページは選びません）。`auto` と `avoid` は取り消し。それ以外の値は無視。継承されません。9 章を参照。 |
| `page-break-after`, `break-after` | `always`, `page`, `left`, `right`, `auto`, `avoid` | 最初の 4 つは要素の後ろで強制改ページします。`left` と `right` は `always` と同じです。`avoid` は、要素の末尾と直後の内容が 1 ページに収まるとき、それらを同じページに保ちます。`auto` は強制改ページとその保持の両方を取り消します。それ以外の値は無視。継承されません。9 章を参照。 |
| `page-break-inside`, `break-inside` | `auto`, `avoid` | `avoid` は、ボックスが 1 ページの使用可能高さには収まるが現在のページの残りには収まらないとき、次のページへまとめて移します。それより高いボックスは分割されることがあります。`auto` は取り消し。それ以外の値は無視。継承されません。9 章を参照。 |
| `list-style-type` | `none`, `disc`, `circle`, `square`, `decimal`, `decimal-leading-zero`, `lower-alpha`, `lower-latin`, `upper-alpha`, `upper-latin`, `lower-roman`, `upper-roman`, `lower-greek`, `cjk-decimal`, `hiragana`, `katakana`, `hiragana-iroha`, `katakana-iroha`, `japanese-informal`, `japanese-formal`、または `<string>` | 継承されます。初期値は `disc`。9 章を参照。 |
| `list-style-position` | `outside`, `inside` | 継承されます。初期値は `outside`。 |
| `list-style-image` | `none`, `url(...)` | 継承されます。初期値は `none`。画像をマーカーとして描画し、読み込めない場合は `list-style-type` にフォールバックします。 |
| `list-style` | `none`、または `list-style-type`・`list-style-position`・`list-style-image` の組み合わせ | ショートハンド。省略したロングハンドは初期値に戻ります。1 つでも不正なトークンがあれば宣言全体が無視されます。 |

**ショートハンドとロングハンド。** 1〜4 個の値を取るショートハンド（`margin`、`padding`、`border-width`、`border-style`、`border-color`）は、上・右・下・左の順に展開されます。1 個なら全辺、2 個なら上下 / 左右、3 個なら 上 / 左右 / 下です。`border` は全辺の太さ・スタイル・色を設定し、それ以前のロングハンドを上書きします。後から書いたロングハンドは、1 辺の 1 要素だけを上書きします。`border-radius` も同様に、左上・右上・右下・左下の順に展開されます。

**罫線と角丸の描画。** 各辺は罫線の太さの中心に線として描かれます。角丸がある場合、4 辺の太さと色が同じで、すべて `solid` の罫線は、角丸の 1 本の輪郭線として描かれます。太さ・色・スタイルが辺ごとに異なる場合や、`dashed`・`dotted`・`double` の辺がある場合は、直線 4 本が描かれ、角丸は背景の形にだけ反映されます。`double` は太さの 3 分の 1 の線 2 本で描かれます。半径がボックスに収まらないときは全体が縮小されます。背景画像は、色の上で、この背景色と同じ角丸の border ボックスにクリップされます。ページをまたぐボックスは、色の塗りと同じように、各断片をクリップします。表のセルは `border-radius` に対応しないため、セルの画像はセルの矩形にクリップされます。

ブラウザのフォントファミリーはユーザー設定ファイルで変更できます。[ブラウザのフォント設定](faq-fonts-ja.md#ブラウザのフォントを設定する)を参照してください。

## 8. 組み込み（UA）の既定スタイル

| セレクタ | 既定値 |
|---|---|
| `head`, `style`, `script`, `title`, `meta`, `link`, `noscript`, `template`, `object`, `embed` | `display: none` |
| `dialog`（`open` なし） | `display: none` |
| `dialog`（`open` あり） | `display: block` |
| `iframe` | `display: block` |
| `body`, `div`, `p`, `h1`–`h6`, `blockquote`, `pre`, `center`, `section`, `article`, `header`, `footer`, `address`, `page-break`, `ul`, `ol`, `menu` | `display: block` |
| `li` | `display: list-item` |
| `table` | `display: table` |
| `thead`, `tbody`, `tfoot` | `display: table-row-group` |
| `tr` | `display: table-row` |
| `td`, `th` | `display: table-cell` |
| `caption` | `display: table-caption`（表の上に描画） |
| `body` | `margin: 8px` |
| `hr` | `display: block; margin: 0.5em auto; border: 1px inset #808080` |
| `p`, `blockquote` | `margin: 1em 0` |
| `h1` | `font-size: 2em`、太字、`margin: 0.67em 0` |
| `h2` | `font-size: 1.5em`、太字、`margin: 0.83em 0` |
| `h3` | `font-size: 1.17em`、太字、`margin: 1em 0` |
| `h4` | 太字（1em）、`margin: 1.33em 0` |
| `h5` | `font-size: 0.83em`、太字、`margin: 1.67em 0` |
| `h6` | `font-size: 0.67em`、太字、`margin: 2.33em 0` |
| `h1`–`h6` | `page-break-after: avoid`、`page-break-inside: avoid` |
| `ul`, `ol`, `menu` | `margin: 1em 0`、`padding-left: 40px` |
| `:is(ul, ol, menu) :is(ul, ol, menu)` | `margin: 0` |
| `ul`, `menu` | `list-style-type: disc` |
| `ol` | `list-style-type: decimal` |
| `:is(ul, ol, menu) :is(ul, menu)` | `list-style-type: circle` |
| `:is(ul, ol, menu) :is(ul, ol, menu) :is(ul, menu)` | `list-style-type: square` |
| `b`, `strong` | 太字 |
| `u`, `ins` | 下線 |
| `a` | `color: blue`、下線 |
| `center` | `text-align: center` |
| `th` | 太字、`text-align: center` |
| `td`, `th` | `padding: 1px` |
| `page-break` | `page-break-after: always` |
| `code`, `kbd`, `samp`, `tt` | `font-family: monospace`、`background-color: #f0f0f0` |
| `i`, `em`, `cite`, `dfn`, `var`, `address` | `font-style: italic` |
| `pre` | `font-family: monospace` |

初期フォントサイズは 16px（12pt）です。`main`、`nav`、`aside`、`search`、`hgroup`、`dl`、`dt`、`dd`、`figure`、`figcaption`、`form`、`fieldset`、`legend` はブロックとして配置します。`dd` は左に 40px インデントし、`dl` と `figure` には既定の余白があります。`fieldset` は枠線付きで、最初の `legend` 子要素は上の枠線にまたがって配置されます（枠線は legend の文字の後ろで途切れ、残りの内容は legend の下から始まります。角丸の枠線では legend の後ろでも線は途切れません）。`details` と `summary` もブロックです。`details` の子のうち最初の `summary` 以外は、`open` 属性がなければ非表示になります（`summary` 子要素のない `details` は、既定ラベルを合成せず展開して描画します）。`summary` は左に 1em のパディングを持ち、そこに開閉マーカー（閉じているときは右向き、開いているときは下向きの矢印）が描かれます。ブラウザでは `summary` をクリックすると `open` が切り替わり `toggle` イベントが発火しますが、`summary` の中にある label やリンク、部品へのクリックはそちらが優先され、開閉しません。`label` は対応する部品を操作します。対象は `for` 属性で指定した要素（`for` 属性があれば、空でも内包した部品には切り替わりません）で、`for` が無ければ最初に内包した操作可能な要素です。`slot` は子要素をその場で描画し（Shadow DOM の投影は行いません）、`dialog` は `open` があるときだけ枠線付きのブロックとして表示されます。

## 9. レイアウトの挙動

**ブロック。** `width` は content 幅で、padding と罫線はその外側に加わります。縦方向の margin は隣り合うブロック同士で相殺されます（大きい方が採用）。親子間の margin 相殺はなく、負の margin は相殺されません。`height`、`min-*`、`max-*` は存在しない（ただし `iframe` のボックスでは `height` が効き、テーブルセルでは行の高さの最小値として効き、`img` では寸法として効く）ため、ブロックの高さは常に内容で決まります。背景や罫線を持つブロックは、1 ページに収まるなら 1 ページにまとめられます。

**インライン内容。** インライン要素が影響するのは、テキストの `color`、`font-size`、`font-weight`、`font-style`、下線、`line-height` だけです。インライン要素の margin、padding、罫線は無視されますが、`background-color` はテキストの背面に描かれます（折り返す場合は行ごとに分割されます）。グラデーションの `background-image` も同様に、色の上へ、テキストの範囲を領域として描かれます（Issue #354）。`url(...)` の背景画像はインライン要素には描かれません。空白（改行を含み、`pre` の中でも）は 1 個の空白に畳まれ、行頭の空白は捨てられます。`&nbsp;` は保持され、そこでは改行されません。インライン内容の中のブロック要素は新しい行を始めます。

**改行と禁則処理。**
- 空白の位置と、CJK 文字（CJK 漢字・かな、ハングル、CJK 互換文字・全角形、U+20000–3FFFF）の間で改行されます。
- 欧文の単語は、1 語が行幅を超える場合を除き、途中で分割されません。
- 行頭禁則文字: `、。，．・：；？！ー〜）〕］｝」』】〉》`、小書きのかな（`ゃゅょぁぃぅぇぉっャュョァィゥェォッ`）、`ゝゞ々`、および `, . : ; ? ! ) ] }`。最大 2 文字までは前の行の末尾にぶら下がり、それ以上は改行位置が前に移ります。
- 行末禁則文字: `（〔［｛「『【〈《` と `( [ {`。
- `word-break`、`overflow-wrap`、`white-space`、ハイフネーションは未対応です。

**リスト。** `ul` と `menu` の既定は `list-style-type: disc` で、2 階層目で `circle`、3 階層目以降で `square` に切り替わります。`ol` の既定は `decimal` です。`list-style`、`list-style-type`、`list-style-position`（`outside` / `inside`）、`list-style-image` に対応し継承されます。また HTML 属性の `ol[start]`、`ol[reversed]`、`ol[type]`、`ul[type]`、`li[value]`、`li[type]` にも対応します（`type` はプレゼンテーションヒントとして働き、作者 CSS で上書きされます）。`disc`・`circle`・`square` はフォントサイズに応じた幾何図形として描かれ、カウンタ形式と文字列マーカーは項目のフォントサイズ・太さ・斜体・色でテキストとして描かれます。`list-style-image` は読み込んだ画像をマーカーとして描き、読み込めない場合は `list-style-type` にフォールバックします。`outside` のマーカーは項目の content ボックスの左側に最初の行へ揃えて配置され、`inside` のマーカーは項目内容の先頭にインラインとして配置されます。空の `<li>` 項目にもマーカーが描かれ、1 行分の高さが確保されます。

**画像。** `img` はインラインで、下端がテキストのベースラインに揃います。既定のサイズは、画像（ファイル、またはデコードした `data:` URI）のピクセルサイズ × 0.75 です。CSS または属性の `width` または `height` でその辺を指定でき、もう一方は縦横比から決まります。両方を指定すると両方を使い、その寸法に引き伸ばします（`object-fit` は未対応）。長さは他の長さと同じ単位（`px`、`em`、`rem`、`pt`、`mm`、`cm`、`in`。`width` のパーセントは包含ブロックの幅が基準）です。`height` のパーセントと、正でない長さは無視されます。CSS は属性より優先されます。1 辺が 8192 ピクセルを超える、または 3300 万ピクセルを超える画像、読み込めない・不正な・非対応（SVG を含む）の画像は黙ってスキップされます（代替表示も `alt` テキストもありません）。

**フォーム部品。** `input`、`select`、`textarea`、`button` は、塗り・線・テキストだけで静的に描かれるインラインの置換要素で、下端がテキストのベースラインに揃います。操作はできず、`form` の送信も行いません。`input` の type が `text`、`search`、`password`、`email`、`url`、`tel`、`number`（および不明な type）のときはテキスト欄、`checkbox` と `radio` は 10pt × 10pt の四角または円（`checked` なら内側が塗られる）、`submit`、`reset`、`button`、`image` と `button` 要素はボタンとして描かれ、`type="hidden"` は何も描かれません。既定のサイズはフォントから決まります。テキスト欄とボタンの高さは行の高さ + 6pt で、テキスト欄の幅は `size`（既定 20）× 「0」の幅 + 8pt、ボタンの幅はラベルの幅 + 16pt です（ラベルは `value`、`submit` の既定は "Submit"、`reset` は "Reset"、`image` は `alt`、`button` 要素は子のテキスト）。`select` の幅は選択中の `option`（`selected` のもの、なければ最初）の幅 + 24pt で、右端に下向き矢印の代わりの短い横線 3 本が描かれます。`textarea` の幅は `cols`（既定 20）× 「0」の幅 + 8pt、高さは `rows`（既定 2）× 行の高さ + 6pt で、内容を `rows` 行まで表示します。`textarea` は改行でのみ行を分け、長い行は折り返さずに切り捨てられます。`password` の値は「•」で描かれます。収まらない文字は切り捨てられます。専用の描画を持たない `input` の type（`date`、`file`、`color` など）はテキスト欄として描かれます。値が空のときは `placeholder` がグレーで表示されます（`password` の placeholder も平文で表示されます）。CSS の `width` と `height` は `img` と同様に既定のサイズより優先されます。`progress` は既定で 120pt × 12pt のバーを描き、塗られる割合は `value` / `max`（`max` の既定は 1）です。`value` がないときは薄い部分バーを描きます。`meter` は既定で 120pt × 12pt のゲージを描き、`min` から `max` の間の `value` に比例して塗られます。色は、値が `low`、`high`、`optimum` のどの領域にあるかによって緑・黄・赤になります。`input type="range"` は既定で 160pt × 16pt のスライダーを枠なしで描くので、要素の背景が透けて見えます。高さ 4pt の薄いグレーのトラックを、つまみの位置まで青で塗り、直径が高さと 14pt の小さい方である、グレーの縁取りの白い円形のつまみを重ねます（高さが 4pt 未満のときは何も描かれません）。範囲は `min`（既定 0）、`max`（既定 100。`min` より小さければ `min` に引き上げ）、`step`（既定 1。`any` は丸めなし。不正な値や 0 以下は 1）で決まり、つまみの位置は `value`（既定は中点）を範囲内に収めて step に丸めた値に従います。ビューアでは、スライダーの押下やドラッグで値が設定されます。値が変わるたびに `input` イベントが、操作の終わりに開始時と異なる値になっていれば `change` イベントが発火します（つまみが動くクリックだけでも両方が発火します）。スクリプトが有効なとき、range の input は `value`（文字列。代入すると値が正規化され、イベントは発火しません）、`valueAsNumber`、`min` / `max` / `step`（属性の文字列。無ければ `""`）、`stepUp(n)` / `stepDown(n)`（`n` の既定は 1。`step="any"` の実効 step は 1）を持ち、`stepUp` / `stepDown` は値が変わると `input`、`change` の順に発火します。キーボード操作と縦向きのスライダーは未対応です。`label` は印刷出力では通常のインライン要素で、クリックで関連する部品を操作する動作はビューアの機能です。flex アイテムであるフォーム部品、`img`、`canvas` は、それ自体が flex アイテムとしてレイアウトされます。固有サイズ、`flex-basis`、flex の配分でサイズが決まり（CSS の `height` がない画像は、flex で決まった幅に合わせて高さが縦横比で変わります）、部品または画像として描かれて Control として登録されます。行方向・列方向のどちらでも同様で、子は別の内容としてレイアウトされません。

`display: block` を指定したテキストエリアは独立した行に表示されます。ビューアで `readonly` を指定するとユーザーによる編集が禁止され、スクリプトからは引き続き `value` に代入できます。

**背景画像。** `background-image` と、`background` ショートハンド中の `url(...)` は、ブロック、表、表の行（`tr`）、表のセル、iframe に画像を 1 枚描きます。これは、`background-color` が border ボックスを塗る箱と同じで、インライン要素は除きます。画像は色の上に描かれます。位置とサイズの基準は padding ボックス、クリップは border ボックスです（第 7 章）。読み込みは上の `<img>` と同じで、`data:` URI と `BaseDir` / `AllowExternalFiles` の制限を含み、URL ごとの同じキャッシュを使います。レイアウトは各 URL を 1 回だけ読むため、継続ページに繰り返される `thead` の背景をページごとに読み直すことはありません。ページの描画では、その URL を文書全体でさらにもう 1 回読みます。画像が無い、または使えないときは、色があれば色だけが残り、他は描かれません。

**線形グラデーション。** `background-image` または `background` ショートハンド中の `linear-gradient()` は、背景画像と同じ箱に、背景色の上へ描かれます。ジオメトリは CSS Images 3 に従います。グラデーション線は padding ボックスの中心を指定の角度で通り、長さは `幅 × |sin θ| + 高さ × |cos θ|` です。このため、線の両端にあたる隅は、最初と最後のストップの色になります。`to top right` のような隅指定は、50% の線が残り 2 つの隅を通るように向きが決まります。色は非プリマルチプライの RGBA で線形補間され、最初のストップより手前と最後のストップより先は端の色が続きます。ストップの長さはグラデーション線の長さで割られます。このバージョンでは、グラデーションは常に padding ボックス全体を覆い、`background-size`、`background-position`、`background-repeat` は適用されません。PDF・PNG 出力とブラウザのどれでも、ページをまたぐ箱は 1 つの連続したグラデーションを各断片でクリップして描きます。

**放射状・円錐グラデーション。** 同じ箱に描かれ、上記のストップの規則を共有します。放射状グラデーションは、padding ボックス内の指定位置を中心にし、ストップは中心からの距離（半径単位。長さは水平方向の半径で割られます）で、サイズキーワードは CSS Images 3 のとおり形を決めます。楕円では、closest-corner と farthest-corner のサイズは、closest-side と farthest-side のサイズの縦横比を保ちます。半径が 0（端に中心を置いた closest-side の形）の場合は最後のストップの色で塗られます。円錐グラデーションは、中心の周りを上から時計回りに（`from` でずらして）進み、ストップの位置は全周に対する割合です。repeating 系は、ストップの区間で位置を折り返します。色の補間は線形グラデーションと同じ（非プリマルチプライの RGBA）で、透明な色へのフェードでは途中でその透明色自身の RGB が見えます。

**表。**
- セルは左から順に配置され、`colspan` と `rowspan` で列と行を結合できます。上の行から占有された列と重なるセルは右にずれます。列数が 10000 を超える表や、レイアウトの作業量が固定の予算を超える文書（たとえば深くネストした表）は、変換がエラーになります。
- 列幅: セルの `width`（属性を含む）でその列が固定されます（content 幅 + padding + 罫線）。`%` 指定は、表に `width` がある場合、または `width` 未指定の表が縮小を迫られた場合に使われます。それ以外の列は最大内容幅になり、余りは均等に配分され、足りないときは最小内容幅に向けて縮みます。結合セルは、幅が足りない列だけを広げます。
- `width` のない表は内容に合わせた幅で、利用可能幅が上限です。`width` があり、すべての列が固定幅のときは、表幅いっぱいに比例拡大されます。
- セルの内容は結合範囲の垂直方向の中央に置かれます。行高は単一行セルの最大高で決まり、結合セルに高さが足りない場合は最後の行を伸ばします。セルの `height`（絶対長。パーセントは無視）は、そのセルが占める行の高さの最小値（border-box）として働き、内容がそれより高ければ内容が優先されます。
- 罫線はセルごとに描かれ、`border-collapse` や `border-spacing` はないため、隣り合うセルの罫線は統合されません。
- 表は、（継承された）`text-align` が `center` で、かつ包含ブロックより狭いときに中央寄せされます。`margin: auto` では中央寄せされません。

- `rowspan` でつながる行は分割しないブロックになります。最初の `thead` は既定で継続ページに繰り返され、見出しと次のブロックが同じページに収まらない場合は繰り返されません。

**改ページ。**
- テキストの行（インライン画像は行の中に含まれます）と、表の行および `rowspan` ブロックは、ページをまたいで分割されません。1 ページより高い行や `rowspan` ブロックも分割されず、はみ出した部分は描画されません。罫線や背景を持つボックス、および `page-break-inside: avoid` のボックスは、border ボックスが 1 ページの使用可能高さに収まるとき 1 ページに保たれます。それより高いボックスは、テキストの行や表の行の境界で分割されます。
- `page-break-before` / `break-before` は、ブロック、表、または iframe の前で改ページします。`always`、`page`、`left`、`right` はいずれも改ページし（`left` と `right` は左右のページを選びません）、`auto` と `avoid` は取り消します。表のセルの内側、インライン要素、表の行では無視されます。
- `page-break-after` / `break-after` は、`always`、`page`、`left`、`right` でブロック、表、または iframe の後ろに改ページします（`left` と `right` は左右のページを選びません）。`avoid` は、要素の末尾と直後の内容が 1 ページに一緒に収まるとき、それらを同じページに保ちます。収まらなければ改ページを許します。`auto` は両方を取り消します。セル内・インライン・表の行では、before と同じく無視されます。見出し `h1`–`h6` は既定で `page-break-after: avoid` と `page-break-inside: avoid` です（8 章）。1 ページに収まる見出しは、ページ末尾に孤立せず、直後の内容と一緒に次のページへ移ります。見出しに `page-break-after: auto` を指定すると、この保持は取り消されます。
- `page-break-inside` / `break-inside: avoid` は、ブロックまたは表の border ボックスが 1 ページの使用可能高さには収まるが、現在のページの残りには収まらないとき、ボックスを次のページへまとめて移します。使用可能高さより高いボックスはその場で分割されるため、空白ページになったり、際限なく送られたりはしません。`auto` は取り消します。表のセルの内側、インライン要素、表の行では無視されます。外側の avoid ボックス自身が 1 ページに収まるときは、子を含めてまとめて保たれます。外側が 1 ページより高いときは、1 ページに収まる内側の avoid ボックスだけがまとめて保たれます。
- `<page-break>` は強制改ページ専用の要素で、後ろの内容が次のページから始まります。`page-break-after: always`（8 章）を使って実現しているため、制限も同じです。閉じていない `<page-break>` の後ろの内容はパーサーによって要素の子になってしまうため、子要素を順序を保ったまま要素の直後へ移します。したがって `<p>a</p><page-break><p>b</p>` と書いても `b` は次のページになります。文書の先頭・末尾に置いた場合や連続して置いた場合も、空白ページはできません。インライン要素の中に置いた `<page-break>` は改ページしません。
- テキストも画像も含まないページは破棄されるため、空白ページは作れません。
- `widows` と `orphans` は未対応です。`page-break-after: avoid` は要素の直後での分割を避けるだけで、直後のブロック全体をまとめて伴うわけではありません。

**テキスト。** 基本の通常・太字は日本語対応フォントから自動選択するか `FontFile` / `FontFileBold` で指定します。斜体・太字斜体は基本通常と同じファミリーから自動検索し、`FontFileItalic` / `FontFileBoldItalic`（CLI: `-font-italic` / `-font-bold-italic`）で指定できます。`FontFile` 指定時は斜体を自動検索しません。ファミリー指定が一致すればそのファミリー内で選びます。斜体がなければ通常、太字斜体がなければ太字、さらに通常へフォールバックします。`-verbose` は要求された斜体・太字斜体と実際のパスを表示します。索引は `FontDirs`（空なら標準ディレクトリ）を走査し、`.ttc` は 1 フェイスで代表します。合成斜体は未対応です。

**ヘッダー・フッター。** `Options.Header` / `Options.Footer`（CLI は `-header` / `-footer`）に空でないテンプレートを指定すると、各ページに通常の基本フェイス、9pt、#444、1 行、中央揃えで描画します。改行・タブは空白に置き換え、左右余白の内側の幅に収まらない場合は末尾を `…` で切り詰めます。未知のプレースホルダはそのままです。

| プレースホルダ | 値 |
|---|---|
| `{page}` | 1 始まりのページ番号 |
| `{pages}` | 空ページ除去後の総ページ数 |
| `{title}` | HTML の `<title>` のテキスト。なければ空。Markdown 変換では最初の `<h1>` のテキスト |
| `{date}` | 変換日のローカル日付（YYYY-MM-DD） |
| `{file}` | 入力ファイルのベース名 |

`ConvertFile` / `ConvertMarkdownFile` は `Options.FileName` が空のとき入力ファイルのベース名を設定します。`Convert` / `ConvertPNG` などのメモリ入力では `Options.FileName` を指定でき、CLI の `-e` では空です。各側の余白が 24pt 未満なら本文用余白を 24pt に広げ、24pt 以上ならそのまま使います。文字はその側の余白領域全体の上下中央に置き、空の側の余白は変更しません。`-scale` / `Options.Scale` は文字サイズと位置に影響しません。

## 10. 未対応

- フォントとテキスト: `letter-spacing`、`word-spacing`、`text-indent`、`text-transform`、`white-space`、`text-shadow`、`overline`、`justify`（両端揃え）、`widows`、`orphans`。
- ボックス: `height`（`iframe`、`img`、および表セルの行高さの最小値を除く）、`min-height`、`max-height`、`overflow`、`outline`、`box-shadow`、`opacity`、空以外の `clip-path` 図形、縦書きと右から左の論理プロパティ。
- レイアウト: grid の明示配置とプロパティ表の範囲外のトラック指定、マルチカラム、`inline-block` の挙動、ビューアでの `position: sticky` / `fixed` のスクロールピン留め。Flexbox は対応しています（プロパティ表を参照）が、`order`、`align-content`、column 方向の折り返し、正確な baseline 揃えは除きます。
- 表: `border-collapse`、`border-spacing`、`cellspacing` / `cellpadding`、セルの `vertical-align`、`table-layout`、セルの `border-radius`。
- リスト: `list-style`、`list-style-type`、`ol` の `start`、独自マーカー。
- 背景: グラデーションへの `background-size` / `background-position` / `background-repeat` の適用、グラデーションのカラーヒント、背景レイヤーの複数指定、`background-attachment`、`background-clip`、`background-origin`、`background-repeat` の `space` と `round`、`background-position` の端からのオフセット形式（`right 10px bottom 20px`）、インライン要素の背景画像。
- マスク: `mask-image` の行に書いたアイコンのパターンを超えるもの。要素の内容へのマスク適用、複数層、グラデーションのマスク、`mask-mode`、`mask-origin`、`mask-clip`、`mask-composite`、輝度マスク。
- セレクタとルール: 動的擬似クラス（`:hover` などは一致しません）、未対応の擬似クラス（「4. CSS セレクタ」を参照）、擬似要素の描画（`::before` / `::after` の `content`: ルールは解釈されますが描かれません）、リモートの `@import`、`@page` のセレクタとマージンボックス（`:left`、`:right`、`:first`、`@top-center` など）、`@font-face` のフォント読み込み、アニメーション（`@keyframes` は無視されます）、`@layer` での `!important` の逆転、`revert-layer`。width・height・orientation 以外のメディア特徴は一致しません。
- その他: リモート CSS、リモートのフレーム、リモート画像、SVG、フォーム、JavaScript。

## 11. 変換オプション

### 警告

`-warn` は未対応の CSS プロパティ（`css-property`）、値（`css-value`）、at-rule（`css-at-rule`）、解釈はされるが描画されない擬似要素のルール（`css-pseudo-element`）、効果のない HTML 属性（`html-attribute`）、無視されたリモートリソース（`remote-resource`）、使用できない画像（`image-decode`）、レイアウト段階のデコード予算を使い切って検証を省略した画像（`image-decode-budget`）、不足するグリフ（`missing-glyph`）を報告します。対応 CSS の一覧は `internal/css/supported.go` で管理します。組み込みスタイルシート自体は警告を出しません。

警告は種類とキーで集計し、その順にソートして `asagao render: warning: unsupported CSS property: font-style (3 times)` の形式で標準エラーに表示します（`asagao render` コマンドでの表示。ライブラリの `Warning.String()` は先頭の `asagao render: ` を除いた同じ文字列を返します）。1 回の場合は回数を省略します。警告があっても変換は続き、成功時の終了コードは 0 です。`-warn` は `-verbose` と独立しており併用できます。`-warn-error` は今後の検討事項です。

PDF のリンク矩形は行ごとに作られます。ブロックの ID はボックスの上端、インラインの ID（と `<a name>`）は最初の表示内容を指し、`<a id="x"></a>` のような空のインライン要素は次のテキストを指します。ID を持つインライン要素が入れ子の場合は最も内側の ID だけが到達先になり、フレーム文書内の ID は到達先に使えません。`h1`〜`h6` は既定で階層付きしおりになります。PDF 文書情報は `<title>` と `author`・`description`・`keywords` の meta 要素を使い、Creator と Producer は `html2pdf-go` です。作成日時は出力しません。PDF のナビゲーションと文書情報は PNG には適用されません。

### Lint（`asagao lint`）

```
asagao lint [-format text|json] [-strict] [-config file] input...
```

`asagao lint` は、ページ・スタイルシート・SVG 画像がアサガオブラウザで正しく表示できるかを調べます。上で説明した警告の収集をそのまま使います。HTML の入力はビューアと同じパース・カスケード・レイアウトの経路（screen メディア、A4 幅、連続レイアウト）を通り、出た警告がすべて指摘（finding）になります。単一の `asagao` コマンドの一部です（`just build` で `bin/asagao`、Windows では `bin/asagao.exe` としてビルド）。lint はビルドタグの有無にかかわらず使えます。

- **入力。** ローカルファイルまたは `http`/`https` の URL を、いくつでも指定できます。種別は拡張子で決まります。`.html` / `.htm` は HTML、`.css` は CSS、`.svg` は SVG です。拡張子が無い・不明な場合は内容で判定します。SVG 文書なら SVG、`<` で始まり `html` か `doctype` を含むテキストなら HTML、それ以外は CSS です。URL は `asagao render` と同じローダー（クッキーと HTTP キャッシュ）で読み込み、ローカライズされたコピーを調べます。HTML ファイルの相対パスのスタイルシートと画像は、そのファイルのあるディレクトリを基準に解決します。
- **指摘。** 各指摘は `file`、`line`、`col`、`severity`（`error` または `warning`）、`code`、`message`、`count` を持ちます。HTML と CSS の警告は、上に挙げた警告の種類（`css-property`、`css-value`、`css-at-rule`、`html-attribute`、`remote-resource`、`image-decode`、`image-decode-budget`、`missing-glyph`）を `code` とし、常に warning で、種類とキーの順に並びます。error は `html-parse`（HTML をパースできない）、`layout`（レイアウトに失敗）、`svg-parse`（SVG ではない、または XML が壊れている）、`svg-render`（SVG をラスタライズできない）、`load`（入力を読み込めない。残りの入力は引き続き調べます）です。SVG の warning は `svg-viewbox`（ルートの `viewBox` が、正の幅・高さを持つ 4 つの数値になっていない）、`svg-script`（`<script>` は実行されない）、`svg-text`（SVG ラスタライザは `<text>` を描かない）、`svg-size`（幅・高さも有効な viewBox も無いためサイズが決まらない）です。
- **テキスト出力（既定）。** 1 件 1 行で `file[:line]: severity code message` の形式です。`count` が 2 以上なら末尾に ` (xN)` を付けます。サマリは標準エラーに出します（例: `asagao lint: 2 errors, 3 warnings`）。
- **JSON 出力。** 標準出力に `{"findings":[...],"errors":E,"warnings":W}` を出します。
- **終了コード。** error が無ければ `0`、error が 1 件でもあれば `1`、`-strict` のときは warning が 1 件でもあれば `1` です。引数エラー（入力なし、未知のフラグ、不正な `-format`）は `2` です。
- **設定ファイル。** JSON のルール設定で、指摘の code ごとにルールを無効化したり severity を変えたりでき、warning で実行を失敗させることもできます。ファイルの形式、ルール code の全一覧、使い方の例は、後の[ルール設定ファイル](#ルール設定ファイル)をご覧ください。
- **位置情報。** `line` は、復元できる場合に指摘の最初の出現箇所の行番号が入ります。SVG の指摘はその要素、`html-attribute` と画像の指摘は関係する要素、CSS の指摘はプロパティの最初の宣言（`<style>` ブロック内、インラインスタイル、または CSS 入力ではそのスタイルシート自身）を指します。場所に結び付けられない警告（リンクされたスタイルシートや UA シート由来などと、文書全体に関わる `image-decode-budget`）は `line` が 0 のまま（不明）です。`col` は常に 0（不明）です。
- **範囲外。** JavaScript は実行しません（スクリプト実行後ではなく、書かれたままのページを調べます）。SARIF 出力は未対応です。ID の重複のような構造チェックも未実装です。

#### ルール設定ファイル

ルール設定ファイルは、どの指摘を重視するかを調整する小さな JSON ファイルです。ルールを無効化したり、ルールの severity を変えたりできます（1 回の lint 実行に対して効きます）。`asagao lint` をプロジェクトに合わせて使うための仕組みで、たとえば「CI ではプロジェクトが重視するルールだけ落とす」「プロジェクトとして受け入れ済みの指摘は消す」といった使い方ができます。

```json
{
  "strict": false,
  "rules": {
    "css-property": "error",
    "svg-text": "off"
  }
}
```

**ファイルの選び方。** `-config` でファイルを指定します。

```
asagao lint -config ci-lint.json *.html
```

`-config` が無い場合は、カレントディレクトリに `.asagaolint.json` があればそれを使います。プロジェクトのルートに置くのが普通の使い方です。設定ファイルを使った場合は、標準エラーにその旨が出ます（`asagao lint: config .asagaolint.json`）。どちらも無ければ既定の severity で動きます。設定は実行全体とすべての入力に効きます。

**フィールド。**

| フィールド | 意味 |
|---|---|
| `strict` | `true` のとき、warning でも実行が失敗します（終了コード 1）。`-strict` フラグと同じ働きで、どちらか一方が有効なら有効になります。 |
| `rules` | 指摘の code（後の一覧表）から `off` / `warning` / `error` への対応表です。 |

**ルールの値がすること。**

- `off` は、その code の指摘をすべて落とします。落とした指摘は出力にも error / warning の件数にも現れません。
- `warning` と `error` は指摘の severity を置き換えます。件数、JSON 出力、終了コードはすべて置き換え後の severity に従います。そのため、ルールを `error` に格上げするのが CI で落とす方法で、既定で error のルールを `warning` や `off` に下げることも（プロジェクトが受け入れる場合に）できます。
- `rules` に書かれていない code は、既定の severity のままです。

**ルール code。** 指摘が取りうる code はすべて指定できます。

| Code | 既定 | 指摘 |
|---|---|---|
| `css-property` | warning | 未対応の CSS プロパティ |
| `css-value` | warning | CSS プロパティに対する未対応の値 |
| `css-at-rule` | warning | 未対応の at-rule |
| `html-attribute` | warning | エンジンが無視する HTML 属性 |
| `html-unclosed` | warning | 終了タグが必要なのに無い要素 |
| `html-unmatched-end-tag` | warning | 対応する開始タグの無い終了タグ |
| `html-table-structure` | warning | パーサが表の外へ移動させる内容、または行の外にあるセル |
| `html-doctype` | warning | doctype の欠如 (文書全体のみ)、html 以外の doctype 名、先頭に無い doctype |
| `remote-resource` | warning | 静的チェックでは読み込まれないリモート画像 |
| `image-decode` | warning | デコードできない、または使えない画像 |
| `image-decode-budget` | warning | 画像デコードの総量予算を超過した |
| `missing-glyph` | warning | フォントにグリフが無い |
| `html-parse` | error | HTML をパースできない |
| `layout` | error | レイアウトに失敗した（例: リンクされたスタイルシートを読めない） |
| `load` | error | 入力を読み込めない |
| `svg-parse` | error | SVG 文書ではない、または XML が壊れている |
| `svg-render` | error | SVG をラスタライズできない |
| `svg-viewbox` | warning | ルートの `viewBox` が、正の幅・高さを持つ 4 つの数値になっていない |
| `svg-script` | warning | SVG 内の `<script>` 要素は実行されない |
| `svg-text` | warning | `<text>` 要素は SVG ラスタライザに描かれない |
| `svg-size` | warning | 幅・高さも有効な viewBox も無いためサイズが決まらない |

**書き間違いは黙って通さずエラーにします。** 読めない・パースできない設定ファイル、未知のフィールド、未知のルール code、未知の severity は、使い方の誤り（終了コード 2）で、メッセージにはファイル名と問題点が出ます。これは意図的な仕様です。ルール名の typo で、設定したかった検査が黙って無効になることがあってはいけません。

**例。**

アサガオが未対応の CSS プロパティを使ったら CI を落とし、それ以外は warning のままにする:

```json
{"rules": {"css-property": "error"}}
```

受け入れ済みの指摘を 1 つ消す（ここでは、テキストが描かれないことが分かっている SVG）:

```json
{"rules": {"svg-text": "off"}}
```

レポートをきれいに保ちたいプロジェクト向けに、すべての warning で失敗させる:

```json
{"strict": true}
```

### 要素の抽出（`asagao query`）

```
asagao query [flags] selector [input]
asagao query [flags] -i input selector
```

`asagao query "#id" -i a.html -o a.json` は、CSS セレクタに一致する要素を JSON で出力します。ページのレイアウトをデバッグするための機能です。ページの読み込みは `asagao render` とまったく同じ（ローカルファイルまたは `http`/`https` URL、クッキーと HTTP キャッシュを含む）で、JavaScript を実行して落ち着いてから（`-nojs` または `-js=false` で無効化。JavaScript には `asagao_js` ビルドタグが必要）レイアウトも行うため、結果は表示される状態のページを反映します。セレクタは `querySelector` と同じ文法（タグ、`.class`、`#id`、属性セレクタ、コンビネータ、`:first-child` など、`:not()`、カンマ区切りのリスト）で、対応していない・不正なセレクタは引数エラーになります。

- **出力。** `{"selector":..., "input":..., "count":N, "matches":[...]}` を標準出力、または `-o` のファイルへ。各 match は `index`、`tag`、`id`、`class`、`attributes`（全属性）、`text`（子孫テキスト。空白は圧縮し 500 文字で切り捨て）、`html`（outer HTML。4000 文字で切り捨て、その際は `htmlTruncated` が付く）、`line`（開始タグの元の行番号。スクリプトが作った要素は 0）、`path`（要素パス。例: `/html/body/div[1]/p[2]`）を持ちます。JSON は HTML をエスケープせずに書くため `html` 項目がタグとして読め、空の `id`、`class`、`attributes` は `""` や `{}` として出さず省略されます。
- **box。** `box` はレイアウトがその要素に与えた矩形で、その要素または子孫に辿れる描画アイテムの和集合です。`{"page":0, "x":..., "y":..., "width":..., "height":...}`（単位はポイント）。レイアウトがアイテムを生まなかった要素（`display:none` など）では項目ごと省略されます。テキストアイテムの幅は文字列の送り幅なので、テキストだけで決まる box は近似です。
- **形式。** `-format` で出力形式を選べます: `json`（既定。上記）、`csv`、`tsv`、`html`。それ以外の値は引数エラーです。`csv` と `tsv` はヘッダ行と一致 1 件につき 1 行を、平らな列 `index`、`tag`、`id`、`class`、`attributes`（全属性をキー順に `key=value; key=value` とつないだもの）、`text`、`html`、`line`、`path`、`box_page`、`box_x`、`box_y`、`box_width`、`box_height`（box が無い要素では空欄）で出力し、区切り文字・引用符・改行を含む値はクォートされます。`html` はセレクタ・入力・件数を表示し、同じ列を表にした、単独で完結する HTML 文書を出力します（すべての値は HTML エスケープされるため、一致した要素の outer HTML はテキストとして表示されます）。一致がなければ `csv` と `tsv` はヘッダ行のみ、`html` は空の表を出力します。
- **フラグ。** `-i` 入力（位置引数の代わり）、`-o` 出力（`-` は標準出力）、`-format`（上記）、`-js` / `-nojs`、`-timeout` と `-settle`（`asagao render` と同じ落ち着き判定）。
- **終了コード。** セレクタが 1 件以上に一致すれば `0`、一致がなければ `1`（選んだ形式でレポートは出力されます）、引数エラー（入力なし、不正なセレクタ、読めない入力、不正な `-format`）は `2`。

### スクリプト: フォーム部品

`asagao_js` ビルドタグ付きでは、テキスト入力とテキストエリアの現在値を `value` で、HTML 上の初期値を `defaultValue` で読み書きできます。チェックボックスとラジオボタンの `checked`、option の `selected`、select の `value` は部品の現在の状態を返します。一致する option がない値を select に設定すると、選択が解除されます。

要素の属性とプロパティでインラインハンドラー `onclick`、`oninput`、`onchange`、`onsubmit` を指定できます。ビューアでテキストを編集すると `input`、チェックボックス・ラジオボタン・select の状態を変更すると `input` と `change` が発生します。フォーム送信には submit ハンドラー実行後の状態を使います。

`innerText` は DOM のテキストを読み書きします。スクロールメソッドは互換用のスタブで、`elementFromPoint` は `null` を返します。

GUI ブラウザの `navigator.clipboard.writeText()` と `readText()` は OS のクリップボードにプレーンテキストを読み書きします。HTTPS、ループバックの HTTP、ローカルファイルで、ページ上での直接のクリックまたはキー入力が必要です。読み取りは、さらに毎回ブラウザのツールバーで許可が必要です。ヘッドレス実行では読み書きできません。

### スクリプト: Canvas 2D

`asagao_js` ビルドタグ付きでは、`<canvas>` と Canvas 2D API は次のように動作します（段階 1・2）。スクリプトが無効（タグなし、または `-nojs`）のときの canvas は空白の領域です。

- **領域。** canvas は `img` と同じ置換要素です。サイズは `width` と `height` 属性（ピクセル）で決まり（既定は 300 × 150。属性がない、負数、整数でない値は既定値に戻ります）、CSS の `width` / `height` は `img` と同じく属性より優先されます（片方だけ指定したときはビットマップの縦横比を保ちます）。幅または高さが 0 の canvas は領域を持ちません。`display: block` と `float` も使えます。
- **出力。** スクリプトはビットマップへ描きます。スクリプトのジョブが終わるたびに、ビットマップは要素の内部属性へ PNG の `data:` URI として保存され、画像としてレイアウトされます。そのためビューア、PNG、SVG、PDF のすべての出力に表示され、再レイアウト（ウィンドウのリサイズなど）でも絵は消えません。この属性は `innerHTML` には現れません。何も描いていない canvas は透明です。
- **要素。** `width` と `height` は属性を反映します。どちらかを代入した（同じ値でも）とき、または属性を変更したときは、ビットマップがクリアされ、コンテキストの状態も初期化されます。`getContext("2d")` は毎回同じコンテキストオブジェクトを返し、ほかの種別（`"webgl"` など）は `null` を返します。`toDataURL()` は要求された種別にかかわらず常に PNG を返し、幅または高さが 0 の canvas では `data:,` を返します。`toBlob(callback, type, quality)` は、セッションのタスクキュー経由で、PNG の `Blob` をコールバックに渡します（こちらも種別にかかわらず PNG で、幅または高さが 0 の canvas では `null`）。コールバックが実行されるまでページは処理中として扱われます。ビットマップは呼び出し時点のものです。
- **状態。** `fillStyle`、`strokeStyle`（CSS の色文字列、`CanvasGradient`、`CanvasPattern`。不正な色は無視され、`currentColor` は黒）、`lineWidth`、`lineCap`、`lineJoin`、`miterLimit`、`setLineDash` / `getLineDash` / `lineDashOffset`、`imageSmoothingEnabled` / `imageSmoothingQuality`（`"low"`・`"medium"`・`"high"`）、`globalAlpha`、`font`、`textAlign`、`textBaseline`、`globalCompositeOperation`、`shadowColor`、`shadowBlur`、`shadowOffsetX`、`shadowOffsetY`、`save` / `restore`（クリップも戻る）、`reset`。不正な値はブラウザと同じく無視されます。
- **変換。** `translate`、`scale`、`rotate`、`transform`、`setTransform`（6 つの数値、または `DOMMatrix` などの行列オブジェクト）、`resetTransform`、`getTransform()`（`DOMMatrix` のコピーを返します）。`DOMMatrix` は `new DOMMatrix([init])`（引数なし、6/16 要素配列、transform 文字列、初期化オブジェクト）、`a`〜`f` と `m11`〜`m44`、`is2D`、`isIdentity`、`translate` / `scale` / `rotate` / `skewX` / `skewY` / `multiply` / `inverse` / `transformPoint`（および `*Self` 版）、`toFloat64Array` / `toFloat32Array` / `toString`、静的メソッド `fromMatrix` / `fromFloat64Array` / `fromFloat32Array` を備えます。
- **描画。** `fillRect`、`strokeRect`、`clearRect`。パスは `beginPath`、`moveTo`、`lineTo`、`quadraticCurveTo`、`bezierCurveTo`、`arc`、`arcTo`、`ellipse`、`rect`、`roundRect`、`closePath`、`fill`、`stroke`、`clip`、`isPointInPath`、`isPointInStroke`。`roundRect(x, y, w, h, radii)` の `radii` は、数値、`{x, y}` の点、またはそれらを 1〜4 個並べた配列です（負の半径や個数の誤りは `RangeError`。収まらない半径は縮小されます）。`fill`、`clip`、`isPointInPath` は `"nonzero"` と `"evenodd"` の両方に対応します。線の太さと破線長さには変換の平均拡大率を使うため、縦横で拡大率が違っても線が一方向だけ太くなることはありません。
- **グラデーションとパターン。** `createLinearGradient`、`createRadialGradient`（2 つの円。円錐は両端の外側にも延長されます）、`createConicGradient` は `addColorStop(offset, color)` を持つ `CanvasGradient` を返します（offset が 0〜1 の範囲外なら `IndexSizeError`、解釈できない色なら `SyntaxError`）。色の補間は乗算済み RGBA で行います。グラデーションの座標は、塗る時点のユーザー空間のものです。色の停止点がないグラデーションは何も描きません。`createPattern(image, repetition)` の元は `img`、`<canvas>`、`OffscreenCanvas`、`ImageBitmap`、`repetition` は `"repeat"`、`"repeat-x"`、`"repeat-y"`、`"no-repeat"` です（ほかの値は `TypeError`、画像が `null` なら `null` を返します）。パターンは元画像のスナップショットで、ビットマップ 1 ピクセルがユーザー空間の 1 単位にあたり、最近傍で標本化します。`CanvasPattern.setTransform([matrix])` で変換を設定できます。グラデーションとパターンは `fillRect`、`strokeRect`、`fill`、`stroke`、`fillText`、`strokeText` で使えます。
- **影。** `shadowColor`、`shadowBlur`、`shadowOffsetX`、`shadowOffsetY` は、塗り・線・テキスト・`drawImage` のすべてに効きます。図形のシルエットをぼかし（3 回のボックスブラーで sigma = `shadowBlur` / 2 のガウス分布を近似）、オフセット分（canvas のピクセル単位で、整数ピクセルに丸め、変換の影響を受けない）だけずらして影の色で描いてから、本体を描きます。`clearRect` は影を落としません。
- **合成。** `globalCompositeOperation` は `source-over`（既定）、`source-in`、`source-out`、`source-atop`、`destination-over`、`destination-in`、`destination-out`、`destination-atop`、`copy`、`xor`、`lighter`、分離可能なブレンドモードの `multiply`、`screen`、`overlay`、`darken`、`lighten`、`color-dodge`、`color-burn`、`hard-light`、`soft-light`、`difference`、`exclusion`、および分離不可能なブレンドモードの `hue`、`saturation`、`color`、`luminosity` に対応します。ブラウザと同じく、`source-in`、`source-out`、`destination-in`、`destination-atop`、`copy` は描いた図形の外側（クリップの内側）も消します。不明な値は無視され、前の値が保たれます。`clearRect` は合成モードを無視します。
- **クリッピング。** `clip()`、`clip(fillRule)`、`clip(path)`、`clip(path, fillRule)` は、クリップ領域とパスの共通部分を取ります（アンチエイリアスつき、`"nonzero"` と `"evenodd"` に対応）。空のパスはすべてを切り落とします。クリップは `putImageData` を除くすべての描画メソッドに効き、`restore` で戻り、`reset` で解除されます。
- **Path2D。** `new Path2D()`、`new Path2D(path)`（コピー）、`new Path2D(svgPathData)`。コマンドは `M L H V C S Q T A Z`（絶対・相対とも）で、ブラウザと同じく構文エラーでは例外を投げず、エラー直前までのコマンドを残して以降を捨てます。メソッドは `moveTo`、`lineTo`、`quadraticCurveTo`、`bezierCurveTo`、`arc`、`arcTo`、`ellipse`、`rect`、`roundRect`、`closePath`、`addPath(path, transform)`（`transform` は `{a, b, c, d, e, f}` などの行列オブジェクトや `DOMMatrix`）。パスはユーザー空間の座標を保持し、描く時点の変換で配置されます。`fill(path)`、`stroke(path)`、`clip(path)`、`isPointInPath(path, x, y)`、`isPointInStroke(path, x, y)` が受け付けます。`isPointInPath([path,] x, y [, fillRule])` と `isPointInStroke([path,] x, y)` は canvas のピクセル座標で点を判定します（点には変換が掛かりません）。
- **テキスト。** `fillText`、`strokeText`（`maxWidth` 対応）、`measureText`。テキストにはページと同じフォントを使います。`font` は `[style] [weight] size family[, family...]` の形で、サイズは `px`、`pt`、`em`、`rem` を受け付けます（解釈できない値は無視され、既定は `10px sans-serif`）。`textAlign` は `start` / `left`、`center`、`right` / `end`（左から右の文字方向のみ）、`textBaseline` は `alphabetic`（既定）、`top`、`hanging`、`middle`、`ideographic`、`bottom` に対応し、フォントのアセントとディセントから位置を決めます。`measureText` のバウンディングボックスの値はグリフではなくフォントの箱から求めます。カラー絵文字はカラーでは描かれません。
- **画像。** `drawImage` は引数 3・5・9 個の形式に対応し、元は `img` 要素（`new Image()` を含む）、`<canvas>`、`OffscreenCanvas`、`ImageBitmap` です。`img` は呼び出し時点の `src` から読みます。`data:` URI か、ページのフォルダー内のローカルファイルが対象です（フォルダーの外へ出るパスとリモート URL は読み込まれず、何も描かれません）。画像をバックグラウンドで読み込むことはないので `onload` は発火しません。`src` を設定したらすぐに描いてください。標本化は `imageSmoothingEnabled` に従います（`false` で最近傍、`"low"` / `"medium"` で双線形、`"high"` で双三次補間）。
- **ピクセル。** `createImageData`、`getImageData`、`putImageData`（dirty 矩形の有無どちらも）、`ImageData`（`new ImageData(w, h)` または `new ImageData(data, w[, h])`。`width`、`height`、`data`、`colorSpace` を持つ）。
- **上限。** ビットマップは 16,777,216 ピクセルまでです。それより大きい canvas は空のビットマップになり、描画は何も行われません。
- **OffscreenCanvas と ImageBitmap。** `new OffscreenCanvas(width, height)` は `width` と `height`（どちらかを代入するとビットマップとコンテキストの状態がクリアされる）、`getContext("2d")`（毎回同じコンテキストを返し、`canvas` は `OffscreenCanvas` 自身。ほかの種別は `null`）、PNG の `Blob` の `Promise` を返す `convertToBlob()`（幅または高さが 0 なら `InvalidStateError` で reject）、およびビットマップを新しい `ImageBitmap` へ移して `OffscreenCanvas` を透明にクリアする `transferToImageBitmap()` を持ちます。`createImageBitmap(source[, sx, sy, sw, sh])` は `img`・`<canvas>`・`OffscreenCanvas`・`ImageData`・`ImageBitmap` から `Promise<ImageBitmap>` を返します。`ImageBitmap` は `width`・`height`・`close()` を持ちます。`OffscreenCanvas` はレイアウトされません。
- **上限。** ビットマップの切り出しは 16,777,216 ピクセルまでです。空または上限を超える切り出しは `RangeError` で reject されます。破線の配列が 65,536 要素を超えると `RangeError` を投げます。破線の展開が 65,536 ステップに達した場合、ストロークの描画とヒット判定は行われません。
- **未実装。** WebGL と WebGPU は使えません。

### スクリプト: イベント

`Event`、`CustomEvent`（`detail` 付き）、`UIEvent`、`MouseEvent`（`clientX` / `clientY`、`screenX` / `screenY`、`button`、`buttons`、修飾キー、`detail`）、`KeyboardEvent`（`key`、`code`、`keyCode` / `which`、`repeat`、修飾キー）、`FocusEvent`（`relatedTarget`）、`InputEvent`（`data`、`inputType`）のコンストラクタが実装されており、`instanceof` と位相定数（`NONE`、`CAPTURING_PHASE`、`AT_TARGET`、`BUBBLING_PHASE`）が動作します。`PointerEvent`、`TouchEvent`、`WheelEvent` は未実装です。

`addEventListener` の第3引数には真偽値、または `capture` と `once` を持つオプションオブジェクトを指定できます。配送はキャプチャ→ターゲット→バブルの順に進み、`eventPhase` と `currentTarget` が設定され、`stopPropagation()`、`stopImmediatePropagation()`、`preventDefault()` がブラウザと同様に動作します。`element.dispatchEvent(event)`（`document` と `window` でも可）は、イベントがキャンセルされた場合に `false` を返し、`Event` でない引数や配送中のイベントに対しては `TypeError` を投げます。インラインハンドラー（`onclick`、`oninput`、`onchange`、`onsubmit` の属性とプロパティ）はバブルフェーズで、同じノードの `addEventListener` リスナーの後に実行されます。ハンドラーは `event` を受け取り、`this` は現在の要素を指し、`false` を返すと既定の動作を取り消し、プロパティへの代入は属性より優先されます。

`element.click()` は、無効化された部品では何もせず、`label` ではラベル対象の部品へ転送し、チェックボックスやラジオボタンでは（クリックがキャンセルされなければ）チェック状態を反転させてから `input` と `change` を発火します。`element.focus()` と `element.blur()` はスクリプト側のフォーカスを移動します。旧要素には `blur` と `focusout`、新要素には `focus` と `focusin` が発火し、それぞれ `relatedTarget` に相手の要素が入ります。`document.activeElement` はフォーカス中の要素（何もフォーカスされていない場合や、フォーカス中の要素がツリーから外れた場合は `body`）で、`document.hasFocus()` は要素がフォーカスされているかどうかを返します。

ビューアでは、任意の要素上でポインタを押して離すと `mousedown`、`mouseup` が配送され、押した要素と離した要素が同じ場合は `click` も配送されます（`clientX` / `clientY` はページ座標）。フォーカスは `mousedown` のときに最も近いフォーカス可能な祖先へ移動しますが、リスナーがキャンセルした場合は移動しません。独自のクリック処理を持つ要素（リンク、フォーム部品、`label`、`summary`、`select`、range スライダー、テキストエディタ）は従来どおりの専用動作を保ちます。キーはフォーカス中の要素へ `keydown` / `keyup` として `key`、`code`、修飾キーの状態とともに配送されます。テキストエディタ（ページ内の部品やアドレスバー）がフォーカス中は、キーはテキスト編集に使われ転送されません。ページ内のテキスト部品がエディタのフォーカスを得たり失ったりすると `focus` / `blur` が発火し、フォーカス中に値が編集されていた場合はフォーカスを失うときに `change` も発火します。ブラウザ側のショートカット（Alt+矢印、Ctrl/Cmd+R、F5、Esc）はビューアが処理し、ページへは転送されません。

### スクリプト: WebSocket（任意のビルドタグ）

スクリプトエンジン（`asagao_js`）は `WebSocket` API の中核（テキスト・`Blob`・`ArrayBuffer`・型付き配列の `send`、`close`、`binaryType`、`onopen` / `onmessage` / `onerror` / `onclose`、`addEventListener`）も備えますが、`asagao_websocket` タグを加えたビルド（`just build` と両方のリリースバイナリに含まれます）でのみ有効です。このタグがなければ `WebSocket` は定義されません。受け付けるのは `ws:` と `wss:` の URL だけで、`https:` 文書からの平文 `ws:` 接続は拒否し、自動再接続はせず、圧縮拡張には対応しません。

### スクリプト: `window.asagao`（アサガオ拡張・内部ページ限定）

`window.asagao` はアサガオ独自の拡張APIで、Web標準ではありません。ブラウザ内部のブックマーク管理ページ（`asagao:bookmarks`、≡メニューの「ブックマーク」から開く）**でのみ**定義され、通常のWebページでは `window.asagao` は `undefined` です。そのため、任意のサイトがユーザーのブックマークを読んだり書き換えたりすることはできません。現在ある名前空間は bookmarks だけで、`window.asagao.bookmarks.list()` は `[{title, url, addedAt}, …]` で解決する Promise を返し、`add({title, url})`、`update(url, {title, url})`（タイトルとURLの変更。`url` を渡すとリンク先も書き換えます）、`remove(url)`、`contains(url)` もすべて Promise を返します。管理ページではこの API に加えて、フォームから新規ブックマークの追加と、タイトル・URLの編集ができます。ブックマークはクッキーと同じフォルダの `bookmarks.json` に保存され、アドレスバー右端の ☆/★ ボタンでも表示中ページの追加・削除ができます。

### ライブラリ（`html2pdf.Options`）

| フィールド | 型 | 意味 |
|---|---|---|
| `NoRepeatThead` | bool | true で表の `thead` の繰り返しを止めます。既定の false では繰り返します。 |
| `PageSize` | string | 「ページボックス（`@page`）」の表にある名前付きサイズ。大文字小文字は区別しません。空は未指定で、`@page` の `size` があればそれを、無ければ A4 を使います。空でなければ `@page` より優先します。それ以外の名前はエラーです。 |
| `PageWidth`, `PageHeight` | float64（pt） | 任意のサイズ。両方が 0 より大きいときはそのまま使われ、`PageSize`、`Landscape`、`@page` の `size` は無視されます。片方だけ指定したときは、もう片方を名前付きサイズ（`PageSize`、無ければ `@page`、それも無ければ A4）から取ります。 |
| `Landscape` | bool | 幅と高さを一度入れ替えます。`true` は `@page` の向きキーワードより優先します。`false` でも、`PageSize` が空なら `@page` の `landscape` は有効です。`PageWidth` と `PageHeight` を両方指定したときは無視されます。 |
| `BaseDir` | string | 相対パス（画像・スタイルシート・フレーム文書）を解決する基準ディレクトリ。`AllowExternalFiles` を指定しない限り、これらのファイルはこのディレクトリの内側になければなりません。 |
| `Title`, `Author`, `Subject` | string | 空でなければ対応する HTML メタデータを上書きします。 |
| `NoBookmarks` | bool | 見出しのしおりを無効化します。既定は false。 |
| `AllowExternalFiles` | bool | 文書が `BaseDir` の外のファイルを、絶対パスや `..` で参照することを許可します。既定は false で、画像・スタイルシート・フレーム文書は `BaseDir` の内側からしか読めません（`..` やシンボリックリンクで外へ出ることはできません。絶対パスは `BaseDir` の内側を指す場合のみ使えます）。`//` や `\\` で始まるパス（ネットワークパス）は、どちらのモードでも拒否されます。信頼できる文書でのみ有効にしてください。 |
| `FontDirs` | []string | フォントを探すディレクトリ（深さ 4 階層まで、`.ttf`、`.ttc`、`.otf`）。指定したディレクトリだけを探し、空なら標準のシステムフォントディレクトリ。ライブラリは環境変数も設定ファイルも読みません。使えるフォントが見つからないとエラーを返します。`font-family` の名前検索の対象にもなります。 |
| `OnFontUse` | func(FontUse) | 変換中に解決されたフォントのフェイスごとに、重複を除いて 1 回呼ばれます。`FontUse` は `Family`（一致した `font-family` の名前。照合用に正規化され小文字になります。既定のフェイスなら空）、`Bold`（太字が要求されたことを表します。太字フェイスが無い場合、`Path` は通常体のファイルで、`Bold` は true のままです）、`Italic`（斜体が要求されたこと）、`Path`（フォントファイル）を持ちます。nil ならコールバックなし。 |
| `FontFile` | string | 自動選択の代わりに通常フェイスとして使うフォントファイルのパス。読み込めない・解析できない場合、`Convert` はエラーを返します。空なら自動選択。 |
| `FontFileBold` | string | 太字フェイスのファイルパス。`FontFile` だけを指定した場合、太字は通常フェイスで代用されます。読み込めないファイルはエラーです。 |
| `FontFileItalic`, `FontFileBoldItalic` | string | 斜体・太字斜体のパス。未指定時は上記の自動検索と立体フォールバックを使います。不正なパスはエラーです。 |
| `Scale` | float64 | 内容を縮小（1 未満）・拡大（1 超）します。0 以下は 1.0 として扱い、NaN と無限大はエラー。 |
| `Margin` | float64（pt） | 個別指定の無い辺のページ余白。0 は未指定で、文書が `@page` の余白を書いていればそれを、無ければページ余白なしです（`body` 自身の 8px の margin は残ります）。 |
| `MarginTop`, `MarginRight`, `MarginBottom`, `MarginLeft` | float64（pt） | その辺の `Margin` と `@page` を上書きします。0 は未指定なので、その辺を 0 にはしません。 |
| `Header`, `Footer` | string | ヘッダー・フッターのテンプレート。空なら描画しません。 |
| `FileName` | string | `{file}` に使う入力ファイル名。 |
| `MarkdownCSS` | string | `DefaultMarkdownCSS` の後ろに追加される CSS。`ConvertMarkdown` と `ConvertMarkdownFile` だけが使います。[markdown-ja.md](markdown-ja.md) を参照。 |

`Options.OnWarning` を設定すると、変換後（エラー時も）呼び出し元の goroutine で集計済み `Warning`（`Kind`、`Key`、`Message`、`Count`）を受け取れます。`Warning.String()` で整形でき、コールバックが nil なら収集しません。PNG と Markdown の変換にも適用されます。

関数: `Convert(src []byte, w io.Writer, opts *Options) error` と `ConvertFile(htmlPath, pdfPath string, opts *Options) error`（`opts` は nil 可。`ConvertFile` は変換が成功したときだけファイルを書き出します）。

### CLI

```
asagao render [flags] [input.html ... | -]
asagao render [flags] -e '<html>'
asagao render [flags] [input.md ... | -]
asagao render [flags] [https://... ]
```

`asagao render` のページ分割変換（PDF 出力、または `-paged` 付きの PNG/SVG）では以下のフラグが使えます。入力の種別は拡張子で決まります（Markdown は `.md` / `.markdown`、それ以外は HTML）。入力には `http`/`https` URL も使えます（下記の「URL 入力」を参照）。

| フラグ | 既定値 | 意味 |
|---|---|---|
| `-e` | なし | 直接指定する HTML。標準入力や入力ファイルとは同時に指定できません。 |
| `-o` | 入力名の拡張子を `.pdf` にしたもの（標準入力と `-e` は `output.pdf`、URL は最後のパス要素に `.pdf` を付けたもの、無ければ `index.pdf`） | 出力パス、既存ディレクトリ、または標準出力を表す `-`。 |
| `-page-size` | `A4` | 「ページボックス（`@page`）」の表にある名前付きサイズ。`A3`、`A4`、`A5`、`A6`、`B4`、`B5`、`B6`（JIS）、`Letter`、`Legal`、`Tabloid`、`Executive`。既定値は明示した指定ではありません。フラグを省略すると `@page` の `size` が使え、`-page-size A4` を含むフラグの指定は `@page` より優先します。 |
| `-repeat-thead` | `true` | 継続ページに表の見出しを繰り返します。`false` で無効にします。 |
| `-page-width` | `0` | ページ幅（mm、`Options.PageWidth`）。`-page-size` と `@page` の幅を上書きします。`0` なら名前付きサイズのままです。正の値のみ指定できます。 |
| `-page-height` | `0` | ページ高さ（mm、`Options.PageHeight`）。`-page-size` と `@page` の高さを上書きします。`0` なら名前付きサイズのままです。正の値のみ指定できます。 |
| `-landscape` | オフ | 横向き。 |
| `-bookmarks` | `true` | 見出しのしおりを出力します。 |
| `-title`, `-author`, `-subject` | 空 | 文書メタデータを上書きします。 |
| `-scale` | `1.0` | 内容の拡大縮小率。 |
| `-margin` | `0` | 個別指定の無い辺のページ余白（pt）。0 は未指定なので、`@page` の余白は適用されます。`-margin 0` はフラグを省略したときと同じです。 |
| `-margin-top`, `-margin-right`, `-margin-bottom`, `-margin-left` | `0` | 辺ごとのページ余白（pt）。0 でない値は、その辺の `-margin` と `@page` を上書きします。0 は `-margin` または `@page` のままです。 |
| `-header` | 空 | ヘッダーのテンプレート（`Options.Header`）。 |
| `-footer` | 空 | フッターのテンプレート（`Options.Footer`）。 |
| `-font` | 自動検出 | 通常フェイスのフォントファイル（`Options.FontFile`）。 |
| `-font-bold` | 通常フォント | 太字フェイスのフォントファイル（`Options.FontFileBold`）。 |
| `-font-italic` | 自動検出 | 斜体フェイス（`Options.FontFileItalic`）。 |
| `-font-bold-italic` | 自動検出 | 太字斜体フェイス（`Options.FontFileBoldItalic`）。 |
| `-font-dirs` | なし | 先に探すフォントディレクトリのカンマ区切り一覧。ほかのフォントディレクトリの前に追加されます（下記参照）。 |
| `-allow-external-files` | オフ | 文書が自身のフォルダの外のファイルを読むことを許可します（`Options.AllowExternalFiles`）。信頼できる文書専用です。 |
| `-format` | 自動 | 出力形式: `pdf`、`png` または `svg`。このフラグを省略すると、`-o` の名前が `.png` で終わる場合は PNG、`.svg` で終わる場合は SVG、それ以外は PDF になります。`png` と `svg` ではページごとに画像を書き出し（SVG の文字は `<text>` 要素になります）、複数ページの場合は `.png` / `.svg` の前に `-1`、`-2`、... が付きます。 |
| `-png-scale` | 2 | `-format png` のラスタライズ倍率。72dpi のポイントに対する倍率です（2 = 144dpi）。 |
| `-warn` | オフ | 未対応または無視された項目を標準エラーに表示します。 |
| `-verbose` | オフ | 検索したフォントディレクトリと使われたフォントを標準エラーに表示します。 |

`-e` は HTML 入力のみで使えます。Markdown 入力ではスタイルシートを追加する `-css` も使えます。どちらの入力でも、入力 `-`、または入力ファイルの指定がなく標準入力がパイプやリダイレクトされたファイルの場合に標準入力を読みます。`-e`、標準入力、入力ファイルは同時に指定できません。`-e` またはファイル指定時はパイプを無視します。`-o -` は標準出力に書き出し、ログとエラーは標準エラーに出ます。1 ページの PNG と SVG は標準出力に書けますが、複数ページの場合はエラーです。複数ファイルの変換は失敗を標準エラーに報告して残りを続行し、失敗があれば非ゼロで終了します。PNG と SVG の出力では、ある入力のページファイルが別の入力の出力や入力ファイル自体を上書きしうる場合、変換を始める前にエラーで終了します。複数入力時の `-o` は既存ディレクトリに限ります。既存ディレクトリは単一入力、標準入力、`-e` にも使えます。

`asagao render` はフォントディレクトリを集め、次の順で `Options.FontDirs` に渡します。`-font-dirs`、環境変数 `HTML2PDF_FONT_DIRS`（OS のパスリスト形式。Unix は `:`、Windows は `;` 区切り）、OS のフォントディレクトリの順です。先に集めたものが優先され、重複したディレクトリは最初の位置だけが残ります。`-font-dirs` は標準のディレクトリを置き換えるのではなく、先に探すディレクトリを追加します。`-verbose` を付けると、変換前に各ディレクトリを `font dir [flag|env|os]: <path>` の形で、変換後に解決された各フォントを `font: <family or (default)> (bold) -> <path>` の形で表示します。

`asagao render` は `BaseDir` に入力ファイルのあるディレクトリを、標準入力と `-e` にはカレントディレクトリを設定します。`PageWidth`、`PageHeight` には `-page-width`、`-page-height` の値をミリメートルからポイントに換算して設定します。フラグは入力ファイルの前後どちらにも置けます。

**URL 入力。** `http`/`https` URL は、PDF 出力でも `-paged` 付きの PNG/SVG でも、ファイル入力と同じ場所に指定できます。`asagao render -format pdf https://example.com/page.html` と `asagao render -o out.pdf https://example.com/page.html` のどちらも動作します。ページはヘッドレス描画と同じローダー（永続 Cookie と HTTP キャッシュを含む）で取得され、リダイレクトを追い、ページとサブリソースを先に一時ファイルへローカライズするため、相対パスのスタイルシートや画像はヘッドレス描画とまったく同じように解決されます。取得できなかったサブリソースは標準エラーに `RESOURCE FAILED <url>` と報告され、欠けたものとして描画されます。変換自体はページ分割変換なので、JavaScript は実行されません。パスの末尾が `.md` / `.markdown` の URL、または `text/markdown` で配信される URL は、ローダーが Markdown から HTML へ変換（既定の Markdown スタイルシート付き）してから HTML として変換します。Markdown 専用の `-css` フラグは URL 入力には適用されず、ローカルの Markdown ファイルと URL を 1 コマンドに混ぜることはできません。HTML 文書を返さない URL（単体の画像など）は、ページ分割変換ではエラーになります。複数の URL や、URL とローカル HTML ファイルの混在は、ファイルの場合と同じバッチ規則に従います。
