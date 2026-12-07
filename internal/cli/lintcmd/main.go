// Package lintcmd implements "asagao lint": it checks whether pages,
// stylesheets and SVG images can be shown correctly by asagao. Inputs are
// local files or http/https URLs. It prints the findings as text or JSON and
// returns exit code 1 when there is an error (or, with -strict, a warning), so
// it can gate a CI job. A rule configuration file (-config, or
// .asagaolint.json in the current directory) can turn rules off or change
// their severity.
package lintcmd

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/kujirahand/asagao-browser/internal/appconfig"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/lint"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
)

// Input kinds.
const (
	kindHTML = "html"
	kindCSS  = "css"
	kindSVG  = "svg"
)

// Exit codes.
const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
)

// Run executes "asagao lint" with the arguments after the subcommand name and
// returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, stdout, stderr)
}

// config is the parsed command line.
type config struct {
	format  string
	strict  bool
	cfgPath string
	inputs  []string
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
		if !strings.Contains(name, "=") && (name == "format" || name == "config") && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(append(flags, "--"), pos...)
}

// parseArgs parses the command line into a config and validates it.
func parseArgs(args []string, stderr io.Writer) (*config, error) {
	fs := flag.NewFlagSet("asagao lint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := &config{}
	fs.StringVar(&c.format, "format", "text", "output format: text or json")
	fs.BoolVar(&c.strict, "strict", false, "exit 1 on warnings too, not only on errors")
	fs.StringVar(&c.cfgPath, "config", "", "rule configuration file (default: .asagaolint.json in the current directory, when present)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: asagao lint [flags] input...")
		fmt.Fprintln(stderr, "input is a local .html, .css or .svg file or an http/https URL.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderArgs(args)); err != nil {
		return nil, err
	}
	if c.format != "text" && c.format != "json" {
		return nil, fmt.Errorf("unknown -format %q (want text or json)", c.format)
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return nil, errors.New("at least one input is required")
	}
	c.inputs = fs.Args()
	return c, nil
}

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// kindOf decides the input kind from the extension of the file name or URL
// path, and from the content when the extension says nothing.
func kindOf(input string, data []byte) string {
	p := input
	if isURL(input) {
		if u, err := url.Parse(input); err == nil {
			p = u.Path
		}
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(p))) {
	case ".html", ".htm":
		return kindHTML
	case ".css":
		return kindCSS
	case ".svg":
		return kindSVG
	}
	if svgimg.IsSVG(data) {
		return kindSVG
	}
	head := strings.ToLower(string(bytes.TrimSpace(data[:min(len(data), 2048)])))
	if strings.HasPrefix(head, "<") && (strings.Contains(head, "html") || strings.Contains(head, "doctype")) {
		return kindHTML
	}
	return kindCSS
}

// newLoader builds the loader the viewer uses: a persistent cookie jar and an
// HTTP cache, each dropped (with a notice) if its storage is unavailable.
func newLoader(stderr io.Writer) *netload.Loader {
	var c *http.Client
	p, err := netload.DefaultCookiePath()
	if err == nil {
		c, err = netload.NewPersistentClient(p)
	}
	if err != nil {
		clog.NewAuto(stderr).Warnf("cookie persistence disabled: %v\n", err)
		c = netload.NewClient()
	}
	dir, err := netload.DefaultCacheDir()
	if err == nil {
		err = netload.WithCache(c, dir)
	}
	if err != nil {
		clog.NewAuto(stderr).Warnf("http cache disabled: %v\n", err)
	}
	ua, err := appconfig.ResolveUserAgent()
	if err != nil {
		clog.NewAuto(stderr).Warnf("user agent configuration: %v\n", err)
		ua = ""
	}
	lang, err := appconfig.ResolveLocaleLanguage()
	if err != nil {
		fmt.Fprintf(stderr, "locale configuration: %v\n", err)
		lang = ""
	}
	return &netload.Loader{Client: c, UserAgent: ua, AcceptLanguage: scripting.AcceptLanguageHeader(scripting.ResolveLanguages(lang))}
}

// loadFinding is the error for an input that could not be read.
func loadFinding(input string, err error) lint.Finding {
	return lint.Finding{File: input, Severity: lint.SeverityError, Code: "load", Message: err.Error(), Count: 1}
}

