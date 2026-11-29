![html2pdf-go — HTML/CSS/Markdown to PDF](docs/html2pdf-go-logo800.png)

# html2pdf-go - HTML/CSS/Markdown→PDF

[日本語版 README](README-ja.md)

A library and CLI for converting HTML/CSS/Markdown to PDF. By supporting the major HTML/CSS tags, it makes it easy to create reasonably good-looking PDFs. Implemented in pure Go, it is a small, handy tool that runs as a single executable with no browser dependency. The executable is only a few megabytes, so it is easy to bundle with business tools or build into scheduled workflows.

## Install

Open a command line (PowerShell on Windows, or a terminal on macOS/Linux) and run the command below to install.

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/kujirahand/html2pdf-go/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/html2pdf-go/main/scripts/install.ps1 | iex
```

The binaries are unsigned, so downloading them in a browser makes the OS block them (Gatekeeper / SmartScreen); installing with these scripts avoids that, and they verify the SHA-256 checksum before installing.

If you have Go installed, you can install it with the following command:

```sh
go install github.com/kujirahand/html2pdf-go/cmd/html2pdf@latest
```

## Examples

As examples of converting HTML/CSS/Markdown to PDF, samples such as invoices, receipts, calendars, boarding passes, event invitations and cafe menus are provided. Start by taking a look at the samples.

See the sample catalog [examples/README.md](examples/README.md) (in Japanese) for the kinds of PDFs it can create.

## Using the CLI

You can generate a PDF from HTML/CSS. Run the html2pdf command as follows:

```sh
html2pdf input.html                    # writes input.pdf
html2pdf -o out.pdf -page-size A4 input.html
html2pdf -page-size B5 -margin 36 -margin-left 72 input.html   # JIS B5, wider left margin
html2pdf -page-width 91 -page-height 55 input.html   # custom page size in millimetres
html2pdf -scale 0.95 input.html        # shrinks the content to 95%
html2pdf -e '<h1>Hello</h1>'           # HTML given directly; writes output.html and output.pdf
html2pdf -format png input.html        # writes input.png (PNG image output)
cat doc.html | html2pdf -o - > doc.pdf   # stdin to stdout
html2pdf examples/*.html                 # converts each file in turn
html2pdf -o outdir a.html b.html         # outdir must be an existing directory
html2pdf -title "Report" -author "Jane Doe" input.html   # sets the PDF metadata
html2pdf -warn input.html              # reports unsupported or ignored CSS/HTML on stderr
```

PDF output includes clickable links (external URLs and in-page `#anchor`s), heading bookmarks and document metadata (`-title`, `-author`, `-subject`; `-bookmarks=false` disables the bookmarks). See [docs/reference.md](docs/reference.md).

Markdown files are converted with `md2pdf`:

```sh
go install github.com/kujirahand/html2pdf-go/cmd/md2pdf@latest

md2pdf input.md                        # writes input.pdf
md2pdf -o out.pdf -margin 48 input.md
md2pdf -css style.css input.md         # appends your CSS after the default stylesheet
md2pdf -footer "{title}  —  {page}/{pages}" input.md   # footer with page numbers
cat notes.md | md2pdf -o - > notes.pdf
md2pdf notes/*.md
```

The full flag list is in [docs/reference.md](docs/reference.md), and the Markdown details are in [docs/markdown.md](docs/markdown.md).

## Supported HTML/CSS/Markdown

- HTML: document structure (`div`, `section`, `center`, `page-break`, ...), headings and paragraphs, lists, tables (including nested ones), images (PNG/JPEG/GIF), and frames (`frameset`, `iframe`). Full list: [docs/reference.md](docs/reference.md).
- CSS: class, ID, element and descendant selectors; fonts, colors (including alpha), background colors and images (the same image URL is read once per document during layout, including a `thead` background repeated on later pages), margin and padding, borders (including `border-radius`), `width` and `height` (on images, `iframe`, and table cells), `text-align` and `line-height`; page breaks through `page-break-before`, `page-break-after`, and `page-break-inside`; an unnamed `@page` rule's `size` and `margin`. Full list: [docs/reference.md](docs/reference.md).
- Markdown: headings, bold, lists (including nested and task lists), blockquotes, code blocks, GFM tables, horizontal rules, links, images and raw HTML. Full list: [docs/markdown.md](docs/markdown.md).

Not supported: `float`, `position`, flex and grid layout, `@media` / `@font-face`, attribute selectors and pseudo-classes, and JavaScript.

## Documentation

- [Tutorial](docs/tutorial.md): convert one HTML file to PDF with the CLI.
- [FAQ](docs/faq.md): task-based answers — page breaks, paper size, margins, tables, fonts and more.
- [Library guide](docs/library.md): use html2pdf-go as a Go library.
- [Support reference](docs/reference.md): supported HTML elements, CSS and conversion options.
- [Markdown](docs/markdown.md): how Markdown is converted (md2pdf).
- [Architecture](docs/architecture.md): design and conversion pipeline.
- [Development](docs/development.md): development tasks with `just`.

## License

MIT License. See the `LICENSE` file for details.
