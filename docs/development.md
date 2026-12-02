# Development

[日本語版](development-ja.md)

Development tasks use the [just](https://github.com/casey/just) task runner. Running `just` with no arguments lists the recipes.

```sh
just test             # runs go test ./...
just check            # runs vet, test, and the dependency check
just make             # downloads IPAex fonts if needed, then builds html2pdf and the browser
just build            # builds html2pdf and the JavaScript-enabled browser in bin/
just build_nojs       # builds the browser without JavaScript as ./asagao-browser
just vet-browser      # vets the browser build (requires GUI platform libraries)
just fonts            # downloads IPAex fonts into fonts/ if they are not already present
just release-binaries v0.1.0 # builds release archives for the specified version
just clean            # removes generated files from out/ and dist/
```
