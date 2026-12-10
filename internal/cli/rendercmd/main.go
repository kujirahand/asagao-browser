// Package rendercmd implements the headless "asagao render" command: it loads
// a page (a local file or an http/https URL), runs its JavaScript, lets the
// page settle, and writes the result as a PNG or SVG picture, a text or JSON
// dump of the drawing items, the DOM after the scripts ran, or the page's
// structured metadata (title, Open Graph, JSON-LD, ...) as JSON. The caller
// can also inject their own JavaScript with -script / -script-file, which
// runs in the page after it settles and before the result is written.
// It needs no window: it uses the same loader, script engine and layout
// as the viewer, so build with -tags asagao_js to get JavaScript (without
// the tag it renders the page as the scripts left it, that is, untouched).
// -nojs skips the scripts even in a JavaScript build.
package rendercmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/htmlmd"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/pagemeta"
	"github.com/kujirahand/asagao-browser/internal/raster"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// pollInterval is how often the settle loop looks at the script job counter.
const pollInterval = 50 * time.Millisecond

// valueFlags lists the flags that take a value, so "-o out.png" moves as a
// pair when flags are reordered in front of the input.
var valueFlags = map[string]bool{
	"o": true, "i": true, "format": true, "timeout": true, "settle": true,
	"wait-selector": true, "wait-ms": true, "wait-script": true, "wait-timeout": true,
	"scale": true, "svg-text": true, "cpuprofile": true, "script": true, "script-file": true,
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
		// No separator: a trailing value flag must fail with
		// "flag needs an argument" instead of eating the "--".
		return flags
	}
	return append(append(flags, "--"), pos...)
}

// config is the parsed command line.
type config struct {
	input        string
	output       string
	format       string
	timeout      time.Duration
	settle       time.Duration
	waitSelector string
	waitMs       int
	waitScript   string
	waitTimeout  time.Duration
	scale        float64
	svgText      string
	debug        bool
	runJS        bool
	verbose      bool
	profile      bool
	// cpuProfile is the -cpuprofile file; empty means no CPU profile.
	cpuProfile string
	scripts    []userScript

	// prof is the load-breakdown recorder, created by run when
	// profile is set (Issue #627). Nil means profiling is off and
	// nothing is measured or printed.
	prof *loadprofile.Recorder
}

// userScript is one piece of code given with -script or -script-file,
// kept in command-line order across both flags.
type userScript struct {
	name   string // "-script #1" for inline code, the path for -script-file
	source string
}

// scriptFlag collects -script values into the shared ordered list.
type scriptFlag struct {
	list  *[]userScript
	count int
}

func (f *scriptFlag) String() string { return "" }

func (f *scriptFlag) Set(v string) error {
	f.count++
	*f.list = append(*f.list, userScript{name: fmt.Sprintf("-script #%d", f.count), source: v})
	return nil
}

// scriptFileFlag collects -script-file values into the shared ordered
// list, reading each file as its flag is parsed.
type scriptFileFlag struct {
	list *[]userScript
}

func (f *scriptFileFlag) String() string { return "" }

func (f *scriptFileFlag) Set(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	*f.list = append(*f.list, userScript{name: path, source: string(b)})
	return nil
}

// Run executes "asagao render" with the arguments after the subcommand name
// and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if err := run(args, stdout, stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		clog.NewAuto(stderr).Errorf("asagao render: %v\n", err)
		return 1
	}
	return 0
}

