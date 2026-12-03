//go:build html5lib

package html5libtest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const dataRoot = "../../testdata/html5lib"

func itoa(n int) string { return strconv.Itoa(n) }

// treeCase is one test of a tree-construction .dat file.
type treeCase struct {
	File        string
	Index       int // 0-based position within File
	Data        string
	HasErrors   bool // #errors or #new-errors lists anything
	Document    string
	HasFragment bool
	Fragment    string // context element, e.g. "div" or "svg path"
	ScriptOn    bool
	Description string
}

func (c treeCase) key() string { return c.File + "#" + itoa(c.Index) }

var datHeaders = map[string]bool{
	"errors": true, "new-errors": true, "document": true,
	"document-fragment": true, "script-on": true, "script-off": true,
	"description": true,
}

// parseDat splits the content of a .dat file into cases.
func parseDat(file, content string) []treeCase {
	lines := strings.Split(content, "\n")
	var cases []treeCase
	var secs map[string][]string
	var sec string
	var cur *treeCase
	hasData := false
	finish := func() {
		if cur == nil {
			return
		}
		// Joining lines drops the one trailing newline html5lib strips.
		cur.Data = strings.Join(secs["data"], "\n")
		cur.Document = strings.TrimRight(strings.Join(secs["document"], "\n"), "\n")
		cur.Description = strings.Join(secs["description"], "\n")
		if f := secs["document-fragment"]; len(f) > 0 {
			cur.Fragment = strings.TrimSpace(f[0])
		}
		for _, name := range []string{"errors", "new-errors"} {
			for _, l := range secs[name] {
				if strings.TrimSpace(l) != "" {
					cur.HasErrors = true
				}
			}
		}
		cur.Index = len(cases)
		cases = append(cases, *cur)
		cur = nil
	}
	for _, line := range lines {
		if line == "#data" && sec != "data" {
			// A case that has only a #description so far owns this #data;
			// otherwise the previous case is complete and a new one starts.
			if cur == nil || hasData {
				finish()
				cur = &treeCase{File: file}
				secs = map[string][]string{}
			}
			hasData = true
			sec = "data"
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "#") && datHeaders[line[1:]] {
			sec = line[1:]
			switch sec {
			case "document-fragment":
				cur.HasFragment = true
			case "script-on":
				cur.ScriptOn = true
			}
			continue
		}
		secs[sec] = append(secs[sec], line)
	}
	finish()
	return cases
}

// loadTreeCases reads every tree-construction .dat file in name order.
func loadTreeCases() ([]treeCase, error) {
	paths, err := filepath.Glob(filepath.Join(dataRoot, "tree-construction", "*.dat"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .dat files found under %s; place the html5lib-tests corpus in testdata/html5lib/tree-construction", filepath.Join(dataRoot, "tree-construction"))
	}
	sort.Strings(paths)
	var all []treeCase
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		all = append(all, parseDat(filepath.Base(p), string(b))...)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no test cases parsed from %d .dat files under %s; check the corpus in testdata/html5lib/tree-construction", len(paths), filepath.Join(dataRoot, "tree-construction"))
	}
	return all, nil
}