// lintInput reads one input and checks it. ld is created on first use.
func lintInput(input string, ld func() *netload.Loader) []lint.Finding {
	readPath := input
	if isURL(input) {
		nd, err := ld().Load(context.Background(), netload.Request{URL: input})
		if err != nil {
			return []lint.Finding{loadFinding(input, err)}
		}
		defer nd.Cleanup()
		readPath = nd.Path
	}
	data, err := os.ReadFile(readPath)
	if err != nil {
		return []lint.Finding{loadFinding(input, err)}
	}
	switch kindOf(input, data) {
	case kindCSS:
		return lint.CheckCSS(input, string(data))
	case kindSVG:
		return lint.CheckSVG(input, data)
	}
	return lint.CheckHTML(input, data, filepath.Dir(readPath))
}

// count returns the number of error and warning findings.
func count(fs []lint.Finding) (errs, warns int) {
	for _, f := range fs {
		if f.Severity == lint.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	return
}

// exitCode is 1 when there is an error, or a warning under strict.
func exitCode(errs, warns int, strict bool) int {
	if errs > 0 || (strict && warns > 0) {
		return exitFindings
	}
	return exitOK
}

// writeText prints one line per finding: "file[:line]: severity code message",
// with " (xN)" when the finding occurred more than once.
func writeText(w io.Writer, fs []lint.Finding) {
	for _, f := range fs {
		loc := f.File
		if f.Line > 0 {
			loc = fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		fmt.Fprintf(w, "%s: %s %s %s", loc, f.Severity, f.Code, f.Message)
		if f.Count >= 2 {
			fmt.Fprintf(w, " (x%d)", f.Count)
		}
		fmt.Fprintln(w)
	}
}

// writeJSON prints {"findings":[...],"errors":E,"warnings":W}.
func writeJSON(w io.Writer, fs []lint.Finding, errs, warns int) error {
	if fs == nil {
		fs = []lint.Finding{}
	}
	return json.NewEncoder(w).Encode(struct {
		Findings []lint.Finding `json:"findings"`
		Errors   int            `json:"errors"`
		Warnings int            `json:"warnings"`
	}{fs, errs, warns})
}

// run lints the inputs and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	lg := clog.NewAuto(stderr)
	c, err := parseArgs(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		lg.Errorf("asagao lint: %v\n", err)
		return exitUsage
	}
	cfg, cfgName, err := loadRuleConfig(c.cfgPath)
	if err != nil {
		lg.Errorf("asagao lint: %v\n", err)
		return exitUsage
	}
	if cfgName != "" {
		fmt.Fprintf(stderr, "asagao lint: config %s\n", cfgName)
	}
	var loader *netload.Loader
	getLoader := func() *netload.Loader {
		if loader == nil {
			loader = newLoader(stderr)
		}
		return loader
	}
	var all []lint.Finding
	for _, in := range c.inputs {
		all = append(all, lintInput(in, getLoader)...)
	}
	if loader != nil {
		netload.FlushPending(loader.Client)
	}
	all = cfg.Apply(all)
	errs, warns := count(all)
	if c.format == "json" {
		if err := writeJSON(stdout, all, errs, warns); err != nil {
			lg.Errorf("asagao lint: %v\n", err)
			return exitFindings
		}
	} else {
		writeText(stdout, all)
		fmt.Fprintf(stderr, "asagao lint: %d errors, %d warnings\n", errs, warns)
	}
	return exitCode(errs, warns, c.strict || cfg.Strict)
}

// loadRuleConfig reads the -config file, or .asagaolint.json in the
// current directory when one exists and no file was named. A named
// file that cannot be read or parsed is an error; a missing default
// file is not. The second result is the file used, "" for none.
func loadRuleConfig(path string) (lint.Config, string, error) {
	if path == "" {
		if _, err := os.Stat(".asagaolint.json"); err != nil {
			if os.IsNotExist(err) {
				return lint.Config{}, "", nil
			}
			return lint.Config{}, "", err
		}
		path = ".asagaolint.json"
	}
	cfg, err := lint.LoadConfig(path)
	if err != nil {
		return lint.Config{}, "", err
	}
	return cfg, path, nil
}
