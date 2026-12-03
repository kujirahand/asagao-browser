# アーキテクチャ

[English version](architecture.md)

html2pdf-go は、HTML+CSS を純粋な Go だけで PDF に変換するエンジンです。以下のパイプラインは実装済みで、対応範囲と制限事項は後述のとおりです。

## パイプライン

```
HTML
  │
  ▼
dom      HTML をパースして文書ツリーを構築
  │
  ▼
css      スタイルシートを適用（セレクタマッチ → カスケード → 計算済みスタイル）
  │
  ▼
layout   ボックスツリー生成 → ブロック/テーブルレイアウト → ページ分割
  │
  ▼
render   レイアウト済みページを描画命令に変換
  │
  ▼
pdf      PDF オブジェクト・コンテンツストリームを書き出し
  │
  ▼
PDF
```

`text` パッケージは、フォントの計測と折り返しのために `layout` と `render` から利用されます。

スタイルを計算するとき、名前のない `@page` 規則の `size` と `margin` をページボックスとして残します。明示した `Options` と CLI の値が優先します。どちらも無ければページは A4、ページ余白は 0 です。

レイアウト後、空ページ除去後の総数を使ってヘッダー・フッターを各ページに追加し、PDF と PNG の描画で共有します。文字は `Scale` によらず実寸で配置します。

Gio ブラウザはページの描画命令を 256 pt の帯ごとに記録・キャッシュします。各フレームでは、確定したスクロール位置でビューポートに重なる帯を描き、その上に操作可能なフォーム部品を描きます。

## パッケージの責務

| パッケージ | 責務 |
|---|---|
| `internal/dom` | HTML をパースし、スタイル適用済みの文書ツリーを構築する（将来 `x/net/html` を利用） |
| `internal/css` | CSS のパース、セレクタマッチング、カスケード、計算済みスタイルの生成 |
| `internal/text` | フォントの読み込み・計測、文字列の整形（折り返し・禁則処理）。sbix 形式のカラー絵文字フォント（Apple Color Emoji）をビットマップとして読む。描画するのはブラウザの画面表示（`giobackend`）だけで、PDF/PNG 出力では引き続きグリフ欠落になる |
| `internal/warn` | 任意の警告集計。`internal/css/supported.go` に対応 CSS と効果のない属性を列挙 |
| `internal/layout` | ボックスツリーの生成、ブロック/テーブルレイアウト、ページネーション |
| `internal/pagesetup` | ページ寸法と余白を解決し、レイアウト後にヘッダーとフッターを追加する |
| `internal/mdhtml` | Markdown を描画用の HTML に変換し、`<pre>` の空白を保持してタスクリストのチェックボックスを文字のマーカーに置き換える |
| `internal/datauri` | `data:` URI のデコード（base64／パーセントエンコード）。`layout` と `render` が画像ソースとして使う |
| `internal/render` | レイアウト済みページを `pdf` パッケージ経由で描画する |
| `internal/pdf` | PDF ファイルの書き出し（オブジェクト、コンテンツストリーム、フォント・画像の埋め込み） |

レイアウトはリンク矩形と ID・見出しの位置をページ座標に変換します。描画段階で内部リンクを解決し、PDF ライターがアノテーション、しおり、文書情報を書き出します。これらには描画と同じ Scale と Y 軸反転を使います。

テキスト入力部品、チェックボックス、ラジオボタン、option の現在値は、HTML 上の初期値と分けて DOM ノードに保持します。スクリプト、レイアウト、フォーム送信はその状態を共有します。ビューアは入力イベントを配送する前に編集内容を同期し、再レイアウトでもテキストエディターを再利用します。

## Scale（縮小・拡大率）

`Options.Scale`（CLI では `-scale`）で内容全体を縮小・拡大できます。wkhtmltopdf の zoom / smart shrinking や、Chrome の printToPDF の `scale` に相当する調整機能です。0 以下は 1.0 として扱います。

- `layout` は「実ページ寸法 / Scale」の仮想ページでレイアウトし、返す `Page` の `Width`/`Height` は実寸に戻して `Scale` を持たせる
- `render` は `Page.Scale` を `pdf.Page.SetScale` に渡し、`pdf` が描画時に座標・サイズ・線幅・フォントサイズへ Scale を掛ける（Y 軸の反転は実寸のページ高さで行う）
- Scale が 1 のときは従来と同じ結果になる

## 当面の対応範囲

実装済みの対応範囲の詳細は [reference-ja.md](reference-ja.md)（English: [reference.md](reference.md)）を参照してください。

請求書 HTML の実測に基づきます。

