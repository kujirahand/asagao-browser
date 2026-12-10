// Package querycmd implements "asagao query": it loads a page the same way
// "asagao render" does (JavaScript included, unless -nojs), finds the
// elements a CSS selector matches, and writes them for debugging: tag,
// attributes, text, outer HTML, the source line and element path, and the
// box the layout gave the element. The output format is JSON by default
// (-format), or a flat csv / tsv table, or a standalone HTML table page.
package querycmd

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Exit codes.
const (
	exitOK      = 0
	exitNoMatch = 1
	exitUsage   = 2
)

// pollInterval is how often the settle loop looks at the script job counter.
const pollInterval = 50 * time.Millisecond

// maxHTML caps the outer HTML of one match so a query for a container
// element does not dump the whole page; maxText caps the text the same way.
const (
	maxHTML  = 4000
	maxText  = 500
	textRune = '…'
)

// formats lists the values -format accepts; json is the default.
var formats = []string{"json", "csv", "tsv", "html"}

// config is the parsed command line.
type config struct {
	selector     string
	input        string
	output       string
	format       string
	runJS        bool
	timeout      time.Duration
	settle       time.Duration
	waitSelector string
	waitMs       int
	waitScript   string
	waitTimeout  time.Duration
	verbose      bool
}

// valueFlags lists the flags that take a value, so "-o out.json" moves as a
// pair when flags are reordered in front of the positional arguments.
var valueFlags = map[string]bool{
	"o": true, "i": true, "timeout": true, "settle": true, "format": true,
	"wait-selector": true, "wait-ms": true, "wait-script": true, "wait-timeout": true,
}

// reorderArgs moves flags (and their values) in front of the positional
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
	if len(pos) == 0 {
		return flags
	}
	return append(append(flags, "--"), pos...)
}

