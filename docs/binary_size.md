# Binary size notes

The following sizes were measured on 2026-12-03 for linux/amd64 with Go 1.27.3.

| Build | Binary | After strip | strip + gzip |
| --- | ---: | ---: | ---: |
| Without JavaScript | 22.8 MB | 16.3 MB | 6.6 MB |
| With JavaScript | 36.3 MB | 26.3 MB | 10.0 MB |
| Difference | +13.5 MB | +10.0 MB | +3.4 MB |

## Current measurement

Measured on 2026-12-04 using Go 1.27.3 on darwin/arm64, cross-compiling the CLI without the browser for linux/amd64. Builds use `CGO_ENABLED=0`; the stripped sizes use `go build -ldflags='-s -w'`, and compression uses `gzip -n`. MB means one million bytes.

| Build | Binary | After strip | strip + gzip |
| --- | ---: | ---: | ---: |
| Without JavaScript | 17.8 MB | 12.4 MB | 5.2 MB |
| With JavaScript (`asagao_js`) | 32.6 MB | 23.2 MB | 8.9 MB |
| Difference | +14.8 MB | +10.7 MB | +3.7 MB |
