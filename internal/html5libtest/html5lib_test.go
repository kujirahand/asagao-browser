//go:build html5lib

package html5libtest

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/asagao-browser/internal/lint"
)

var errPanic = errors.New("panic")

// parseTree parses c with the x/net parser that internal/dom wraps and
// returns the html5lib dump of the result.
func parseTree(c treeCase) (dump string, err error) {
	defer func() {
		if recover() != nil {
			dump, err = "", errPanic
		}
	}()
	opt := html.ParseOptionEnableScripting(c.ScriptOn)
	if !c.HasFragment {
		doc, err := html.ParseWithOptions(strings.NewReader(c.Data), opt)
		if err != nil {
			return "", err
		}
		return dumpNodes(doc.FirstChild), nil
	}
	ns, tag := "", c.Fragment
	if i := strings.IndexByte(tag, ' '); i >= 0 {
		ns, tag = tag[:i], tag[i+1:]
	}
	ctx := &html.Node{Type: html.ElementNode, Data: tag, DataAtom: atom.Lookup([]byte(tag)), Namespace: ns}
	nodes, err := html.ParseFragmentWithOptions(strings.NewReader(c.Data), ctx, opt)
	if err != nil {
		return "", err
	}
	return dumpList(nodes), nil
}

func TestTreeConstruction(t *testing.T) {
	cases, err := loadTreeCases()
	if err != nil {
		t.Fatal(err)
	}
	fails := map[string]string{}
	for _, c := range cases {
		got, err := parseTree(c)
		switch {
		case err != nil:
			fails["tree:"+c.key()] = "parse-error"
		case strings.TrimRight(got, "\n") != c.Document:
			fails["tree:"+c.key()] = "dump-mismatch"
		}
	}
	finish(t, "tree", len(cases), 0, fails)
}

// TestLint compares "the case lists parse errors" with "lint reported a
// finding". It deliberately does not reproduce the #document-fragment context
// or the #script-on condition of a case: every #data is passed to CheckHTML as
// a whole document.
func TestLint(t *testing.T) {
	cases, err := loadTreeCases()
	if err != nil {
		t.Fatal(err)
	}
	baseDir := t.TempDir()
	fails := map[string]string{}
	for _, c := range cases {
		n, panicked := func() (n int, panicked bool) {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			return len(lint.CheckHTML(c.key(), []byte(c.Data), baseDir)), false
		}()
		switch {
		case panicked:
			fails["lint:"+c.key()] = "lint-panic"
		case c.HasErrors && n == 0:
			fails["lint:"+c.key()] = "lint-silent"
		case !c.HasErrors && n > 0:
			// Not necessarily a false positive: the input is valid HTML,
			// but a Finding can still be a legitimate engine-support
			// warning (an ignored attribute or an unsupported CSS
			// property). Issue #208 checked the two cases known at the
			// time and both were by-design warnings.
			fails["lint:"+c.key()] = "lint-on-valid-html"
		}
	}
	finish(t, "lint", len(cases), 0, fails)
}

func TestTokenizer(t *testing.T) {
	cases, err := loadTokCases()
	if err != nil {
		t.Fatal(err)
	}
	fails := map[string]string{}
	for _, c := range cases {
		unsupported, ok := func() (unsupported, ok bool) {
			defer func() {
				if recover() != nil {
					unsupported, ok = false, false
				}
			}()
			return checkTok(c)
		}()
		switch {
		case unsupported:
			fails["tok:"+c.key()] = "unsupported-state"
		case !ok:
			fails["tok:"+c.key()] = "token-mismatch"
		}
	}
	finish(t, "tok", len(cases), 0, fails)
}
