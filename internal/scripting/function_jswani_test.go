//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

const mwCompat = `!!('querySelector' in document && 'localStorage' in window && /./.dotAll === false && 'fromEntries' in Object && (function(){ try { new Function('try { async function* x() {} } catch {}'); return true; } catch(e){ return false; } }()))`

// evalOne runs one expression in a fresh session and returns its value.
func evalOne(t *testing.T, src string) string {
	t.Helper()
	log, _ := collectLog()
	s := NewSession(emptyDoc(t), nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(src, "-script #1")
	if err != nil {
		t.Fatalf("Eval(%q): %v", src, err)
	}
	return got
}

func TestFunctionAsyncGeneratorProbeDoesNotThrow(t *testing.T) {
	if got := evalOne(t, `new Function('try { async function* x() {} } catch {}'); 'ok'`); got != "ok" {
		t.Errorf("probe = %q, want ok", got)
	}
	if got := evalOne(t, mwCompat); got != "true" {
		t.Errorf("MediaWiki compat check = %q, want true", got)
	}
}

// An async generator created through the Function constructor runs.
func TestFunctionCreatedAsyncGeneratorWorks(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "fn.js", Source: `
			var g = new Function('return async function* gg(){ yield 3; yield 4; }')();
			(async function(){
				for await (var v of g()) console.log("fv", v);
				console.log("f-done");
			})();
		`},
	}, log)
	joined := strings.Join(*out, "\n")
	for _, want := range []string{"fv 3", "fv 4", "f-done"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q: %v", want, *out)
		}
	}
}

func TestFunctionGenuineSyntaxErrorStillThrows(t *testing.T) {
	got := evalOne(t, `try { new Function('!!!'); 'swallowed' } catch (e) { e.name }`)
	if got != "SyntaxError" {
		t.Errorf("new Function('!!!') = %q, want SyntaxError", got)
	}
	got = evalOne(t, `try { Function('!!!'); 'swallowed' } catch (e) { e.name }`)
	if got != "SyntaxError" {
		t.Errorf("Function('!!!') = %q, want SyntaxError", got)
	}
	// A malformed async generator is a genuine syntax error too.
	got = evalOne(t, `try { new Function('async function* x( {}'); 'swallowed' } catch (e) { e.name }`)
	if got != "SyntaxError" {
		t.Errorf("malformed async generator = %q, want SyntaxError", got)
	}
}

func TestFunctionNormalUse(t *testing.T) {
	cases := map[string]string{
		`new Function('a','b','return a+b')(2,3)`:                                       "5",
		`Function('a','return a*2')(21)`:                                                "42",
		`(new Function('return 1')) instanceof Function`:                                "true",
		`(Function('return 1')) instanceof Function`:                                    "true",
		`typeof Function.prototype`:                                                     "function",
		`Object.getPrototypeOf(function(){}) === Function.prototype`:                    "true",
		`(function(){}).constructor === Function`:                                       "true",
		`(new Function('try { async function* x() {} } catch {}')) instanceof Function`: "true",
		`Function.length + ':' + Function.name`:                                         "1:Function",
	}
	for src, want := range cases {
		if got := evalOne(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
}

func TestFunctionClientJSSurvivesStartupCheck(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<html class="client-nojs"><head></head><body><p>x</p></body></html>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{
		{Name: "inline", Source: `document.documentElement.className = 'client-js';`},
		{Name: "startup", Source: `if (!(` + mwCompat + `)) {
  document.documentElement.className = 'client-nojs';
  document.body.setAttribute('data-incompatible', '1');
}`},
	})
	got, _, err := s.Eval(`document.documentElement.className + '|' + document.body.getAttribute('data-incompatible')`, "-script #1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "client-js") || strings.Contains(got, "client-nojs") || strings.HasSuffix(got, "|1") {
		t.Errorf("html class / marker = %q, want client-js without client-nojs and no marker", got)
	}
}
