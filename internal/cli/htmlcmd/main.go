// Package htmlcmd implements "asagao render" for HTML inputs that go to PDF
// (or paged PNG / SVG): it converts HTML files into PDF files. An input may
// also be an http/https URL; it is fetched with netload (cookies and HTTP
// cache, like the headless renderer) and the localized copy is converted, so
// relative stylesheets and images resolve against the downloaded files.
package htmlcmd

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	html2pdf "github.com/kujirahand/asagao-browser"
	"github.com/kujirahand/asagao-browser/internal/appconfig"
	"github.com/kujirahand/asagao-browser/internal/cliio"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// version is stamped at build time with
// -ldflags "-X github.com/kujirahand/asagao-browser/internal/cli/htmlcmd.version=...".
var version = "dev"

// newLoader builds the loader the other commands use: a persistent cookie
// jar and an HTTP cache, each dropped (with a notice) if its storage is
// unavailable.
func newLoader(stderr io.Writer) *netload.Loader {
	var c *http.Client
	p, err := netload.DefaultCookiePath()
	if err == nil {
		c, err = netload.NewPersistentClient(p)
	}
	if err != nil {
		fmt.Fprintf(stderr, "cookie persistence disabled: %v\n", err)
		c = netload.NewClient()
	}
	dir, err := netload.DefaultCacheDir()
	if err == nil {
		err = netload.WithCache(c, dir)
	}
	if err != nil {
		fmt.Fprintf(stderr, "http cache disabled: %v\n", err)
	}
	ua, err := appconfig.ResolveUserAgent()
	if err != nil {
		fmt.Fprintf(stderr, "user agent configuration: %v\n", err)
		ua = ""
	}
	// Set the global even when ua is "" so a previous loader in the
	// same process cannot leak its User-Agent into this one.
	giobackend.SetUserAgent(ua)
	lang, err := appconfig.ResolveLocaleLanguage()
	if err != nil {
		fmt.Fprintf(stderr, "locale configuration: %v\n", err)
		lang = ""
	}
	langs := scripting.ResolveLanguages(lang)
	giobackend.SetLanguages(langs)
	return &netload.Loader{Client: c, UserAgent: ua, AcceptLanguage: scripting.AcceptLanguageHeader(langs)}
}

// urlFileName returns the file name to report for a URL input (used for
// {file}): the last path segment, or "index.html" when there is none.
func urlFileName(rawurl string) string {
	u, err := url.Parse(rawurl)
	if err != nil {
		return "index.html"
	}
	if name := path.Base(u.Path); name != "" && name != "." && name != "/" {
		return name
	}
	return "index.html"
}

// fontUseLine formats a resolved font for -verbose output.
func fontUseLine(u html2pdf.FontUse) string {
	family := u.Family
	if family == "" {
		family = "(default)"
	}
	if u.Bold && u.Italic {
		family += " (bold italic)"
	} else if u.Bold {
		family += " (bold)"
	} else if u.Italic {
		family += " (italic)"
	}
	return "font: " + family + " -> " + u.Path
}

// valueFlags lists the flags that take a value (so "-o out.pdf" moves as a pair).
var valueFlags = map[string]bool{"title": true, "author": true, "subject": true, "e": true, "o": true, "page-size": true, "page-width": true, "page-height": true, "scale": true, "margin": true, "margin-top": true, "margin-right": true, "margin-bottom": true, "margin-left": true, "font": true, "font-bold": true, "font-italic": true, "font-bold-italic": true, "font-dirs": true, "format": true, "png-scale": true, "header": true, "footer": true}

// reorderArgs moves flags (and their values) in front of positional
// arguments, because the flag package stops parsing at the first one.
// Everything after a literal "--" stays positional.
func reorderArgs(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(append(flags, "--"), pos...)
}

// pngPaths returns the file names for n PNG pages: output with its extension
// replaced by .png for a single page, or with -1, -2, ... inserted before
// .png for several.
func pngPaths(output string, n int) []string { return pagePaths(output, ".png", n) }

