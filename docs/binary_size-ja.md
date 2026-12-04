# バイナリサイズのメモ

2026-12-03時点で、linux/amd64、Go 1.27.3 で計測したサイズは次のとおりです。

| ビルド | バイナリ | strip 後 | strip + gzip |
| --- | ---: | ---: | ---: |
| JavaScript なし | 22.8 MB | 16.3 MB | 6.6 MB |
| JavaScript あり | 36.3 MB | 26.3 MB | 10.0 MB |
| 差分 | +13.5 MB | +10.0 MB | +3.4 MB |


## 現在の計測

2026-12-04 に Go 1.27.3（darwin/arm64）から linux/amd64 向けにクロスコンパイルした、ブラウザなしの CLI のサイズです。`CGO_ENABLED=0` でビルドし、strip 後は `go build -ldflags='-s -w'`、圧縮は `gzip -n` で計測しました。MB は 100 万バイトです。

| ビルド | バイナリ | strip 後 | strip + gzip |
| --- | ---: | ---: | ---: |
| JavaScript なし | 17.8 MB | 12.4 MB | 5.2 MB |
| JavaScript あり（`asagao_js`） | 32.6 MB | 23.2 MB | 8.9 MB |
| 差分 | +14.8 MB | +10.7 MB | +3.7 MB |
