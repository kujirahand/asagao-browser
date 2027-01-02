//go:build wpt

package wpttest

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// servedFiles lists the test files that run at an http: URL instead of
// their file: URL, per area (Issue #907). They load subresources from
// scripts, which a file: page cannot do (scripts must not read local
// files), and depend on the WPT server's pipes. Everything else stays
// at its file: URL.
var servedFiles = map[string]map[string]bool{
	"domparsing": {
		"createContextualFragment-external-scripts-async.html": true,
		"stream-html-defer-async-script.html":                  true,
		"html-unsafe-external-scripts-async.html":              true,
		"unsafe-and-trusted-types-external-scripts-async.html": true,
	},
}

// servedOrigin is the origin servedFiles run at. Nothing listens there:
// wptTransport answers every request in the process.
const servedOrigin = "http://localhost:8000"

// wptTransport answers requests to servedOrigin from the vendored tree
// the way the WPT server does, as far as servedFiles need it: {{GET[x]}}
// substitution in *.sub.* files and the trickle(dN) pipe's delay. It
// never touches the network; any other origin is an error.
type wptTransport struct{}

var (
	getSubstRe = regexp.MustCompile(`\{\{GET\[([^\]]*)\]\}\}`)
	trickleRe  = regexp.MustCompile(`^trickle\(d([0-9.]+)\)$`)
)

func (wptTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if origin := req.URL.Scheme + "://" + req.URL.Host; origin != servedOrigin {
		return nil, &url.Error{Op: req.Method, URL: req.URL.String(), Err: os.ErrPermission}
	}
	respond := func(status int, body []byte) *http.Response {
		return &http.Response{
			StatusCode: status, Status: strconv.Itoa(status) + " " + http.StatusText(status),
			Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
			Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)), Request: req,
		}
	}
	// Cleaning a rooted path cannot leave the vendored tree.
	rel := strings.TrimPrefix(path.Clean("/"+req.URL.Path), "/")
	body, err := os.ReadFile(filepath.Join(testdataRoot, filepath.FromSlash(rel)))
	if err != nil {
		return respond(http.StatusNotFound, nil), nil
	}
	query := req.URL.Query()
	if strings.Contains(path.Base(rel), ".sub.") {
		body = getSubstRe.ReplaceAllFunc(body, func(m []byte) []byte {
			return []byte(query.Get(string(getSubstRe.FindSubmatch(m)[1])))
		})
	}
	if m := trickleRe.FindStringSubmatch(query.Get("pipe")); m != nil {
		if secs, err := strconv.ParseFloat(m[1], 64); err == nil {
			select {
			case <-time.After(time.Duration(secs * float64(time.Second))):
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}
	}
	return respond(http.StatusOK, body), nil
}
