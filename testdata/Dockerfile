# Verification image for Issue #434: a Linux environment that has
# DejaVu Sans only — no Japanese font at all.
#
#   just docker-test          # build + run (see the justfile)
#   docker build -f testdata/Dockerfile -t asagao-browser:docker-test .
#   docker run --rm asagao-browser:docker-test
#
# The golang base image ships no text fonts, and the only font package
# installed here is fonts-dejavu-core, so /usr/share/fonts contains
# nothing but the DejaVu family. scripts/docker-test.sh (the default
# command) asserts that premise before it checks anything, so a base
# image change that smuggles in another font fails the run instead of
# silently weakening the verification.
#
# The GUI viewer is not exercised: the headless renderer
# (`gao render`, built without the browser tag) loads its fonts through
# the same text.LoadFonts / text.LoadFontSet path as the viewer, which
# is the path that reported "no usable font found" in Issue #434.
FROM golang:1.26-bookworm

RUN apt-get update \
 && apt-get install -y --no-install-recommends fonts-dejavu-core ca-certificates \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY . .

# Warm the module cache and prebuild the headless command as `gao`
# (cmd/asagao without the browser tag; the command name comes from
# argv[0]), so `docker run` needs no network access.
RUN go mod download \
 && CGO_ENABLED=0 go build -trimpath \
      -tags 'asagao_js asagao_websocket' \
      -o /usr/local/bin/gao ./cmd/asagao

CMD ["sh", "scripts/docker-test.sh"]