// pagePaths is pngPaths for any page file extension ext (".png", ".svg").
func pagePaths(output, ext string, n int) []string {
	base := strings.TrimSuffix(output, filepath.Ext(output))
	if n == 1 {
		return []string{base + ext}
	}
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("%s-%d%s", base, i+1, ext)
	}
	return paths
}

// writePNGs writes the pages to the files named by pngPaths. written holds the
// files already written by earlier jobs; if any name is in it, nothing is
// written. The names written are added to it.
func writePNGs(output string, pages [][]byte, written map[string]bool) error {
	return writePages(output, ".png", pages, written)
}

// writePages is writePNGs for any page file extension ext.
func writePages(output, ext string, pages [][]byte, written map[string]bool) error {
	paths := pagePaths(output, ext, len(pages))
	keys := make([]string, len(paths))
	for i, path := range paths {
		keys[i] = pngKey(path)
		if written[keys[i]] {
			return fmt.Errorf("%s was already written by another input", path)
		}
	}
	for i, path := range paths {
		if err := os.WriteFile(path, pages[i], 0o644); err != nil {
			return err
		}
		written[keys[i]] = true
	}
	return nil
}

// pngKey returns a comparable form of path: absolute and cleaned, or just
// cleaned when the absolute path cannot be determined.
func pngKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

// resolveFormat decides the output format: an explicit -format wins;
// without one, a .png output name selects PNG, .svg selects SVG and anything
// else PDF.
func resolveFormat(format, output string) (string, error) {
	switch format {
	case "pdf", "png", "svg":
		return format, nil
	case "":
		switch {
		case strings.EqualFold(filepath.Ext(output), ".png"):
			return "png", nil
		case strings.EqualFold(filepath.Ext(output), ".svg"):
			return "svg", nil
		}
		return "pdf", nil
	default:
		return "", fmt.Errorf("unknown -format %q (want pdf, png or svg)", format)
	}
}

// mmToPt converts millimetres to PDF points.
func mmToPt(mm float64) float64 { return mm * 72 / 25.4 }

