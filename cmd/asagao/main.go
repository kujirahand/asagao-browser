// Command asagao is the single entry point of asagao-browser: the browser
// window, the headless renderer / converter and the compatibility linter.
//
//	asagao browser [URL|file]     open the browser window
//	asagao render [flags] input   render to png / svg / text / dom / json / pdf
//	asagao lint [flags] input...  check compatibility of HTML / CSS / SVG
//	asagao query [flags] selector input   extract elements as JSON
//
// "asagao URL|file" is a shortcut for "asagao browser URL|file".
//
// Build with -tags 'novulkan browser asagao_js' for the full command. Without
// the browser tag "asagao browser" reports that it is not included; without
// asagao_js pages are rendered without running their scripts.
package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/cli/lintcmd"
	"github.com/kujirahand/html2pdf-go/internal/cli/querycmd"
	"github.com/kujirahand/html2pdf-go/internal/viewer"
)

// version is stamped at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes.
const (
	exitOK    = 0
	exitUsage = 2
)

// action is what the command line asks for.
type action int

const (
	actHelp    action = iota // explicit help: usage on stdout, exit 0
	actNoArgs                // no arguments: usage on stderr, exit 2
	actVersion               // print the version
	actLint                  // asagao lint ...
	actQuery                 // asagao query ...
	actRender                // asagao render ...
	actBrowser               // asagao browser ... (or the shortcut)
	actUnknown               // unknown subcommand: usage on stderr, exit 2
)

// routed is the result of route: what to do and with which arguments.
type routed struct {
	act  action
	args []string
}

const usageText = `usage: asagao <command> [arguments]

commands:
  browser [URL|file]       open the browser window
  render [flags] input     render a page headlessly (png, svg, text, dom, json) or convert it (pdf)
  lint [flags] input...    check whether pages, stylesheets and SVG images display correctly
  query [flags] selector input   print the elements a CSS selector matches, as JSON
  version                  print the version
  help                     print this help

shortcut:
  asagao URL|file          same as: asagao browser URL|file

run "asagao render -h", "asagao lint -h" or "asagao query -h" for the flags of a command.
`

func main() {
	args := os.Args[1:]
	// The browser needs the main goroutine (Gio's app.Main) and ends the
	// process itself, so it is started here rather than inside run.
	if r := route(args); r.act == actBrowser {
		if err := viewer.Run(r.args); err != nil {
			fmt.Fprintf(os.Stderr, "asagao: %v\n", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(run(args, os.Stdout, os.Stderr))
}

// route decides what the command line asks for. It looks at the file system
// only to recognise the shortcut "asagao file".
func route(args []string) routed {
	if len(args) == 0 {
		return routed{act: actNoArgs}
	}
	switch first := args[0]; first {
	case "help", "-h", "-help", "--help":
		return routed{act: actHelp}
	case "version", "-version", "--version":
		return routed{act: actVersion}
	case "lint":
		return routed{act: actLint, args: args[1:]}
	case "query":
		return routed{act: actQuery, args: args[1:]}
	case "render":
		return routed{act: actRender, args: args[1:]}
	case "browser":
		return routed{act: actBrowser, args: args[1:]}
	default:
		if isShortcutTarget(first) {
			return routed{act: actBrowser, args: args}
		}
	}
	return routed{act: actUnknown, args: args}
}

// isShortcutTarget reports whether s names a page to open: an http/https URL,
// an existing file, or a path that looks like an HTML or Markdown document.
func isShortcutTarget(s string) bool {
	if isURL(s) {
		return true
	}
	if st, err := os.Stat(s); err == nil && !st.IsDir() {
		return true
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(s))) {
	case ".html", ".htm", ".md":
		return true
	}
	return false
}

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// run executes every command except the browser window (see main) and returns
// the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	r := route(args)
	switch r.act {
	case actHelp:
		fmt.Fprint(stdout, usageText)
		return exitOK
	case actNoArgs:
		fmt.Fprint(stderr, usageText)
		return exitUsage
	case actVersion:
		fmt.Fprintln(stdout, "asagao "+version)
		return exitOK
	case actLint:
		return lintcmd.Run(r.args, stdout, stderr)
	case actQuery:
		return querycmd.Run(r.args, stdout, stderr)
	case actRender:
		return runRender(r.args, stdout, stderr)
	case actBrowser:
		if err := viewer.Run(r.args); err != nil {
			fmt.Fprintf(stderr, "asagao: %v\n", err)
			return 1
		}
		return exitOK
	}
	fmt.Fprintf(stderr, "asagao: unknown command %q\n\n", args[0])
	fmt.Fprint(stderr, usageText)
	return exitUsage
}
