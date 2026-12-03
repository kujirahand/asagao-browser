//go:build html5lib

// Package html5libtest runs the html5lib-tests conformance suites
// (testdata/html5lib) against the HTML parser asagao relies on and against
// asagao's own HTML lint. Everything lives behind the "html5lib" build tag
// and runs only through `just test-html5lib`, so `go test ./...` and
// `just check` never pay for it.
//
// Three suites run:
//
//   - Tree construction (data test): the .dat cases are parsed with
//     golang.org/x/net/html and the resulting tree is dumped in the html5lib
//     "#document" format. asagao's internal/dom.Document is deliberately NOT
//     the dump target: it is a lossy, display-oriented conversion that drops
//     comments, doctypes and script/style elements and does not keep attribute
//     order, so an html5lib dump cannot be rebuilt from it. dom.Parse uses
//     html.ParseWithOptions (scripting disabled) internally, so dumping the
//     x/net tree measures the conformance of the parser asagao stands on.
//   - Lint (verification test): each tree case's #data goes through
//     lint.CheckHTML, and "the case lists parse errors" must agree with
//     "lint reported at least one finding". The check does not reproduce
//     #document-fragment or #script-on: every #data is fed to CheckHTML as a
//     whole document.
//   - Tokenizer: tokenizer/*.test is run through html.NewTokenizer and the
//     tokens are normalised to html5lib's JSON form. x/net does not expose
//     tokenizer parse errors, so the "errors" field is not compared.
//
// Known failures are recorded in baseline.txt, one `<kind>:<file>#<index>
// <class>` per line (kind is tree, lint or tok; index is 0-based within the
// file). A run passes only when the actual failure set equals the baseline.
// Regenerate it with UPDATE_BASELINE=1.
package html5libtest
