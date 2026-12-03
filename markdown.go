package html2pdf

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/mdhtml"
)

// DefaultMarkdownCSS is the stylesheet embedded in documents produced by
// MarkdownToHTML. It only uses CSS that the engine supports. Extra CSS given
// in Options.MarkdownCSS is appended after it, so it overrides these rules.
const DefaultMarkdownCSS = `
body { font-size: 11pt; line-height: 1.6; color: #222222; }
h1 { font-size: 22pt; margin: 0.8em 0 0.5em 0; padding-bottom: 4px; border-bottom: 2px solid #2f5496; }
h2 { font-size: 17pt; margin: 1em 0 0.5em 0; padding-bottom: 3px; border-bottom: 1px solid #999999; }
h3 { font-size: 14pt; margin: 1em 0 0.4em 0; }
h4 { font-size: 12pt; margin: 1em 0 0.4em 0; }
h5 { font-size: 11pt; margin: 1em 0 0.4em 0; }
h6 { font-size: 10pt; margin: 1em 0 0.4em 0; color: #555555; }
p { margin: 0.6em 0; }
a { color: #1a5fb4; }
ul, ol { margin: 0.6em 0; padding-left: 28px; }
li { margin: 0.2em 0; }
blockquote { margin: 0.8em 0; padding: 6px 14px; border-left: 4px solid #aab4c8; background-color: #f3f5f9; color: #444444; }
pre { margin: 0.8em 0; padding: 10px 12px; background-color: #f0f0f0; font-size: 10pt; line-height: 1.4; }
code { background-color: #f0f0f0; font-size: 10pt; }
table { margin: 0.8em 0; border: 1px solid #999999; width: 100%; }
th, td { border: 1px solid #999999; padding: 4px 8px; }
th { background-color: #e8ecf4; }
hr { display: block; margin: 1.2em 0; border-top: 1px solid #999999; }
`

// MarkdownToHTML converts the Markdown document src (CommonMark plus the
// GitHub Flavored Markdown tables, strikethrough and task lists) into a
// complete HTML document that embeds DefaultMarkdownCSS. Raw HTML in the
// source passes through unchanged (except <title> tags in the body, which
// are escaped to literal text so they cannot swallow the rest of the
// document), so only convert trusted input. Raw HTML
// can reference local files (images, stylesheets, frames); when converting,
// these are confined to Options.BaseDir unless Options.AllowExternalFiles is
// set.
func MarkdownToHTML(src []byte) ([]byte, error) {
	return mdhtml.Document(src, DefaultMarkdownCSS, "")
}

// ConvertMarkdown renders the Markdown document src as a PDF and writes it to
// w. It converts the Markdown to HTML with MarkdownToHTML and then calls
// Convert. If opts.MarkdownCSS is set it is appended after DefaultMarkdownCSS.
func ConvertMarkdown(src []byte, w io.Writer, opts *Options) error {
	if opts == nil {
		opts = &Options{}
	}
	doc, err := mdhtml.ConversionDocument(src, DefaultMarkdownCSS, opts.MarkdownCSS)
	if err != nil {
		return err
	}
	o := *opts
	if o.Title == "" {
		parsed, parseErr := dom.Parse(bytes.NewReader(doc))
		if parseErr != nil {
			return parseErr
		}
		if parsed.Title == "" {
			o.Title = firstHeading(parsed.Body)
		}
	}
	return Convert(doc, w, &o)
}

// ConvertMarkdownFile reads the Markdown file at mdPath and writes the PDF to
// pdfPath. Relative image paths are resolved against opts.BaseDir, which
// defaults to the Markdown file's directory.
func ConvertMarkdownFile(mdPath, pdfPath string, opts *Options) error {
	src, err := os.ReadFile(mdPath)
	if err != nil {
		return err
	}
	// Work on a copy so the caller's Options is never modified.
	var o Options
	if opts != nil {
		o = *opts
	}
	if o.BaseDir == "" {
		o.BaseDir = filepath.Dir(mdPath)
	}
	if o.FileName == "" {
		o.FileName = filepath.Base(mdPath)
	}
	// Render into memory first so a failed conversion leaves no partial file.
	var buf bytes.Buffer
	if err := ConvertMarkdown(src, &buf, &o); err != nil {
		return err
	}
	return os.WriteFile(pdfPath, buf.Bytes(), 0o644)
}

// ConvertMarkdownPNG is ConvertPNG for Markdown input, with the same
// preprocessing as ConvertMarkdown.
func ConvertMarkdownPNG(src []byte, opts *Options, scale float64) ([][]byte, error) {
	if opts == nil {
		opts = &Options{}
	}
	doc, err := mdhtml.ConversionDocument(src, DefaultMarkdownCSS, opts.MarkdownCSS)
	if err != nil {
		return nil, err
	}
	return ConvertPNG(doc, opts, scale)
}

func firstHeading(n *dom.Node) string {
	if n.Tag == "h1" {
		var b strings.Builder
		var walk func(*dom.Node)
		walk = func(n *dom.Node) {
			if n.IsText() {
				b.WriteString(n.Text)
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(n)
		if t := strings.Join(strings.Fields(b.String()), " "); t != "" {
			return t
		}
	}
	for _, c := range n.Children {
		if t := firstHeading(c); t != "" {
			return t
		}
	}
	return ""
}