// parseArgs parses the command line into a config and validates it.
func parseArgs(args []string, stderr io.Writer) (*config, error) {
	fs := flag.NewFlagSet("asagao render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := &config{}
	var inFlag string
	var js, nojs bool
	fs.StringVar(&inFlag, "i", "", "input file or URL (alternative to the positional input)")
	fs.BoolVar(&js, "js", true, "run the page's JavaScript (needs a build with the asagao_js tag)")
	fs.BoolVar(&nojs, "nojs", false, "do not run JavaScript and do not wait for the page to settle")
	fs.StringVar(&c.output, "o", "", "output path; - writes to stdout (default: the input name with the format's extension). Multi-page png/svg writes name-1.png, name-2.png, ...")
	fs.StringVar(&c.format, "format", "", "output format: png, svg, text, dom, json, structured (page metadata as JSON) or markdown (page body as Markdown) (default: from the -o extension, otherwise png)")
	fs.DurationVar(&c.timeout, "timeout", 10*time.Second, "time budget for loading and script settling (fetch, scripts, settle, and rendering); if scripts are still running at the deadline, a warning is printed and rendering continues")
	fs.DurationVar(&c.settle, "settle", 300*time.Millisecond, "the page counts as finished when no script job has run for this long")
	fs.StringVar(&c.waitSelector, "wait-selector", "", "wait until an element matching this CSS selector appears (replaces the default settle wait)")
	fs.IntVar(&c.waitMs, "wait-ms", 0, "wait this many milliseconds after load (or after -wait-selector / -wait-script) before rendering (replaces the default settle wait)")
	fs.StringVar(&c.waitScript, "wait-script", "", "wait until this JavaScript expression evaluates to a truthy value (needs JavaScript; replaces the default settle wait)")
	fs.DurationVar(&c.waitTimeout, "wait-timeout", 0, "timeout for -wait-selector and -wait-script (default: -timeout)")
	fs.Float64Var(&c.scale, "scale", 2, "PNG scale relative to 72-dpi points (2 = 144 dpi)")
	fs.StringVar(&c.svgText, "svg-text", svgout.TextModeText, "how SVG writes text: text (<text> elements) or outline (glyph paths)")
	fs.BoolVar(&c.debug, "debug", false, "svg: wrap each item in <g data-item-index data-item-type>; json/text: add details such as the form control of an item")
	fs.BoolVar(&c.verbose, "verbose", false, "print debug information to stderr: input, format and output, fetches, every JavaScript console message, a warning summary and the elapsed time")
	fs.BoolVar(&c.profile, "profile", false, "print a load-time breakdown to stderr (fetch, parse, CSS, script, layout and paint, with text-measurement and image-decode subtotals) so the slowest phase is visible (Issue #627)")
	fs.StringVar(&c.cpuProfile, "cpuprofile", "", "write a Go CPU profile (runtime/pprof) to this file; read it with go tool pprof. SIGINT/SIGTERM stop the profile and keep the file (Issue #658)")
	fs.Var(&scriptFlag{list: &c.scripts}, "script", "JavaScript code to run in the page after it settles, before rendering; repeatable, runs in the order given (needs JavaScript)")
	fs.Var(&scriptFileFlag{list: &c.scripts}, "script-file", "file with JavaScript code to run in the page, like -script; repeatable, runs in the order given (needs JavaScript)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: asagao render [flags] input")
		fmt.Fprintln(stderr, "       asagao render [flags] -i input")
		fmt.Fprintln(stderr, "input is a local HTML (or Markdown) file or an http/https URL.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderArgs(args)); err != nil {
		return nil, err
	}
	switch {
	case inFlag != "" && fs.NArg() > 0:
		fs.Usage()
		return nil, errors.New("give the input either with -i or as an argument, not both")
	case inFlag != "":
		c.input = inFlag
	case fs.NArg() == 1:
		c.input = fs.Arg(0)
	default:
		fs.Usage()
		return nil, errors.New("exactly one input is required")
	}
	c.runJS = js && !nojs
	if len(c.scripts) > 0 && !c.runJS {
		return nil, errors.New("-script and -script-file require JavaScript: do not pass -nojs or -js=false")
	}
	f, err := resolveFormat(c.format, c.output)
	if err != nil {
		return nil, err
	}
	c.format = f
	if c.svgText != svgout.TextModeText && c.svgText != svgout.TextModeOutline {
		return nil, fmt.Errorf("unknown -svg-text %q (want text or outline)", c.svgText)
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

// resolveFormat decides the output format: an explicit -format wins; without
// one the -o extension decides, and the default is png.
func resolveFormat(format, output string) (string, error) {
	switch format {
	case "png", "svg", "text", "dom", "json", "structured", "markdown":
		return format, nil
	case "md":
		return "markdown", nil
	case "":
		switch strings.ToLower(filepath.Ext(output)) {
		case ".svg":
			return "svg", nil
		case ".txt":
			return "text", nil
		case ".html", ".htm":
			return "dom", nil
		case ".json":
			return "json", nil
		case ".md", ".markdown":
			return "markdown", nil
		}
		return "png", nil
	default:
		return "", fmt.Errorf("unknown -format %q (want png, svg, text, dom, json, structured or markdown)", format)
	}
}

// formatExt is the file extension of an output format.
func formatExt(format string) string {
	switch format {
	case "text":
		return ".txt"
	case "dom":
		// Not plain .html: the default name must never be the input itself.
		return ".dom.html"
	case "structured":
		return ".structured.json"
	case "markdown":
		return ".md"
	default:
		return "." + format
	}
}

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// defaultOutput names the output when -o is absent: a file input keeps its
// path with the extension swapped, a URL uses its last path segment in the
// current directory.
func defaultOutput(input, format string) string {
	ext := formatExt(format)
	if isURL(input) {
		name := "index"
		if u, err := url.Parse(input); err == nil {
			if b := path.Base(u.Path); b != "" && b != "/" && b != "." {
				name = strings.TrimSuffix(b, path.Ext(b))
			}
		}
		return name + ext
	}
	out := strings.TrimSuffix(input, filepath.Ext(input)) + ext
	if format == "markdown" && strings.EqualFold(out, input) {
		// A Markdown input rendered to Markdown would overwrite
		// itself; write <name>.page.md instead (Issue #649).
		out = strings.TrimSuffix(input, filepath.Ext(input)) + ".page" + ext
	}
	return out
}

// newLoader builds the loader the viewer uses. The implementation is
// shared in internal/browser (Issue #287).
func newLoader(stderr io.Writer) *netload.Loader {
	return browser.NewLoader(stderr)
}

// waitSettle blocks until the page is done running scripts. The
// implementation is shared in internal/browser (Issue #287).
func waitSettle(jobsDone func() int64, timeout, settle time.Duration, warn func(string)) {
	browser.WaitSettle(jobsDone, timeout, settle, warn)
}

func run(args []string, stdout, stderr io.Writer) error {
	c, err := parseArgs(args, stderr)
	if err != nil {
		return err
	}
	if c.output == "" {
		c.output = defaultOutput(c.input, c.format)
	}
	lg := clog.NewAuto(stderr)
	start := time.Now()
	stopCPU := func() {}
	if c.cpuProfile != "" {
		// Opt-in CPU profile (Issue #658).
		stop, err := startCPUProfile(c.cpuProfile)
		if err != nil {
			return err
		}
		stopCPU = stop
	}
	if c.profile {
		// Opt-in load profiling (Issue #627): install the recorder so
		// the deep call sites (parse, layout, text, image) can report,
		// and print the breakdown when the run ends, however it ends.
		c.prof = loadprofile.New()
		loadprofile.SetActive(c.prof)
		defer loadprofile.SetActive(nil)
		defer func() { c.prof.Report(stderr, time.Since(start)) }()
	}
	// Registered after the recorder's defers so, in LIFO order, the CPU
	// profile stops before the load breakdown is written, as on a signal.
	defer stopCPU()
	if c.cpuProfile != "" || c.profile {
		// A run that is cut off by SIGINT/SIGTERM still leaves its
		// profiles behind (Issue #658).
		cancel := exitOnSignal(stderr, func() {
			stopCPU()
			if c.prof != nil {
				c.prof.Report(stderr, time.Since(start))
			}
		})
		defer cancel()
	}
	jsOn := c.runJS && scripting.New().Enabled()
	if jsOn {
		fmt.Fprintln(stderr, "JS: enabled")
	} else {
		fmt.Fprintln(stderr, "JS: disabled")
	}
	if c.verbose {
		lg.Debugf("input: %s\nformat: %s\noutput: %s\n", c.input, c.format, c.output)
	}
	if len(c.scripts) > 0 && !jsOn {
		return errors.New("-script and -script-file require a build with the asagao_js tag")
	}
	if c.waitScript != "" && !jsOn {
		return errors.New("-wait-script requires a build with the asagao_js tag")
	}

	// warnings collects the settle warnings for the -verbose summary.
	var warnings []string
	warn := func(msg string) {
		warnings = append(warnings, msg)
		lg.Warnf("warning: %s\n", msg)
	}
	if c.verbose {
		defer func() {
			lg.Debugf("settle warnings: %d\n", len(warnings))
			for _, w := range warnings {
				lg.Debugf("  %s\n", w)
			}
			lg.Debugf("elapsed: %s\n", time.Since(start).Round(time.Millisecond))
		}()
	}

	ctx, cancelTimeout := context.WithTimeout(context.Background(), c.timeout)
	defer cancelTimeout()

	var htmlPath string
	var dynamicMask func(string) string
	var pageURL *url.URL
	var origins map[string]string
	if isURL(c.input) {
		ld := newLoader(stderr)
		if c.verbose {
			ld.DebugLog = func(s string) { lg.Debugf("%s\n", s) }
		}
		defer netload.FlushPending(ld.Client)
		var fetchStart time.Time
		if c.prof != nil {
			fetchStart = time.Now()
		}
		nd, err := ld.Load(ctx, netload.Request{
			URL: c.input,
			// Fetch every subresource for output completeness (Issue #386).
			MaxResources:   -1,
			MaxStylesheets: -1,
		})
		if c.prof != nil {
			c.prof.AddExclusive(loadprofile.PhaseFetch, time.Since(fetchStart))
		}
		if err != nil {
			return err
		}
		defer nd.Cleanup()
		if err := ctx.Err(); err != nil {
			return err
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
		origins = nd.Origins
	} else {
		htmlPath = c.input
	}

	// JavaScript console output: errors always, everything else with -verbose.
	onLog := clog.JSConsoleHandler(lg, c.verbose)
	parsed, err := giobackend.ParseFileAtContext(ctx, htmlPath, pageURL, c.runJS, onLog)
	if err != nil {
		return err
	}
	defer parsed.Session.Close()
	stopInterrupt := context.AfterFunc(ctx, parsed.Session.Interrupt)
	defer stopInterrupt()
	defer giobackend.FlushStorage()
	waitOpts := c.waitOptions()
	if jsOn || waitOpts.HasExplicitWait() {
		// The settle / explicit wait is charged to the script phase:
		// the time is spent waiting for script jobs (timers, fetches)
		// or the requested wait condition.
		var settleStart time.Time
		if c.prof != nil {
			settleStart = time.Now()
		}
		err := browser.WaitPageContext(ctx, parsed.Doc, parsed.Session, jsOn, waitOpts, warn)
		if c.prof != nil {
			d := time.Since(settleStart)
			c.prof.AddExclusive(loadprofile.PhaseScript, d)
			c.prof.AddSub(loadprofile.PhaseSettle, d)
		}
		if err != nil {
			return err
		}
	}

	if len(c.scripts) > 0 {
		// User scripts (-script / -script-file) and the settle waits
		// they trigger are script time too.
		if err := c.runUserScripts(ctx, parsed, warn, lg); err != nil {
			return err
		}
	}

	// When scripts hit -timeout in the default settle mode, the documented
	// contract is to warn and render the page as it is rather than failing
	// the render phase with DeadlineExceeded. When scripts finished within
	// the budget (or JS is off), keep propagating ctx into layout and paint
	// so -timeout bounds the entire pipeline (Issue #706).
	scriptTimedOut := jsOn && !waitOpts.HasExplicitWait() && ctx.Err() != nil
	renderCtx := ctx
	if scriptTimedOut {
		renderCtx = context.Background()
	} else if err := ctx.Err(); err != nil {
		return err
	}

	files, err := render(renderCtx, parsed, c, pageURL, origins, dynamicMask)
	if err != nil {
		return err
	}
	return writeFiles(c.output, formatExt(c.format), c.format == "png" || c.format == "svg", files, stdout)
}

// runUserScripts runs the -script / -script-file code in the page, in
// command-line order, letting the page settle after each one, and
// charges the whole block to the script phase when profiling.
func (c *config) runUserScripts(ctx context.Context, parsed *giobackend.Parsed, warn func(string), lg *clog.Logger) error {
	var start time.Time
	if c.prof != nil {
		start = time.Now()
		defer func() { c.prof.AddExclusive(loadprofile.PhaseScript, time.Since(start)) }()
	}
	var last string
	var has bool
	for _, sc := range c.scripts {
		if err := ctx.Err(); err != nil {
			return err
		}
		v, h, err := parsed.Session.Eval(sc.source, sc.name)
		if err != nil {
			return fmt.Errorf("%s: %w", sc.name, err)
		}
		last, has = v, h
		// The injected code may have started timers or fetches:
		// let the page settle again before rendering.
		browser.WaitSettleSession(ctx, parsed.Session, c.timeout, c.settle, warn)
	}
	if has {
		lg.Infof("SCRIPT RESULT %s\n", last)
	}
	return nil
}

// openDetails sets the open attribute on every <details> under n.
func openDetails(n *dom.Node) {
	if n == nil {
		return
	}
	if n.Tag == "details" {
		if n.Attr == nil {
			n.Attr = map[string]string{}
		}
		n.Attr["open"] = ""
	}
	for _, ch := range n.Children {
		openDetails(ch)
	}
}

func closeSession(s *scripting.Session, prof *loadprofile.Recorder) {
	if prof == nil {
		s.Close()
		return
	}
	start := time.Now()
	s.Close()
	prof.AddCount("script.closeWaitMs", time.Since(start).Milliseconds())
}

// render produces the output documents for the page: one per page for png and
// svg, a single one for the other formats. The DOM and the layout are read
// inside Session.Sync so a script job cannot change the tree meanwhile.
func render(ctx context.Context, p *giobackend.Parsed, c *config, pageURL *url.URL, origins map[string]string, dynamicMask func(string) string) ([][]byte, error) {
	if err := ctx.Err(); err != nil {
		closeSession(p.Session, c.prof)
		return nil, err
	}
	if c.format == "dom" {
		var out string
		p.Session.Sync(func() { out = dumpDOM(p.Doc) })
		closeSession(p.Session, c.prof)
		return [][]byte{[]byte(out)}, nil
	}
	if c.format == "structured" {
		var meta *pagemeta.Meta
		p.Session.Sync(func() {
			meta = pagemeta.Extract(p.Doc, pagemeta.Options{
				Resolve:       newResolver(p.Doc, pageURL),
				ScriptsInTree: scripting.New().Enabled(),
				URL:           pageURLString(pageURL),
			})
		})
		closeSession(p.Session, c.prof)
		data, err := encodeStructured(meta)
		if err != nil {
			return nil, err
		}
		return [][]byte{data}, nil
	}
	if c.format == "markdown" {
		var md string
		var styleErr error
		p.Session.Sync(func() {
			// Collapsed <details> content is still part of the document, so
			// style it as open. The page is discarded after this.
			openDetails(p.Doc.Body)
			var styles *css.Computed
			if styles, styleErr = giobackend.ComputeStyles(p); styleErr != nil {
				return
			}
			md = htmlmd.Convert(p.Doc, htmlmd.Options{
				Resolve: newResolverWithOrigins(p.Doc, pageURL, origins),
				// -nojs means the page ran without scripts, so
				// <noscript> content is part of the page.
				ScriptingEnabled: c.runJS && scripting.New().Enabled(),
				Styles:           styles,
			})
		})
		closeSession(p.Session, c.prof)
		if styleErr != nil {
			return nil, styleErr
		}
		return [][]byte{[]byte(md)}, nil
	}
	r := giobackend.NewRenderer()
	var pages []*layout.Page
	var err error
	var syncStart time.Time
	if c.prof != nil {
		syncStart = time.Now()
	}
	p.Session.Sync(func() {
		if c.prof != nil {
			w := time.Since(syncStart)
			c.prof.AddCount("script.syncWaitMs", w.Milliseconds())
			c.prof.AddExclusive(loadprofile.PhaseScript, w)
		}
		if err = ctx.Err(); err != nil {
			return
		}
		p.Doc.DynamicMask = dynamicMask
		pages, err = r.LayoutPages(p)
		if err != nil || c.format != "png" {
			return
		}
		if err = ctx.Err(); err != nil {
			return
		}
		// A continuous page taller than the raster bitmap limits is
		// re-laid out in bands, so a long page still renders as a
		// stack of PNG files instead of failing (Issue #356).
		for _, pg := range pages {
			if band := raster.BandHeight(pg.Width, c.scale); band > 0 && pg.Height > band {
				pages, err = r.LayoutPagesBanded(p, band)
				return
			}
		}
	})
	// The layout is final: stop the script loop before encoding. The dump
	// and SVG paths read DOM nodes through item Control fields, and a
	// timer that fires late must not mutate them concurrently. Close is
	// idempotent; run's defer calls it again.
	closeSession(p.Session, c.prof)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Paint is recorded gross, like layout: the image sub phase that
	// runs inside the encoders is its breakdown, not a deduction
	// (Issue #627).
	var paintStart time.Time
	if c.prof != nil {
		paintStart = time.Now()
	}
	recordPaint := func() {
		if c.prof != nil {
			c.prof.AddExclusive(loadprofile.PhasePaint, time.Since(paintStart))
		}
	}
	switch c.format {
	case "text":
		defer recordPaint()
		return [][]byte{[]byte(dumpText(pages, c.debug))}, nil
	case "json":
		defer recordPaint()
		data, err := dumpJSON(pages, c.debug)
		if err != nil {
			return nil, err
		}
		return [][]byte{data}, nil
	}
	fonts, err := r.Fonts()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.format == "svg" {
		defer recordPaint()
		return svgout.Render(pages, fonts, p.BaseDir, false, svgout.Options{TextMode: c.svgText, Debug: c.debug})
	}
	defer recordPaint()
	// The limits are checked for the whole document up front; the runs
	// below are then drawn one after another in page order.
	if err := raster.CheckPages(pages, c.scale); err != nil {
		return nil, err
	}
	var out [][]byte
	for i := 0; i < len(pages); {
		if bandedPage(pages[i], c.scale) {
			data, err := renderBandedPNG(ctx, pages[i], fonts, p.BaseDir, c.scale)
			if err != nil {
				return nil, err
			}
			out = append(out, data)
			i++
			continue
		}
		// A run of ordinary pages keeps the concurrent RenderEach path.
		j := i
		for j < len(pages) && !bandedPage(pages[j], c.scale) {
			j++
		}
		err = raster.RenderEach(pages[i:j], fonts, p.BaseDir, false, c.scale, func(img *image.NRGBA) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				return err
			}
			out = append(out, buf.Bytes())
			return nil
		})
		if err != nil {
			return nil, err
		}
		i = j
	}
	return out, nil
}

// bandedPagePixels is the page size in pixels above which a page is
// drawn and encoded in bands, and bandPixels the size of one band. The
// banded path exists to cap the bitmap of near-limit pages (the page
// cap is 50M pixels, a 200MB bitmap); it is slower per pixel than the
// whole-page path — the streaming encoder writes 4 bytes per pixel
// where png.Encode uses 3 for opaque pages, and items are reprocessed
// per band — so ordinary tall pages stay on the whole-page path.
const (
	bandedPagePixels = 32 * 1024 * 1024
	bandPixels       = 4 * 1024 * 1024
)

// bandedPage reports whether p is large enough to draw in bands.
func bandedPage(p *layout.Page, scale float64) bool {
	return raster.PagePixelWidth(p, scale)*raster.PagePixelHeight(p, scale) > bandedPagePixels
}

// renderBandedPNG draws one tall page band by band into a streaming PNG
// encoder, so the full page bitmap is never allocated (Issue #705).
func renderBandedPNG(ctx context.Context, pg *layout.Page, fonts *text.FontSet, baseDir string, scale float64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	var enc *raster.PNGStreamEncoder
	err := raster.RenderEachBanded([]*layout.Page{pg}, fonts, baseDir, false, scale, bandPixels, func(_ int, band *image.NRGBA) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if enc == nil {
			var err error
			enc, err = raster.NewPNGStreamEncoder(&buf, band.Bounds().Dx(), raster.PagePixelHeight(pg, scale))
			if err != nil {
				return err
			}
		}
		return enc.WriteBand(band)
	})
	if err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pageURLString is the page URL for the structured output; "" for a file.
func pageURLString(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.String()
}

// newResolver returns the function that makes a reference in the page
// absolute. The base is the page URL, moved by <base href> when there is
// one. Only an http/https base resolves; a file input (nil pageURL) or any
// failure leaves the reference as written.
func newResolver(doc *dom.Document, pageURL *url.URL) func(string) string {
	var base *url.URL
	if pageURL != nil {
		base = pageURL
		if bh := doc.BaseHref(); bh != "" {
			if b, err := pageURL.Parse(bh); err == nil {
				base = b
			}
		}
		if base.Scheme != "http" && base.Scheme != "https" {
			base = nil
		}
	}
	return func(ref string) string {
		ref = strings.TrimSpace(ref)
		if ref == "" || base == nil {
			return ref
		}
		u, err := base.Parse(ref)
		if err != nil {
			return ref
		}
		return u.String()
	}
}

// newResolverWithOrigins is newResolver with the netload origins map
// consulted first: a reference that names a localized file resolves to
// the URL the file was downloaded from (Issue #649).
func newResolverWithOrigins(doc *dom.Document, pageURL *url.URL, origins map[string]string) func(string) string {
	base := newResolver(doc, pageURL)
	return func(ref string) string {
		if orig, ok := origins[strings.TrimSpace(ref)]; ok {
			return orig
		}
		return base(ref)
	}
}

// encodeStructured writes the metadata as indented JSON with a trailing
// newline and without HTML escaping.
func encodeStructured(m *pagemeta.Meta) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// dumpDOM returns the document's DOM, scripts' changes included, as HTML from
// the root element. Like the rest of the engine's tree it has no <style>
// elements (their text lives in Document.Sheets) and no comment nodes;
// <script> elements do remain.
func dumpDOM(doc *dom.Document) string {
	return "<!DOCTYPE html>\n" + dom.Serialize(dom.RootOf(doc.Body)) + "\n"
}

// pagePaths returns the file names for n pages: output with its extension
// replaced by ext for a single page, or with -1, -2, ... before ext for
// several.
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

// writeFiles writes the documents. A paged format (png, svg) goes to the
// pagePaths names, with output's extension replaced by ext; any other format
// is one document written to output as named. "-" means stdout and takes only
// a single document. Nothing is written for an empty list.
func writeFiles(output, ext string, paged bool, files [][]byte, stdout io.Writer) error {
	if len(files) == 0 {
		return errors.New("the page produced no output")
	}
	if output == "-" {
		if len(files) != 1 {
			return fmt.Errorf("cannot write %d pages to stdout; use -o with a file name", len(files))
		}
		_, err := stdout.Write(files[0])
		return err
	}
	if !paged {
		return os.WriteFile(output, files[0], 0o644)
	}
	for i, p := range pagePaths(output, ext, len(files)) {
		if err := os.WriteFile(p, files[i], 0o644); err != nil {
			return err
		}
	}
	return nil
}