// Run converts HTML files with the arguments after the subcommand name and
// returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("asagao render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output path or existing directory; - writes to stdout (default: input with .pdf extension, or output.pdf for stdin or -e)")
	format := fs.String("format", "", "output format: pdf, png or svg (default: png when the -o name ends in .png, svg when it ends in .svg, otherwise pdf; png and svg write one file per page, name-1.png, name-2.png, ...)")
	pngScale := fs.Float64("png-scale", 2, "rasterization scale for -format png (2 = 144 dpi)")
	pageSize := fs.String("page-size", "A4", "page size, e.g. A4, B5, Letter, Legal (the default is not explicit: omit this flag to let @page set the size)")
	pageWidth := fs.Float64("page-width", 0, "page width in millimetres (overrides -page-size width; 0 keeps the named size)")
	pageHeight := fs.Float64("page-height", 0, "page height in millimetres (overrides -page-size height; 0 keeps the named size)")
	repeatThead := fs.Bool("repeat-thead", true, "repeat table headings on continuation pages")
	landscape := fs.Bool("landscape", false, "landscape orientation (swap page width and height)")
	scale := fs.Float64("scale", 1.0, "content scale factor, e.g. 0.95 to shrink slightly")
	margin := fs.Float64("margin", 0, "page margin in points, applied to every side that has no per-side margin (0 keeps an @page margin)")
	marginTop := fs.Float64("margin-top", 0, "top page margin in points; overrides -margin on that side (0 keeps -margin or @page)")
	marginRight := fs.Float64("margin-right", 0, "right page margin in points; overrides -margin on that side (0 keeps -margin or @page)")
	marginBottom := fs.Float64("margin-bottom", 0, "bottom page margin in points; overrides -margin on that side (0 keeps -margin or @page)")
	marginLeft := fs.Float64("margin-left", 0, "left page margin in points; overrides -margin on that side (0 keeps -margin or @page)")
	header := fs.String("header", "", "centered header template")
	footer := fs.String("footer", "", "centered footer template")
	fontFile := fs.String("font", "", "regular font file (default: auto-detect a Japanese font)")
	fontBold := fs.String("font-bold", "", "bold font file (default: the regular font)")
	fontItalic := fs.String("font-italic", "", "italic font file")
	fontBoldItalic := fs.String("font-bold-italic", "", "bold italic font file")
	fontDirs := fs.String("font-dirs", "", "comma-separated directories searched first for fonts")
	warnFlag := fs.Bool("warn", false, "report unsupported or ignored CSS/HTML on standard error")
	verbose := fs.Bool("verbose", false, "print the font directories searched and the fonts used to stderr")
	allowExternal := fs.Bool("allow-external-files", false, "let the document read files outside its own directory (absolute paths, ..); for trusted documents only")
	bookmarks := fs.Bool("bookmarks", true, "include heading bookmarks")
	title := fs.String("title", "", "document title")
	author := fs.String("author", "", "document author")
	subject := fs.String("subject", "", "document subject")
	showVersion := fs.Bool("version", false, "print version and exit")
	htmlSrc := fs.String("e", "", "HTML source given directly instead of an input file")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: asagao render [flags] [input ... | -]")
		fmt.Fprintln(stderr, "       asagao render [flags] -e '<html>'")
		fmt.Fprintln(stderr, "Use - for stdin, or omit input when stdin is piped; -o - writes to stdout. An input may also be an http/https URL.")
		fmt.Fprintln(stderr, "Multiple files are converted independently; failures are reported and remaining files continue.")
		fmt.Fprintln(stderr, "With multiple inputs, -o must be an existing directory. Multi-page PNG or SVG cannot go to stdout.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderArgs(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Fprintln(stdout, "asagao render "+version)
		return 0
	}

	lg := clog.NewAuto(stderr)
	if *format != "" && *format != "pdf" && *format != "png" && *format != "svg" {
		lg.Errorf("asagao render: unknown -format %q (want pdf, png or svg)\n", *format)
		return 2
	}

	// -e counts as given even with an empty value, so presence is what
	// selects inline mode, not the content.
	inline := false
	pageSizeSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "e":
			inline = true
		case "page-size":
			pageSizeSet = true
		}
	})
	jobs, err := cliio.Plan(inline, fs.Args(), *out, cliio.StdinPipe())
	if err != nil {
		if !errors.Is(err, cliio.ErrNoInput) {
			lg.Errorf("asagao render: %v\n", err)
		}
		fs.Usage()
		return 2
	}
	for _, job := range jobs {
		if f, _ := resolveFormat(*format, job.Output); f == "png" || f == "svg" {
			if err := cliio.CheckPageOutputs(jobs, "."+f, strings.ToUpper(f)); err != nil {
				lg.Errorf("asagao render: %v\n", err)
				return 2
			}
			break
		}
	}

	if *pageWidth < 0 || *pageHeight < 0 {
		lg.Errorf("asagao render: -page-width and -page-height must be positive\n")
		return 2
	}

	dirs := fontcfg.Gather(*fontDirs)
	var uses []html2pdf.FontUse
	var warnings []html2pdf.Warning
	if *verbose {
		for _, d := range dirs {
			fmt.Fprintf(stderr, "font dir [%s]: %s\n", d.Origin, d.Path)
		}
	}

	opts := &html2pdf.Options{
		NoBookmarks: !*bookmarks, Title: *title, Author: *author, Subject: *subject,
		Landscape: *landscape,
		BaseDir:   ".",
		Scale:     *scale,

		AllowExternalFiles: *allowExternal,
		NoRepeatThead:      !*repeatThead,
		Margin:             *margin,
		MarginTop:          *marginTop,
		MarginRight:        *marginRight,
		MarginBottom:       *marginBottom,
		MarginLeft:         *marginLeft,
		Header:             *header,
		Footer:             *footer,
		FontFile:           *fontFile,
		FontDirs:           fontcfg.Paths(dirs),

		FontFileBold:       *fontBold,
		FontFileItalic:     *fontItalic,
		FontFileBoldItalic: *fontBoldItalic,
	}
	if pageSizeSet {
		opts.PageSize = *pageSize
	}
	if *pageWidth > 0 {
		opts.PageWidth = mmToPt(*pageWidth)
	}
	if *pageHeight > 0 {
		opts.PageHeight = mmToPt(*pageHeight)
	}
	if *warnFlag {
		opts.OnWarning = func(w html2pdf.Warning) { warnings = append(warnings, w) }
	}
	if *verbose {
		opts.OnFontUse = func(u html2pdf.FontUse) { uses = append(uses, u) }
	}
	failed := false
	writtenPNGs := map[string]bool{}
	var loader *netload.Loader
	for _, job := range jobs {
		opts.BaseDir = job.BaseDir
		opts.FileName = ""
		if job.Input != "" {
			opts.FileName = filepath.Base(job.Input)
		}
		outFormat, _ := resolveFormat(*format, job.Output)
		var src []byte
		var err error
		readPath := job.Input
		var cleanup func()
		if !job.Inline && !job.Stdin && cliio.IsURL(job.Input) {
			if loader == nil {
				loader = newLoader(stderr)
			}
			var nd *netload.Document
			nd, err = loader.Load(context.Background(), netload.Request{
				URL: job.Input,
				// Fetch every subresource for output completeness (Issue #386).
				MaxResources:   -1,
				MaxStylesheets: -1,
			})
			if err == nil {
				cleanup = nd.Cleanup
				for _, f := range nd.Failed {
					clog.NewAuto(stderr).Errorf("RESOURCE FAILED %s\n", f)
				}
				for _, s := range nd.Skipped {
					clog.NewAuto(stderr).Warnf("RESOURCE SKIPPED %s\n", s)
				}
				if filepath.Base(nd.Path) != "index.html" {
					err = fmt.Errorf("URL did not return an HTML document: %s", job.Input)
				} else {
					readPath = nd.Path
					opts.BaseDir = filepath.Dir(nd.Path)
					opts.FileName = urlFileName(job.Input)
				}
			}
		}
		if err == nil {
			if job.Inline {
				src = []byte(*htmlSrc)
			} else if job.Stdin {
				src, err = io.ReadAll(os.Stdin)
			} else {
				src, err = os.ReadFile(readPath)
			}
		}
		if err == nil && (outFormat == "png" || outFormat == "svg") {
			var pages [][]byte
			if outFormat == "png" {
				pages, err = html2pdf.ConvertPNG(src, opts, *pngScale)
			} else {
				pages, err = html2pdf.ConvertSVG(src, opts)
			}
			if err == nil {
				if job.Output == "-" {
					if len(pages) != 1 {
						err = fmt.Errorf("cannot write a multi-page %s to stdout (got %d pages)", strings.ToUpper(outFormat), len(pages))
					} else {
						_, err = stdout.Write(pages[0])
					}
				} else {
					err = writePages(job.Output, "."+outFormat, pages, writtenPNGs)
				}
			}
		} else if err == nil {
			var buf bytes.Buffer
			err = html2pdf.Convert(src, &buf, opts)
			if err == nil {
				if job.Output == "-" {
					_, err = buf.WriteTo(stdout)
				} else {
					err = os.WriteFile(job.Output, buf.Bytes(), 0o644)
				}
			}
		}
		if err != nil {
			label := job.Input
			if job.Stdin {
				label = "stdin"
			}
			if job.Inline {
				label = "inline HTML"
			}
			lg.Errorf("asagao render: %s: %v\n", label, err)
			failed = true
		}
		if cleanup != nil {
			cleanup()
		}
	}
	if loader != nil {
		netload.FlushPending(loader.Client)
	}
	for _, w := range warnings {
		lg.Warnf("asagao render: %s\n", w.String())
	}
	if *verbose {
		for _, u := range uses {
			fmt.Fprintln(stderr, fontUseLine(u))
		}
	}
	if failed {
		return 1
	}
	return 0
}
