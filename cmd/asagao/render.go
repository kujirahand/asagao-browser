package main

import (
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/cli/htmlcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/mdcmd"
	"github.com/kujirahand/asagao-browser/internal/cli/rendercmd"
	"github.com/kujirahand/asagao-browser/internal/clog"
)

// pipeline is the implementation "asagao render" hands the command line to.
type pipeline int

const (
	pipeHeadless pipeline = iota // rendercmd: continuous layout, scripts, png / svg / text / dom / json / structured / markdown
	pipeHTML                     // htmlcmd: paged HTML conversion, pdf (and paged png / svg)
	pipeMarkdown                 // mdcmd: paged Markdown conversion, pdf (and paged png)
)

// renderPlan is the chosen pipeline and the arguments to give it.
type renderPlan struct {
	pipe pipeline
	args []string
}

// renderValueFlags lists the flags of all pipelines that take a separate
// value, so "-o out.pdf" is read as a pair and its value is not mistaken for
// the input.
var renderValueFlags = map[string]bool{
	// rendercmd
	"o": true, "i": true, "format": true, "timeout": true, "settle": true, "scale": true, "svg-text": true,
	"wait-selector": true, "wait-ms": true, "wait-script": true, "wait-timeout": true,
	// htmlcmd / mdcmd
	"title": true, "author": true, "subject": true, "e": true, "page-size": true, "page-width": true, "page-height": true,
	"margin": true, "margin-top": true, "margin-right": true, "margin-bottom": true, "margin-left": true,
	"font": true, "font-bold": true, "font-italic": true, "font-bold-italic": true, "font-dirs": true,
	"png-scale": true, "header": true, "footer": true, "css": true,
}

// scanned is what renderPipeline needs to know about a command line.
type scanned struct {
	format string
	output string
	input  string   // value of -i, if any
	pos    []string // positional arguments
	paged  bool
	// rest is the arguments with -i, -paged and the JavaScript flags removed
	// (the conversion pipelines understand none of them).
	rest []string
}

// splitFlag splits a flag token into its name and inline value ("-o=x").
func splitFlag(a string) (name, value string, hasValue bool) {
	name = strings.TrimLeft(a, "-")
	if i := strings.Index(name, "="); i >= 0 {
		return name[:i], name[i+1:], true
	}
	return name, "", false
}

// scanRenderArgs walks the arguments of "asagao render".
func scanRenderArgs(args []string) (scanned, error) {
	var s scanned
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			s.pos = append(s.pos, args[i+1:]...)
			s.rest = append(s.rest, args[i:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			s.pos = append(s.pos, a)
			s.rest = append(s.rest, a)
			continue
		}
		name, val, hasVal := splitFlag(a)
		// A value flag without "=" takes the next argument.
		if !hasVal && renderValueFlags[name] && i+1 < len(args) {
			i++
			val, hasVal = args[i], true
		}
		switch name {
		case "i":
			s.input = val
			continue
		case "paged":
			s.paged = true
			if hasVal {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return s, fmt.Errorf("invalid value %q for -paged", val)
				}
				s.paged = b
			}
			continue
		case "js", "nojs":
			continue
		case "format":
			s.format = val
		case "o":
			s.output = val
		}
		// Keep the flag as the user wrote it.
		s.rest = append(s.rest, a)
		if !strings.Contains(a, "=") && renderValueFlags[name] && hasVal {
			s.rest = append(s.rest, val)
		}
	}
	return s, nil
}

// effectiveFormat is the -format value, or the format the -o extension of a
// paged-capable output names (pdf, png, svg); "" when neither says.
func effectiveFormat(format, output string) string {
	if format != "" {
		return format
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(output))) {
	case ".pdf":
		return "pdf"
	case ".png":
		return "png"
	case ".svg":
		return "svg"
	}
	return ""
}

func isMarkdown(input string) bool {
	if isURL(input) {
		// netload already converts a Markdown URL to HTML (with the
		// default Markdown stylesheet), so a URL is never a Markdown
		// input here; treating it as one would convert it twice.
		return false
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(input))) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// renderPipeline decides which implementation handles "asagao render" and
// builds its arguments (args are those after "render").
//
//   - text, dom, json, structured and markdown always go to the headless renderer.
//   - pdf (by -format or by a .pdf output name) goes to the paged converter:
//     mdcmd for Markdown inputs, htmlcmd otherwise. A URL input always
//     goes to htmlcmd, even when its path ends in .md (see isMarkdown).
//   - png and svg go to the headless renderer, unless -paged asks for one
//     picture per page; then they go to the paged converter.
//   - With neither -format nor a recognised -o, the headless renderer decides.
//   - "-format html" is rejected: there is no HTML output.
//
// For the paged converters "-i input" becomes a positional argument, and
// -paged and the JavaScript flags are dropped (they never run scripts). The
// headless renderer gets the arguments unchanged.
func renderPipeline(args []string) (renderPlan, error) {
	s, err := scanRenderArgs(args)
	if err != nil {
		return renderPlan{}, err
	}
	if strings.EqualFold(s.format, "html") {
		return renderPlan{}, errors.New("-format html is not supported (want png, svg, text, dom, json, structured, markdown or pdf)")
	}
	headless := renderPlan{pipe: pipeHeadless, args: args}
	switch effectiveFormat(s.format, s.output) {
	case "pdf":
	case "png", "svg":
		if !s.paged {
			return headless, nil
		}
	default:
		return headless, nil
	}

	inputs := s.pos
	if s.input != "" {
		if len(s.pos) > 0 {
			return renderPlan{}, errors.New("give the input either with -i or as an argument, not both")
		}
		inputs = []string{s.input}
	}
	md := 0
	for _, in := range inputs {
		if isMarkdown(in) {
			md++
		}
	}
	if md > 0 && md < len(inputs) {
		return renderPlan{}, errors.New("cannot mix Markdown and HTML inputs in one command")
	}
	plan := renderPlan{pipe: pipeHTML, args: s.rest}
	if md > 0 {
		plan.pipe = pipeMarkdown
	}
	if s.input != "" {
		plan.args = append(plan.args, s.input)
	}
	return plan, nil
}

// runRender runs "asagao render" and returns the exit code.
func runRender(args []string, stdout, stderr io.Writer) int {
	plan, err := renderPipeline(args)
	if err != nil {
		clog.NewAuto(stderr).Errorf("asagao render: %v\n", err)
		return exitUsage
	}
	switch plan.pipe {
	case pipeHTML:
		return htmlcmd.Run(plan.args, stdout, stderr)
	case pipeMarkdown:
		return mdcmd.Run(plan.args, stdout, stderr)
	}
	return rendercmd.Run(plan.args, stdout, stderr)
}
