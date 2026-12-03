// Package cliio plans CLI input and output paths for html2pdf and md2pdf.
package cliio

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ErrNoInput is returned when there is no -e flag, no positional input,
// and stdin is a terminal (or otherwise not a pipe).
var ErrNoInput = errors.New("no input specified")

// Job is one conversion: a file, stdin, or html2pdf -e source, and its output path.
type Job struct {
	Input   string // positional path; empty for implicit stdin or -e
	BaseDir string
	Output  string // file path, or "-" for stdout
	Stdin   bool
	Inline  bool // html2pdf -e
}

// IsURL reports whether input is an http or https URL.
func IsURL(input string) bool {
	l := strings.ToLower(input)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// urlOutputName returns the default PDF output name for a URL input: the
// last path segment with its extension replaced by .pdf, or "index.pdf"
// when the URL path has no usable segment. Query and fragment are ignored.
func urlOutputName(input string) string {
	u, err := url.Parse(input)
	if err != nil {
		return "index.pdf"
	}
	segment := path.Base(strings.TrimSuffix(u.Path, "/"))
	if segment == "." || segment == "/" || segment == "" {
		return "index.pdf"
	}
	name := strings.TrimSuffix(segment, path.Ext(segment))
	if name == "" {
		return "index.pdf"
	}
	return name + ".pdf"
}

// StdinPipe reports whether stdin is a pipe or redirected file, not a terminal.
func StdinPipe() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice == 0
}

// Plan builds conversion jobs from the CLI inputs.
// inline is true when html2pdf -e was given. args are the positional inputs.
// output is the -o value (empty if omitted). pipe is whether stdin is not a TTY.
// Combining -e, stdin, and files is an error. Multiple inputs with a
// non-directory -o is an error.
func Plan(inline bool, args []string, output string, pipe bool) ([]Job, error) {
	if inline && len(args) != 0 {
		return nil, fmt.Errorf("-e cannot be combined with input files or stdin")
	}
	for _, arg := range args {
		if arg == "-" && len(args) != 1 {
			return nil, fmt.Errorf("stdin cannot be combined with input files")
		}
	}
	if !inline && len(args) == 0 && !pipe {
		return nil, ErrNoInput
	}
	isDir := false
	if output != "" && output != "-" {
		info, err := os.Stat(output)
		isDir = err == nil && info.IsDir()
	}
	if len(args) > 1 && output != "" && !isDir {
		return nil, fmt.Errorf("-o must be an existing directory with multiple inputs")
	}
	if inline || len(args) == 0 {
		args = []string{""}
	}
	jobs := make([]Job, 0, len(args))
	for _, input := range args {
		j := Job{Input: input, Inline: inline, Stdin: !inline && (input == "" || input == "-"), BaseDir: "."}
		name := "output.pdf"
		if !j.Stdin && !j.Inline {
			if IsURL(input) {
				// BaseDir stays "."; the caller localizes the URL and
				// overrides BaseDir with the localized directory.
				name = urlOutputName(input)
			} else {
				j.BaseDir = filepath.Dir(input)
				name = strings.TrimSuffix(input, filepath.Ext(input)) + ".pdf"
			}
		}
		switch {
		case output == "":
			j.Output = name
		case isDir:
			j.Output = filepath.Join(output, filepath.Base(name))
		default:
			j.Output = output
		}
		jobs = append(jobs, j)
	}
	if err := checkOutputs(jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

// pathKey returns a comparable form of path: absolute and cleaned, or just
// cleaned when the absolute path cannot be determined.
func pathKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

// checkOutputs rejects plans where two jobs write the same file or where a
// job's output would overwrite any job's input file. Stdout outputs are skipped.
func checkOutputs(jobs []Job) error {
	inputs := map[string]string{}
	for _, j := range jobs {
		if j.Input != "" && !j.Stdin && !j.Inline && !IsURL(j.Input) {
			inputs[pathKey(j.Input)] = j.Input
		}
	}
	outputs := map[string]bool{}
	for _, j := range jobs {
		if j.Output == "-" {
			continue
		}
		key := pathKey(j.Output)
		if outputs[key] {
			return fmt.Errorf("multiple inputs write to the same output %s", j.Output)
		}
		outputs[key] = true
		if in, ok := inputs[key]; ok {
			return fmt.Errorf("output %s would overwrite the input %s", j.Output, in)
		}
	}
	return nil
}

// stripPageSuffix removes a trailing -<digits> from base, the page number a
// multi-page PNG output inserts before .png. It reports whether one was removed.
func stripPageSuffix(base string) (string, bool) {
	i := strings.LastIndexByte(base, '-')
	if i < 0 || i == len(base)-1 {
		return base, false
	}
	for _, r := range base[i+1:] {
		if r < '0' || r > '9' {
			return base, false
		}
	}
	return base[:i], true
}

// pngOverlap reports whether PNG outputs derived from the bases a and b can
// name the same file: equal bases, or one being the other plus -<digits>.
func pngOverlap(a, b string) bool {
	if a == b {
		return true
	}
	if s, ok := stripPageSuffix(a); ok && s == b {
		return true
	}
	if s, ok := stripPageSuffix(b); ok && s == a {
		return true
	}
	return false
}

// CheckPNGOutputs rejects plans where PNG output of two jobs could write the
// same file, or could overwrite an input file. A job with output base B writes
// B.png (one page) or B-1.png, B-2.png, ... (several pages); the page count is
// unknown before conversion, so every such name is treated as possible.
// Stdout outputs are skipped.
func CheckPNGOutputs(jobs []Job) error {
	return CheckPageOutputs(jobs, ".png", "PNG")
}

// CheckPageOutputs is CheckPNGOutputs for another paged file format: ext is
// the output extension (".png", ".svg") and label its name in messages
// ("PNG", "SVG").
func CheckPageOutputs(jobs []Job, ext, label string) error {
	// bases holds comparable keys; disp holds the same bases as given on the
	// command line, for error messages (like checkOutputs).
	var bases, disp []string
	for _, j := range jobs {
		if j.Output == "-" {
			continue
		}
		base := strings.TrimSuffix(j.Output, filepath.Ext(j.Output))
		bases = append(bases, pathKey(base))
		disp = append(disp, base)
	}
	for i := range bases {
		for k := i + 1; k < len(bases); k++ {
			if pngOverlap(bases[i], bases[k]) {
				child := disp[k]
				if len(bases[i]) > len(bases[k]) {
					child = disp[i]
				}
				return fmt.Errorf("multiple inputs write to the same %s output %s%s", label, child, ext)
			}
		}
	}
	for _, j := range jobs {
		if j.Input == "" || j.Stdin || j.Inline || IsURL(j.Input) {
			continue
		}
		in := pathKey(j.Input)
		if !strings.EqualFold(filepath.Ext(in), ext) {
			continue
		}
		inBase := strings.TrimSuffix(in, filepath.Ext(in))
		for _, b := range bases {
			if pngOverlap(inBase, b) {
				dispBase := strings.TrimSuffix(j.Input, filepath.Ext(j.Input))
				return fmt.Errorf("%s output %s%s would overwrite the input %s", label, dispBase, ext, j.Input)
			}
		}
	}
	return nil
}
