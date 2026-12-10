// Command asagao is the single entry point of asagao-browser: the browser
// window, the headless renderer / converter and the compatibility linter.
//
//	asagao browser [URL|file]     open the browser window
//	asagao render [flags] input   render to png / svg / text / dom / json / structured / markdown / pdf
//	asagao lint [flags] input...  check compatibility of HTML / CSS / SVG
//	asagao query [flags] selector input   extract elements as JSON
//	asagao run [flags] script.js       drive the browser from a script
//	asagao serve [flags]               serve the WebDriver protocol
//	asagao cdp [flags]                 serve the Chrome DevTools Protocol
//	asagao mcp [flags]                 serve the Model Context Protocol over stdio
//
// "asagao URL|file" is a shortcut for "asagao browser URL|file", and
// plain "asagao" with no arguments opens the browser window on the start
// page. The `gao` build has no window to open, so it prints the usage
// and exits with code 2 when called without arguments.
//
// Build with -tags 'novulkan browser asagao_js' for the full command. Without
// the browser tag "asagao browser" reports that it is not included; without
// asagao_js pages are rendered without running their scripts. The release
// packages this source twice: with the browser tag as the `asagao` command
// and without it (JavaScript still included) as the `gao` command.
package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/cli/cdpcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/lintcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/mcpcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/querycmd"
	"github.com/kujirahand/asagao-browser/internal/cli/runcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/servecmd"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/viewer"
)

// version is stamped at build time with -ldflags "-X main.version=...".
// Binaries installed with "go install pkg@version" carry no stamp, so
// they fall back to the module version recorded in the build info.
var version = stampedVersion()

func stampedVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// prog is the command name shown in the usage, the version output and
// error prefixes. main sets it from os.Args[0]: the same source builds
// the browser command `asagao` and the command-line command `gao`
// (the gao build is this package without the browser tag), and each
// should speak under its own name.
var prog = "asagao"

func setProg(argv0 string) {
	base := filepath.Base(argv0)
	base = strings.TrimSuffix(base, ".exe")
	if base == "gao" || base == "asagao" {
		prog = base
	}
}

// Exit codes.
const (
	exitOK    = 0
	exitUsage = 2
)

// action is what the command line asks for.
type action int

const (
	actHelp    action = iota // explicit help: usage on stdout, exit 0
	actNoArgs                // no arguments to the gao build: usage on stderr, exit 2
	actVersion               // print the version
	actLint                  // asagao lint ...
	actQuery                 // asagao query ...
	actRun                   // asagao run script.js ...
	actServe                 // asagao serve ...
	actCDP                   // asagao cdp ...
	actMCP                   // asagao mcp ...
	actRender                // asagao render ...
	actBrowser               // asagao browser ... (or the shortcut)
	actBrowserKiosk
	actUnknown // unknown subcommand: usage on stderr, exit 2
)

// routed is the result of route: what to do and with which arguments.
type routed struct {
	act  action
	args []string
}

const usageTemplate = `usage: asagao <command> [arguments]

commands:
  browser [URL|file]       open the browser window
  browser-kiosk [URL|file]  open a fullscreen browser without tabs or toolbar (Esc to exit)
  render [flags] input     render a page headlessly (png, svg, text, dom, json, structured, markdown) or convert it (pdf)
  lint [flags] input...    check whether pages, stylesheets and SVG images display correctly
  query [flags] selector input   print the elements a CSS selector matches, as JSON
  run [flags] script.js [args...]   drive the browser from a JavaScript program (Selenium-style API)
  serve [flags]              serve the W3C WebDriver protocol (remote control over HTTP)
  cdp [flags]                serve a minimal Chrome DevTools Protocol endpoint (WebSocket)
  mcp [flags]                serve the Model Context Protocol over stdio (for AI agents)
  version                  print the version
  help                     print this help

shortcut:
  asagao URL|file          same as: asagao browser URL|file
  asagao (no arguments)    open the browser window with the start page

run "asagao render -h", "asagao lint -h", "asagao query -h", "asagao run -h", "asagao serve -h", "asagao cdp -h" or "asagao mcp -h" for the flags of a command.
`

// noArgsUsageLine is the usage line that only applies to the browser
// command: the gao build prints the usage instead of opening a window
// when called without arguments, so usageText removes the line for it.
const noArgsUsageLine = "  asagao (no arguments)    open the browser window with the start page\n"

// usageText is the usage template with the command name of this binary.
func usageText() string {
	if prog == "asagao" {
		return usageTemplate
	}
	text := strings.Replace(usageTemplate, noArgsUsageLine, "", 1)
	return strings.ReplaceAll(text, "asagao", prog)
}

func main() {
	setProg(os.Args[0])
	args := os.Args[1:]
	// The browser needs the main goroutine (Gio's app.Main) and ends the
	// process itself, so it is started here rather than inside run.
	if r := route(args); r.act == actBrowser || r.act == actBrowserKiosk {
		if err := viewer.Run(r.args, r.act == actBrowserKiosk); err != nil {
			clog.NewAuto(os.Stderr).Errorf("%s: %v\n", prog, err)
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
		// Plain "asagao" opens the browser window on the start page
		// (Issue #405). The gao build is command-line only, so it
		// keeps the usage message.
		if prog == "asagao" {
			return routed{act: actBrowser, args: []string{}}
		}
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
	case "run":
		return routed{act: actRun, args: args[1:]}
	case "serve":
		return routed{act: actServe, args: args[1:]}
	case "cdp":
		return routed{act: actCDP, args: args[1:]}
	case "mcp":
		return routed{act: actMCP, args: args[1:]}
	case "render":
		return routed{act: actRender, args: args[1:]}
	case "browser-kiosk":
		return routed{act: actBrowserKiosk, args: args[1:]}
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
		fmt.Fprint(stdout, usageText())
		return exitOK
	case actNoArgs:
		fmt.Fprint(stderr, usageText())
		return exitUsage
	case actVersion:
		fmt.Fprintln(stdout, prog+" "+version)
		return exitOK
	case actLint:
		return lintcmd.Run(r.args, stdout, stderr)
	case actQuery:
		return querycmd.Run(r.args, stdout, stderr)
	case actRun:
		return runcmd.Run(r.args, stdout, stderr)
	case actServe:
		servecmd.Version = version
		return servecmd.Run(r.args, stdout, stderr)
	case actCDP:
		cdpcmd.Version = version
		return cdpcmd.Run(r.args, stdout, stderr)
	case actMCP:
		mcpcmd.Version = version
		return mcpcmd.Run(r.args, os.Stdin, stdout, stderr)
	case actRender:
		return runRender(r.args, stdout, stderr)
	case actBrowser, actBrowserKiosk:
		if err := viewer.Run(r.args, r.act == actBrowserKiosk); err != nil {
			clog.NewAuto(stderr).Errorf("%s: %v\n", prog, err)
			return 1
		}
		return exitOK
	}
	clog.NewAuto(stderr).Errorf("%s: unknown command %q\n\n", prog, args[0])
	fmt.Fprint(stderr, usageText())
	return exitUsage
}
