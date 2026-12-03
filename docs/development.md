# Development

[日本語版](development-ja.md)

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
