# Practical headless image: render HTML/Markdown to PNG, SVG, PDF or text
# with `gao render`, with no Go toolchain or fonts needed on the host.
#
#   docker build -t asagao-browser .
#   docker run --rm -v "$PWD:/work" asagao-browser render page.html -o page.png
#
# Fonts are bundled (Noto CJK, Noto, Noto Color Emoji, DejaVu, Liberation),
# so Japanese and other scripts render properly. See docs/docker.md.
# The Issue #434 verification image lives in testdata/Dockerfile.
FROM golang:1.26-bookworm AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath \
      -tags 'asagao_js asagao_websocket' \
      -o /out/gao ./cmd/asagao

FROM debian:bookworm-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates \
      fontconfig \
      fonts-noto-cjk \
      fonts-noto-core \
      fonts-noto-color-emoji \
      fonts-dejavu-core \
      fonts-liberation \
 && fc-cache -f \
 && rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/gao /usr/local/bin/gao

WORKDIR /work
ENTRYPOINT ["gao"]
CMD ["help"]
