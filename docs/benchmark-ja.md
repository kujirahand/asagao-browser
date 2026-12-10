# ベンチマーク: asagao と Chrome の比較

asagao を Chrome (headless) と同じ条件で比べ、メモリ使用量・処理時間・バイナリサイズを公開することを目標にしています。このページでは測定方法を説明し、結果を載せます。測定スクリプトと対象ページは [scripts/benchmark/](../scripts/benchmark/) にあり、誰でもローカルで再現できます。

## 方法

### 条件

- `scripts/benchmark/fixtures/` の全ページを `file://` で読み込み、PNG に描画します。フィクスチャは外部リソースを参照しない、小さな完全ローカルのページです。
  - `01-simple.html`: 最小のページ
  - `02-text.html`: テキスト主体。太字・斜体・複数のフォントファミリーを含む（フォント検索の負荷を見る）
  - `03-table.html`: テーブルと flex / grid レイアウト
  - `04-js.html`: JavaScript で DOM を構築するページ
- asagao: `asagao render -format png -scale 1.3333 -o out.png page.html`（JavaScript 有効、既定）。この倍率で 595.28 pt のページ幅が 794 px になり、Chrome のウィンドウ幅と揃います。asagao はページ全体の高さ（このフィクスチャでは 176〜2210 px）を描画し、Chrome は 794x1000 のウィンドウだけを撮影するため、asagao の数値は同等以上の描画面積に対するものです。つまり幅は同一条件、高さについては asagao 側が不利な（保守的な）比較であり、ピクセル単位で同一ではありません。
- Chrome: `chrome --headless --disable-gpu --no-sandbox --hide-scrollbars --window-size=794,1000 --virtual-time-budget=10000 --screenshot=out.png file://page.html`。
- Lightpanda（任意）: `lightpanda fetch --dump html file://page.html`。
- ブラウザとページの組ごとに、計測外のウォームアップ 1 回のあと 3 回（変更可）実行し、中央値を報告します。毎回新しいプロセスと一時プロファイルで実行し（Chrome も含む）、前の実行のキャッシュや状態は引き継ぎません。

### 測定項目

- **時間**: 起動から終了までのプロセス全体の壁時計時間。
- **ピークメモリ**: メモリ使用量の最大値。**プロセスツリー全体の合計**を 10 ms 間隔でポーリングして求めます。Linux では共有ページを共有プロセス間で按分する PSS（`smaps_rollup` の `Pss`）の合計、それ以外では RSS の合計を使います。Chrome は複数プロセスで動くため、親プロセスだけでは過小評価になります。
- **バイナリサイズ**: asagao バイナリの実サイズと gzip サイズ。Chrome が `chrome-headless-shell` の場合は、そのディレクトリ合計も出します（`--sizes`）。
- 結果の先頭に、OS・アーキテクチャ・日時・各ブラウザのバージョン文字列を記録します。

### 環境

結果は測定した環境に依存します。各結果のヘッダーを参照してください。

## 結果

### 測定結果（2026-12-10、macOS arm64、5回測定の中央値）

環境: Apple M4、macOS 27.2.1。asagao は main `f2fdcd2` からビルドした `gao`（JavaScript・WebSocket 有効、`-trimpath -ldflags "-s -w"`）、Chrome は Chrome for Testing 148.0.7778.97 の headless shell。Lightpanda は `file://` を読み込めなかったため未測定です。

<!-- BENCHMARK-TABLE -->
| ページ | Asagao 時間 | Asagao ピークメモリ | Chrome 時間 | Chrome ピークメモリ | Chrome/Asagao |
|---|---|---|---|---|---|
| 01-simple.html | 356 ms | 29.3 MB | 240 ms | 324.5 MB | 時間 0.7倍 / メモリ 11.1倍 |
| 02-text.html | 392 ms | 68.2 MB | 214 ms | 330.5 MB | 時間 0.5倍 / メモリ 4.8倍 |
| 03-table.html | 375 ms | 57.0 MB | 187 ms | 333.6 MB | 時間 0.5倍 / メモリ 5.9倍 |
| 04-js.html | 401 ms | 66.8 MB | 190 ms | 333.6 MB | 時間 0.5倍 / メモリ 5.0倍 |
<!-- /BENCHMARK-TABLE -->