// parseArgs parses the command line into a config and validates it.
func parseArgs(args []string, stderr io.Writer) (*config, error) {
	fs := flag.NewFlagSet("asagao query", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := &config{output: "-", format: "json"}
	var inFlag string
	var js, nojs bool
	fs.StringVar(&inFlag, "i", "", "input file or URL (alternative to the positional input)")
	fs.StringVar(&c.output, "o", "-", "output path; - writes to stdout")
	fs.StringVar(&c.format, "format", "json", "output format: json, csv, tsv or html")
	fs.BoolVar(&js, "js", true, "run the page's JavaScript before querying (needs a build with the asagao_js tag)")
	fs.BoolVar(&nojs, "nojs", false, "do not run JavaScript; query the page as written")
	fs.DurationVar(&c.timeout, "timeout", 10*time.Second, "longest time to wait for scripts to finish; after it a warning is printed and the query continues")
	fs.DurationVar(&c.settle, "settle", 300*time.Millisecond, "the page counts as finished when no script job has run for this long")
	fs.StringVar(&c.waitSelector, "wait-selector", "", "wait until an element matching this CSS selector appears (replaces the default settle wait)")
	fs.IntVar(&c.waitMs, "wait-ms", 0, "wait this many milliseconds after load (or after -wait-selector / -wait-script) before querying (replaces the default settle wait)")
	fs.StringVar(&c.waitScript, "wait-script", "", "wait until this JavaScript expression evaluates to a truthy value (needs JavaScript; replaces the default settle wait)")
	fs.DurationVar(&c.waitTimeout, "wait-timeout", 0, "timeout for -wait-selector and -wait-script (default: -timeout)")
	fs.BoolVar(&c.verbose, "verbose", false, "print debug information to stderr: fetches, every JavaScript console message and a summary")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: asagao query [flags] selector [input]")
		fmt.Fprintln(stderr, "       asagao query [flags] -i input selector")
		fmt.Fprintln(stderr, "selector is a CSS selector with the same syntax as querySelector.")
		fmt.Fprintln(stderr, "input is a local HTML file or an http/https URL.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderArgs(args)); err != nil {
		return nil, err
	}
	pos := fs.Args()
	switch {
	case inFlag != "" && len(pos) == 1:
		c.selector, c.input = pos[0], inFlag
	case inFlag == "" && len(pos) == 2:
		c.selector, c.input = pos[0], pos[1]
	}
	if c.selector == "" || c.input == "" {
		fs.Usage()
		return nil, errors.New("a selector and exactly one input are required")
	}
	c.runJS = js && !nojs
	okFormat := false
	for _, f := range formats {
		if c.format == f {
			okFormat = true
			break
		}
	}
	if !okFormat {
		return nil, fmt.Errorf("-format must be one of %s", strings.Join(formats, ", "))
	}
	if err := c.waitOptions().Validate(c.runJS); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *config) waitOptions() browser.WaitOptions {
	return browser.WaitOptions{
		Selector:    c.waitSelector,
		Script:      c.waitScript,
		Delay:       time.Duration(c.waitMs) * time.Millisecond,
		WaitTimeout: c.waitTimeout,
		Timeout:     c.timeout,
		Settle:      c.settle,
	}
}

// Run executes "asagao query" with the arguments after the subcommand name
// and returns the exit code: 0 when the selector matched, 1 when it matched
// nothing (the JSON report is still written), 2 for a usage error.
func Run(args []string, stdout, stderr io.Writer) int {
	lg := clog.NewAuto(stderr)
	c, err := parseArgs(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		lg.Errorf("asagao query: %v\n", err)
		return exitUsage
	}
	matcher, ok := css.CompileSelector(c.selector)
	if !ok {
		lg.Errorf("asagao query: unsupported or invalid selector %q\n", c.selector)
		return exitUsage
	}
	start := time.Now()
	if c.verbose {
		lg.Debugf("input: %s\n", c.input)
	}
	rep, err := query(c, matcher, stderr)
	if err != nil {
		lg.Errorf("asagao query: %v\n", err)
		return exitUsage
	}
	data, err := formatReport(rep, c.format)
	if err != nil {
		lg.Errorf("asagao query: %v\n", err)
		return exitUsage
	}
	if c.output == "-" {
		if _, err := stdout.Write(data); err != nil {
			lg.Errorf("asagao query: %v\n", err)
			return exitUsage
		}
	} else if err := os.WriteFile(c.output, data, 0o644); err != nil {
		lg.Errorf("asagao query: %v\n", err)
		return exitUsage
	}
	if c.verbose {
		lg.Debugf("elapsed: %s\n", time.Since(start).Round(time.Millisecond))
	}
	lg.Infof("asagao query: %d match(es) for %q\n", rep.Count, c.selector)
	if rep.Count == 0 {
		return exitNoMatch
	}
	return exitOK
}

// box and match mirror internal/browser's shared query types.
type (
	box   = browser.QueryBox
	match = browser.QueryMatch
)

// report is the whole query result.
type report struct {
	Selector string  `json:"selector"`
	Input    string  `json:"input"`
	Count    int     `json:"count"`
	Matches  []match `json:"matches"`
}

// formatReport renders rep in the named format. parseArgs has already
// validated the name, so the default arm is unreachable in practice.
func formatReport(rep *report, format string) ([]byte, error) {
	switch format {
	case "json":
		return formatJSON(rep)
	case "csv":
		return formatDelimited(rep, ',')
	case "tsv":
		return formatDelimited(rep, '\t')
	case "html":
		return formatHTML(rep), nil
	}
	return nil, fmt.Errorf("unsupported format %q", format)
}

// formatJSON writes the report as indented JSON without escaping HTML,
// so the html field stays readable as tags ("<a href=...>") instead of
// "\u003ca ...\u003e". Go's json package escapes <, > and & by default.
func formatJSON(rep *report) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// columns are the flat fields the csv, tsv and html formats share, in
// order. The box is flattened into its five values; attributes are
// joined into one cell.
var columns = []string{
	"index", "tag", "id", "class", "attributes", "text", "html",
	"line", "path", "box_page", "box_x", "box_y", "box_width", "box_height",
}

// row flattens one match into the columns above. A missing box leaves
// the box cells empty.
func row(m match) []string {
	cells := []string{
		strconv.Itoa(m.Index), m.Tag, m.ID, m.Class, attributesText(m.Attributes),
		m.Text, m.HTML, strconv.Itoa(m.Line), m.Path,
		"", "", "", "", "",
	}
	if m.Box != nil {
		cells[9] = strconv.Itoa(m.Box.Page)
		cells[10] = formatNumber(m.Box.X)
		cells[11] = formatNumber(m.Box.Y)
		cells[12] = formatNumber(m.Box.Width)
		cells[13] = formatNumber(m.Box.Height)
	}
	return cells
}

// attributesText joins attributes as "key=value; key=value" in key
// order, so the flat formats stay deterministic.
func attributesText(attrs map[string]string) string {
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+attrs[k])
	}
	return strings.Join(parts, "; ")
}

