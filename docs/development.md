# Development

[日本語版](development-ja.md)

## Debian setup

On Debian (amd64 or arm64), including 64-bit Raspberry Pi OS, run `scripts/dev-install-debian.sh` as your normal user. A 32-bit OS is not supported. It uses `sudo apt-get` to install the compiler, GUI development libraries and test fonts, then installs the Go version from `go.mod` and a pinned version of `just` under `~/.local`. It verifies the downloaded release checksums. The script refuses to overwrite regular files named `go`, `gofmt`, or `just` in `~/.local/bin`. Add `~/.local/bin` to your `PATH`, for example with `export PATH="$HOME/.local/bin:$PATH"`, then run `just check`.

## Development tasks

Development tasks use the [just](https://github.com/casey/just) task runner. Running `just` with no arguments lists the recipes.

```sh
just test             # runs go test ./...
just check            # runs vet, test, and the dependency check
just make             # downloads IPAex fonts if needed, then builds the asagao command
just build            # builds the JavaScript-enabled asagao command as bin/asagao
just build_nojs       # builds the asagao command without JavaScript as bin/asagao
just vet-browser      # vets the browser build (requires GUI platform libraries)
just fonts            # downloads IPAex fonts into fonts/ if they are not already present
just release-binaries v0.1.0 # builds release archives for the specified version
just clean            # removes generated files from out/ and dist/
```
