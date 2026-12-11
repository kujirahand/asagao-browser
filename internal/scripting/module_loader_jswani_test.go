//go:build asagao_js

package scripting

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// moduleServer serves files by path and counts the requests per path.
type moduleServer struct {
	mu    sync.Mutex
	files map[string]string
	hits  map[string]int
}

func (m *moduleServer) client() *http.Client {
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		m.mu.Lock()
		m.hits[req.URL.Path]++
		body, ok := m.files[req.URL.Path]
		m.mu.Unlock()
		if !ok {
			return makeResponse(req, 404, "404 Not Found", "", nil), nil
		}
		return makeResponse(req, 200, "200 OK", body, http.Header{"Content-Type": {"text/javascript"}}), nil
	})}
}

func (m *moduleServer) count(path string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits[path]
}

func newModuleServer(files map[string]string) *moduleServer {
	return &moduleServer{files: files, hits: map[string]int{}}
}

const loaderImportMap = `<script type="importmap">{"imports":{"react":"/vendor/react.js","lib/":"/lib/"}}</script>`

func TestModuleLoaderStaticImports(t *testing.T) {
	srv := newModuleServer(map[string]string{
		"/dir/rel.js":      `import {d} from "./deeper/d.js"; export const a = "A" + d;`,
		"/dir/deeper/d.js": `import {up} from "../up.js"; export const d = "D" + up;`,
		"/dir/up.js":       `export const up = "U";`,
		"/vendor/react.js": `export default "R";`,
		"/lib/x.js":        `export const b = "B";`,
	})
	s, logs := fetchSession(t, srv.client(), `<html><head>`+loaderImportMap+`</head><body></body></html>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `
			import {a} from "./rel.js";
			import React from "react";
			import {b} from "lib/x.js";
			console.log("result", a, React, b);
		`},
		{Name: "https://example.com/dir/entry-url.js", module: true, Source: `
			import r from "react"; console.log("url-entry", r);
		`},
	})
	got := logs.String()
	if !strings.Contains(got, "result ADU R B") {
		t.Errorf("static imports did not resolve: %s", got)
	}
	if !strings.Contains(got, "url-entry R") {
		t.Errorf("URL entry module did not run: %s", got)
	}
	if strings.Contains(got, "error") {
		t.Errorf("unexpected error: %s", got)
	}
	if n := srv.count("/vendor/react.js"); n != 1 {
		t.Errorf("react.js fetched %d times, want 1", n)
	}
}

func TestModuleLoaderSharedModuleRunsOnce(t *testing.T) {
	srv := newModuleServer(map[string]string{
		"/shared.js": `console.log("shared-ran"); export const v = 1;`,
	})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `import {v} from "/shared.js"; console.log("first", v);`},
		{Name: "inline", module: true, Source: `import {v} from "/shared.js"; console.log("second", v);`},
	})
	got := logs.String()
	if n := strings.Count(got, "shared-ran"); n != 1 {
		t.Errorf("shared module ran %d times, want 1: %s", n, got)
	}
	if !strings.Contains(got, "first 1") || !strings.Contains(got, "second 1") {
		t.Errorf("both entries should have run: %s", got)
	}
	if n := srv.count("/shared.js"); n != 1 {
		t.Errorf("shared.js fetched %d times, want 1", n)
	}
}

func TestModuleLoaderDynamicImport(t *testing.T) {
	srv := newModuleServer(map[string]string{
		"/dir/dyn.js":  `console.log("dyn-ran"); export const v = "V";`,
		"/dir/dyn2.js": `export default "D2";`,
	})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", Source: `import("./dyn.js").then(function(m) { console.log("classic-dyn", m.v); });`},
		{Name: "inline", module: true, Source: `
			const m = await import("./dyn2.js");
			console.log("module-dyn", m.default);
		`},
	})
	waitUntil(t, 5*time.Second, func() bool {
		g := logs.String()
		return strings.Contains(g, "classic-dyn V") && strings.Contains(g, "module-dyn D2")
	})
	if n := strings.Count(logs.String(), "dyn-ran"); n != 1 {
		t.Errorf("dynamic module ran %d times, want 1", n)
	}
}

func TestModuleLoaderUnmappedBareSpecifier(t *testing.T) {
	srv := newModuleServer(map[string]string{})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `import x from "left-pad"; console.log("must-not-run", x);`},
		{Name: "inline", Source: `console.log("classic-ran");`},
	})
	got := logs.String()
	if !strings.Contains(got, "left-pad") || !strings.Contains(got, "error") {
		t.Errorf("unmapped specifier error not logged: %s", got)
	}
	if strings.Contains(got, "must-not-run") {
		t.Errorf("module ran despite the failed import: %s", got)
	}
	if !strings.Contains(got, "classic-ran") {
		t.Errorf("later classic script did not run: %s", got)
	}
}

func TestModuleLoaderFetchFailureAndSyntaxError(t *testing.T) {
	srv := newModuleServer(map[string]string{"/bad.js": `export const = ;`})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `import "/missing.js";`},
		{Name: "inline", module: true, Source: `import "/bad.js";`},
		{Name: "inline", module: true, Source: `console.log("still-ran");`},
	})
	got := logs.String()
	if !strings.Contains(got, "/missing.js") || !strings.Contains(got, "404") {
		t.Errorf("404 not reported: %s", got)
	}
	if !strings.Contains(got, "/bad.js") {
		t.Errorf("syntax error not reported: %s", got)
	}
	if !strings.Contains(got, "still-ran") {
		t.Errorf("later module did not run: %s", got)
	}
}