// formatNumber prints a box coordinate without trailing zeros
// (6, 30.04, 18.41), matching the JSON report for layout-sized values.
func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// formatDelimited writes the header row and one row per match, quoting
// values that contain the delimiter, a quote or a newline (encoding/csv
// follows RFC 4180; with a tab delimiter the same quoting applies).
func formatDelimited(rep *report, comma rune) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = comma
	if err := w.Write(columns); err != nil {
		return nil, err
	}
	for _, m := range rep.Matches {
		if err := w.Write(row(m)); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// formatHTML writes a standalone HTML document: the selector, input and
// count, then the matches as a table with the same columns as csv/tsv.
// Every value is HTML-escaped, so a match's outer HTML shows as text in
// its cell instead of becoming live markup in the report page.
func formatHTML(rep *report) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>asagao query: %s</title>\n", html.EscapeString(rep.Selector))
	b.WriteString("<style>table{border-collapse:collapse}th,td{border:1px solid #999;padding:2px 6px;text-align:left;vertical-align:top}</style>\n</head>\n<body>\n")
	fmt.Fprintf(&b, "<h1>asagao query: %s</h1>\n", html.EscapeString(rep.Selector))
	fmt.Fprintf(&b, "<p>Input: %s<br>Count: %d</p>\n", html.EscapeString(rep.Input), rep.Count)
	b.WriteString("<table>\n<thead><tr>")
	for _, c := range columns {
		fmt.Fprintf(&b, "<th>%s</th>", html.EscapeString(c))
	}
	b.WriteString("</tr></thead>\n<tbody>\n")
	for _, m := range rep.Matches {
		b.WriteString("<tr>")
		for _, cell := range row(m) {
			fmt.Fprintf(&b, "<td>%s</td>", html.EscapeString(cell))
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody>\n</table>\n</body>\n</html>\n")
	return []byte(b.String())
}

// query loads the page, settles its scripts and collects the matches. The
// DOM walk and the layout run inside Session.Sync so a script job cannot
// change the tree meanwhile.
func query(c *config, matcher *css.Matcher, stderr io.Writer) (*report, error) {
	lg := clog.NewAuto(stderr)
	jsOn := c.runJS && scripting.New().Enabled()
	if jsOn {
		fmt.Fprintln(stderr, "JS: enabled")
	} else {
		fmt.Fprintln(stderr, "JS: disabled")
	}
	if c.waitScript != "" && !jsOn {
		return nil, errors.New("-wait-script requires a build with the asagao_js tag")
	}

	ctx, cancelTimeout := context.WithTimeout(context.Background(), c.timeout)
	defer cancelTimeout()

	var htmlPath string
	var dynamicMask func(string) string
	var pageURL *url.URL
	if isURL(c.input) {
		ld := newLoader(stderr)
		if c.verbose {
			ld.DebugLog = func(s string) { lg.Debugf("%s\n", s) }
		}
		defer netload.FlushPending(ld.Client)
		nd, err := ld.Load(ctx, netload.Request{
			URL: c.input,
			// Fetch every subresource for output completeness (Issue #386).
			MaxResources:   -1,
			MaxStylesheets: -1,
		})
		if err != nil {
			return nil, err
		}
		defer nd.Cleanup()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, f := range nd.Failed {
			lg.Errorf("RESOURCE FAILED %s\n", f)
		}
		for _, s := range nd.Skipped {
			lg.Warnf("RESOURCE SKIPPED %s\n", s)
		}
		htmlPath = nd.Path
		dynamicMask = nd.DynamicMask
		pageURL = nd.Base
	} else {
		htmlPath = c.input
	}

	// JavaScript console output: errors always, everything else with -verbose.
	onLog := clog.JSConsoleHandler(lg, c.verbose)
	parsed, err := giobackend.ParseFileAtContext(ctx, htmlPath, pageURL, c.runJS, onLog)
	if err != nil {
		return nil, err
	}
	defer parsed.Session.Close()
	stopInterrupt := context.AfterFunc(ctx, parsed.Session.Interrupt)
	defer stopInterrupt()
	parsed.Session.Sync(func() { parsed.Doc.DynamicMask = dynamicMask })
	defer giobackend.FlushStorage()
	if err := browser.WaitPageContext(ctx, parsed.Doc, parsed.Session, jsOn, c.waitOptions(), func(msg string) {
		lg.Warnf("warning: %s\n", msg)
	}); err != nil {
		return nil, err
	}

	rep := &report{Selector: c.selector, Input: c.input, Matches: []match{}}
	parsed.Session.Sync(func() {
		rep.Matches = browser.QueryParsed(renderer, parsed, matcher)
		rep.Count = len(rep.Matches)
	})
	parsed.Session.Close()
	return rep, nil
}

// renderer is shared across Run calls so the font set (and its system font
// index) is built once and reused, rather than rescanning font directories
// on every query.
var renderer = giobackend.NewRenderer()

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// newLoader builds the loader shared with the viewer. The
// implementation is shared in internal/browser (Issue #287).
func newLoader(stderr io.Writer) *netload.Loader {
	return browser.NewLoader(stderr)
}
