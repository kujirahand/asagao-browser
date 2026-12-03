# Using asagao-browser as a Go library

[日本語版](library-ja.md)

## 1. Getting started

```sh
go get github.com/kujirahand/asagao-browser
```

The module is named `asagao-browser`, but the root package is named `html2pdf`.

```go
package main

import (
	"bytes"
	"log"
	"os"

	html2pdf "github.com/kujirahand/asagao-browser"
)

func main() {
	var buf bytes.Buffer
	src := []byte("<h1>Hello</h1><p>こんにちは</p>")
	if err := html2pdf.Convert(src, &buf, &html2pdf.Options{PageSize: "A4"}); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("out.pdf", buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
```

Every conversion function accepts a `nil` `Options` (the defaults are used). For the full list of `Options` fields, see [reference.md](reference.md). A runnable minimal example also lives in the repository at `examples/basic/`.

## 2. Converting HTML

`html2pdf.Convert` takes HTML bytes and writes the PDF to an `io.Writer`. For file-to-file conversion there is `html2pdf.ConvertFile(htmlPath, pdfPath, opts)`: it writes the output file only when the conversion succeeds, defaults `BaseDir` to the HTML file's directory, and never modifies the caller's `Options`.

```go
// HTML file to PDF file
err := html2pdf.ConvertFile("input.html", "out.pdf", nil)
```

To get PNG images instead of a PDF, use `html2pdf.ConvertPNG(src, opts, scale)`, which returns one PNG per page. Each page is rasterized at `scale` times the 72-dpi point size (a value of 0 or less means 2, i.e. 144 dpi). `html2pdf.ConvertSVG(src, opts)` likewise returns one SVG document per page, with text written as `<text>` elements.

## 3. Converting Markdown

`ConvertMarkdown` turns Markdown into HTML with [goldmark](https://github.com/yuin/goldmark) and passes it through the same engine (Markdown → HTML → PDF). `ConvertMarkdownPNG(src, opts, scale)` is the PNG counterpart and returns one PNG per page.

```go
// Markdown bytes to PDF bytes
err := html2pdf.ConvertMarkdown(src, &buf, &html2pdf.Options{PageSize: "A4", MarkdownCSS: "h1 { color: #205090; }"})

// Markdown file to PDF file (BaseDir defaults to the Markdown file's directory)
err = html2pdf.ConvertMarkdownFile("input.md", "out.pdf", nil)

// Just the HTML document, with the default stylesheet embedded
htmlDoc, err := html2pdf.MarkdownToHTML(src)
```

`Options.MarkdownCSS` is appended after the default stylesheet (`DefaultMarkdownCSS`). Relative image paths resolve against the Markdown file's directory. When `Options.Title` is empty and the document itself has no title, the first heading is used as the PDF title. For the supported Markdown and its limitations, see [markdown.md](markdown.md).

## 4. Options worth knowing

- `BaseDir` and `AllowExternalFiles`: by default a document can only read files (images, stylesheets, frame documents) from inside `BaseDir`. Absolute paths or `..` pointing outside it, and network paths such as `//host/share`, are refused. **For in-memory conversions such as `Convert`, an empty `BaseDir` means the document can read no local files at all.** `ConvertFile` and `ConvertMarkdownFile` default `BaseDir` to the converted file's directory. Setting `Options.AllowExternalFiles` lifts this for documents you trust.
- `Scale`: the factor that shrinks or enlarges the content (a value of 0 or less means 1.0). It is the equivalent of wkhtmltopdf's zoom / smart shrinking and Chrome printToPDF's `scale`, and is useful when a document at its real size spills just slightly onto the next page and you want it to fit.
- Page setup: start with `PageSize` (`"A4"`, `"A5"`, `"B5"`, `"Letter"`, and so on; empty means the document's `@page` size, or A4 when it has none), or specify `PageWidth` / `PageHeight` (in points) and `Landscape` directly. Margins come from `Margin` and the per-side `MarginTop` / `MarginRight` / `MarginBottom` / `MarginLeft`; `Header` / `Footer` are single-line templates drawn in the margin bands. Set `NoRepeatThead` when a table's header rows should not repeat on continuation pages.
- Metadata: `Title` / `Author` / `Subject` override the HTML metadata. Set `NoBookmarks` when you do not want heading bookmarks.
- Fonts: only the directories in `FontDirs` are searched for fonts (empty means the operating system's standard directories). To use specific font files, set `FontFile` (regular) / `FontFileBold` (bold) / `FontFileItalic` / `FontFileBoldItalic`. The fonts actually used are reported through the `OnFontUse` callback as a `FontUse` (`Family` / `Bold` / `Italic` / `Path`), once per distinct face.

## 5. Receiving warnings

Unsupported CSS properties and values, images that could not be loaded, and similar problems are silently ignored by default. Set `Options.OnWarning` to receive the aggregated `Warning` values (`Kind` / `Key` / `Message` / `Count`) at the end of the conversion — including when it fails — on the caller's goroutine. Compare `Kind` against the `WarningKindCSSProperty`, `WarningKindCSSValue`, `WarningKindImageDecode`, and other `WarningKind…` constants.

```go
opts := &html2pdf.Options{
	OnWarning: func(w html2pdf.Warning) {
		log.Println(w.String()) // e.g. "warning: ... (3 times)"
	},
}
err := html2pdf.Convert(src, &buf, opts)
```
