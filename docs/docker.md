# Rendering with Docker

## Overview

The `Dockerfile` at the repository root builds a headless, `render`-only image of asagao (the `gao` command). There is no GUI. You need neither a Go toolchain nor any fonts on the host, and because the fonts are bundled in the image, the output is reproducible on any machine.

## Build the image

```sh
docker build -t asagao-browser .
```

## Render a local HTML file

Mount the current directory at `/work` (the image's working directory). The `ENTRYPOINT` is `gao`, so write the subcommand directly:

```sh
docker run --rm -v "$PWD:/work" asagao-browser render page.html -o page.png
```

Other output formats:

```sh
# SVG
docker run --rm -v "$PWD:/work" asagao-browser render page.html -o page.svg

# PDF (paged output)
docker run --rm -v "$PWD:/work" asagao-browser render -paged -format pdf page.html -o page.pdf

# Plain text to standard output
docker run --rm -v "$PWD:/work" asagao-browser render -format text page.html -o -
```

## Render a URL

```sh
docker run --rm -v "$PWD:/work" asagao-browser render https://example.com/ -o example.png
```

## Bundled fonts

| Package | Coverage |
|---|---|
| `fonts-noto-cjk` | Japanese, Chinese, Korean (CJK) |
| `fonts-noto-core` | Wide Unicode coverage (Latin, Greek, Cyrillic, and many other scripts) |
| `fonts-noto-color-emoji` | Color emoji |
| `fonts-dejavu-core` | DejaVu Sans / Serif / Mono |
| `fonts-liberation` | Metric-compatible with Arial, Times New Roman and Courier New |

## Adding fonts

Mount the font files you want to use and name the directory with the `HTML2PDF_FONT_DIRS` environment variable (the renderer searches the directories it lists, in order, before the system font directories):

```sh
docker run --rm \
  -v "$PWD:/work" \
  -v "$PWD/myfonts:/fonts:ro" \
  -e HTML2PDF_FONT_DIRS=/fonts \
  asagao-browser render page.html -o page.png
```

## The verification image

`testdata/Dockerfile` is a separate image used only to verify Issue #434. It contains DejaVu fonts only (no Japanese font) and is run with `just docker-test`. It is not the practical image described in this guide.

## Podman

Podman works with the same steps: replace `docker` with `podman`.