- **タグ**: `h1`, `p`, `div`, `br`, `table`, `tr`, `th`, `td`, `img`, `center`, `ul`, `li`, `ol`（`ul`, `li`, `ol` は請求書では未使用だが、一般的な文書で必須のため初期対応範囲に含める）
- **セレクタ**: `*`、要素、`.class`、`#id`、それらの複合（`要素.class`、`要素#id`、`.class#id` など）、子孫（`.total td` など）。specificity は（ID 数, クラス数, 要素数）の 3 つ組
- **プロパティ**: `font-size`, `font-weight`, `font-style`, `font-family`（`FontFile` / `FontFileBold` / `FontFileItalic` / `FontFileBoldItalic` や、インストール済みフォントのファミリー名で指定）, `color`, `background-color`, `background-image`, `background-repeat`, `background-position`, `background-size`（`url(...)` を含む `background` ショートハンドも）, `text-align`, `text-decoration`, `line-height`, `margin`（および各辺）, `padding`（および各辺）, `border`（および各辺。スタイルは solid / dashed / dotted / double、角丸は `border-radius` と各隅のロングハンド）, `width`, `height`（画像の寸法、`iframe` のボックス、表セルの行高さの最小値）, `page-break-before`, `page-break-after`, `page-break-inside`
- **ページボックス**: 名前のない `@page` 規則の `size` と `margin`（ショートハンドと四辺）。名前付きページ、`:left` / `:right` / `:first`、`@top-center` などのマージンボックスは無視します。[reference-ja.md](reference-ja.md) を参照してください。
- **単位**: 長さ系プロパティ（`width`, `height`, `margin`, `padding`, `font-size` など）でサポートする単位は `px`, `em`, `rem`, `%`, `pt`, `mm`, `cm`, `in`、および単位なしの `0`
  - 換算基準: 1px = 0.75pt（96dpi → 72pt）、1in = 25.4mm = 72pt
  - `em` は当該要素の `font-size` 基準（ただし `font-size` 自身の指定では親要素の `font-size` 基準）、`rem` はルート要素の `font-size` 基準
  - `%` はプロパティごとに基準が異なる（`width` 系は包含ブロックの幅）。`height` のパーセントは、親の高さが確定しないため無視される

`rowspan` でつながる行は一つのページ分割単位になります。表レイアウトは `pageSim` でページ分割をシミュレートし、最初の `thead` と次のブロックが収まる継続ページでは flow 座標のまま見出しを再描画します。その見出しの背景画像は `<img>` と同じ URL 単位のキャッシュから取るため、見出しの繰り返しでファイルを読み直すことはありません。

ブラウザは同じ flow レイアウトを連続モードで使います。このモードでは flow 全体を一枚のページに割り当て、その範囲をページ高にし、改ページと表の見出しの繰り返しを無効にします。PDF と PNG は従来どおりページ分割を使います。

## 制限事項

- 1ページより高いテーブル行、`rowspan` ブロックや画像は分割されず、はみ出した部分は描画されない
- 入れ子のテーブルは深さに対して処理時間が指数的に増えるため、深い入れ子には向かない
- テーブルの列幅は自動レイアウト方式で、`width` 未指定の表ではセルの `%` 指定は、列幅の合計が収まる場合は使われず、縮小が必要な場合にのみ使われる
- `text-align: center` のブロック内では表が中央寄せされる（ブラウザとの相違点）

## 非目標（初期）

- JavaScript
- flex
- grid
- float
- position

## ロードマップ

| バージョン | 内容 |
|---|---|
| v0 | テキストのみ描画 |
| v1 | ブロックと罫線（リスト `ul`/`ol`/`li` のマーカー・番号・インデントを含む） |
| v2 | テーブル |
| v3 | 画像と改ページ |

DOM のブロック要素の寸法を JavaScript から読むと、スクリプトの実行ループ上で現在の DOM に対して連続レイアウトを行い、結果を CSS ピクセルに変換します。

初期スクリプトがメモリ上限を超えた場合、エンジンはそのスクリプトを中断し、ガベージコレクション後のヒープ使用量を確認します。ヒープ使用量が上限を下回り、初期スクリプト全体の制限時間が残っている場合のみ、後続のスクリプトを実行します。 メモリ監視は同期レイアウト呼び出しの外でプロセスのヒープを計測し、呼び出し中の一時的なレイアウト用メモリを除きます。

JavaScript は、フォーム部品の名前または ID を使って、その部品を所有するフォームのプロパティから取得できます。検索には現在の DOM とフォームの所有関係を使います。
