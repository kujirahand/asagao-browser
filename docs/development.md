# Development

[日本語版](development-ja.md)

## Debian setup

On Debian (amd64 or arm64), including 64-bit Raspberry Pi OS, run `scripts/dev-install-debian.sh` as your normal user. A 32-bit OS is not supported. It uses `sudo apt-get` to install the compiler, GUI development libraries and test fonts, then installs the Go version from `go.mod` and a pinned version of `just` under `~/.local`. It verifies the downloaded release checksums. The script refuses to overwrite regular files named `go`, `gofmt`, or `just` in `~/.local/bin`. Add `~/.local/bin` to your `PATH`, for example with `export PATH="$HOME/.local/bin:$PATH"`, then run `just check`.

## Development tasks

Development tasks use the [just](https://github.com/casey/just) task runner. Running `just` with no arguments lists the recipes.

```sh
just test             # runs go test ./...
just check            # runs vet, test, and the dependency check
just make             # downloads IPAex fonts if needed, then builds both asagao and gao
just build            # builds both asagao and gao (JavaScript and WebSocket enabled) into bin/
just build-asagao     # builds the GUI browser asagao as bin/asagao (bin/asagao.exe on Windows)
just build-gao        # builds the headless CLI gao as bin/gao (bin/gao.exe on Windows)
just build_nojs       # builds the asagao command without JavaScript as bin/asagao (bin/asagao.exe on Windows)
just test-html5lib    # runs the html5lib-tests conformance suites (not part of test or check)
just vet-browser      # vets the browser build (requires GUI platform libraries)
just test-race        # runs the browser tests under the race detector (requires GUI platform libraries)
just fonts            # downloads IPAex fonts into fonts/ if they are not already present
just release-binaries v0.1.0 # builds release archives for the specified version
just clean            # removes generated files from out/ and dist/
```

## html5lib-tests

`just test-html5lib` runs the [html5lib-tests](https://github.com/html5lib/html5lib-tests) suites vendored in `testdata/html5lib` (tree construction and tokenizer). It is guarded by the `html5lib` build tag, so `go test ./...` and `just check` never run it. It runs three tests: tree construction (the x/net/html tree that `internal/dom` parses with, dumped in the html5lib format), lint (whether `lint.CheckHTML` reports findings exactly when a case lists parse errors; it does not reproduce `#document-fragment` or `#script-on`, and always passes the input to `CheckHTML` as a whole document), and the tokenizer (x/net's `Tokenizer`; the `errors` field is not compared).

Known failures are listed in `internal/html5libtest/baseline.txt`, one `<kind>:<file>#<index> <class>` per line. A run passes only when the actual failures match the baseline exactly, so both new failures and fixed-but-still-listed cases fail the test. After an intended change, regenerate the baseline and review the diff:

```sh
UPDATE_BASELINE=1 just test-html5lib
```