- **時間の読み方**: asagao の時間には、スクリプトが落ち着くのを待つ既定の 300 ms（`-settle`）が含まれます。`render` に `-settle 1ms` を付けて同じページを測ると、92 / 137 / 139 / 138 ms でした。
- **メモリの読み方**: macOS ではプロセスツリーの RSS 合計なので、Chrome のプロセス間の共有ページを重複して数えます。メモリの倍率は大きく出すぎます。次の Linux の結果（PSS）のほうが公平です。

### レイアウトが重いページ（Issue #658）

GitHub のリポジトリページ（golang/go）を `scripts/benchmark/perf_snapshot.sh` で静的な HTML に保存し（JavaScript は除去）、`perf_bench.py` で 3 回測った中央値です。同じマシン・同じファイルで比べています。

| asagao | 全体 | うちレイアウト | 最大 RSS |
|---|---|---|---|
| 高速化前（`e9032ed`） | 9.89 秒 | 8.84 秒 | 369 MiB |
| 高速化後（`f2fdcd2`） | 1.19 秒 | 0.04 秒 | 336 MiB |

小さなフィクスチャ 4 ページでは、この 2 つの版の差は測定誤差の範囲でした。

### 以前の測定結果（2026-12-10、Linux x86_64 の VM、5回測定の中央値）

環境: Linux (x86_64) の仮想マシン、asagao は main `e9032ed`（高速化前）からビルドした `gao`、Chrome は Chrome for Testing 156.0.8078.4 の headless shell。ピークメモリは PSS の合計です。

| ページ | Asagao 時間 | Asagao ピークメモリ | Chrome 時間 | Chrome ピークメモリ | Chrome/Asagao |
|---|---|---|---|---|---|
| 01-simple.html | 381 ms | 66.7 MB | 414 ms | 217.9 MB | 時間 1.1倍 / メモリ 3.3倍 |
| 02-text.html | 528 ms | 104.2 MB | 577 ms | 200.3 MB | 時間 1.1倍 / メモリ 1.9倍 |
| 03-table.html | 517 ms | 79.9 MB | 574 ms | 219.0 MB | 時間 1.1倍 / メモリ 2.7倍 |
| 04-js.html | 567 ms | 87.7 MB | 434 ms | 198.7 MB | 時間 0.8倍 / メモリ 2.3倍 |

## バイナリサイズ

macOS arm64、上の測定と同じビルドです。asagao のサイズを抑える方法は [binary_size-ja.md](binary_size-ja.md) を参照してください。

| バイナリ | サイズ | gzip | ディレクトリ合計 |
|---|---|---|---|
| asagao（`gao`、JavaScript あり） | 24.4 MB | 9.1 MB | - |
| Chrome headless shell（バイナリ単体 / フォルダ合計） | 150.5 MB | - | 190.4 MB |

## 再現手順

```sh
just build
python3 scripts/benchmark/benchmark.py --asagao bin/gao --sizes --json out/benchmark.json
```

Chrome は `--chrome /path/to/chrome-headless-shell`（または環境変数 `CHROME`）、Lightpanda は `--lightpanda` で指定できます。Chrome が見つからないときはスキップされ、出力にその旨が書かれます。すべてのオプションは [scripts/benchmark/README.md](../scripts/benchmark/README.md) を参照してください。

## 注意

- これは小さなローカルのフィクスチャでの比較です。実際のサイトでは結果が変わります。また asagao はすべての HTML・CSS・JavaScript に対応しているわけではありません（[unsupported-ja.md](unsupported-ja.md) を参照）。
- Chrome headless shell と通常版 Chrome では、サイズもメモリ使用量も異なります。数値を引用するときは、どちらを測ったかを明記してください。
- Linux 以外では、プロセスツリーの RSS が Chrome のプロセス間で共有されるページを二重に数えることがあります。また、どの環境でも 10 ms 間隔のポーリングでは短いスパイクを見逃すことがあります。
- Lightpanda はレイアウトも描画もしないため、数値は参考値であり、同じ条件の比較ではありません。
- 絶対値はマシンに依存します。同じ実行で得た相対値を見てください。
