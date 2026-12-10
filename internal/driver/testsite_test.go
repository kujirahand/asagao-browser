//go:build asagao_js

package driver_test

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// testSite is a local, self-contained site for driver tests: a login
// form, a preventDefault form, a JS navigation page, a delayed
// element page, a JS-written value page, links, and a hidden button.
type testSite struct {
	srv *httptest.Server

	mu           sync.Mutex
	loginBodies  []string
	preventPosts int
	jsvalueBody  string
	anyPosts     int
}

func page(title, body string) string {
	return "<!DOCTYPE html><html><head><title>" + title + "</title></head><body>" + body + "</body></html>"
}

func newTestSite(t *testing.T) *testSite {
	t.Helper()
	s := &testSite{}
	mux := http.NewServeMux()
	mux.HandleFunc("/login.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Login", `
<form id="login" method="post" action="/login">
<label>User <input type="text" name="user"></label>
<label>Pass <input type="password" name="pass"></label>
<button type="submit">Sign in</button>
</form>`))
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(body))
		s.mu.Lock()
		s.loginBodies = append(s.loginBodies, string(body))
		s.anyPosts++
		s.mu.Unlock()
		http.Redirect(w, r, "/home?user="+url.QueryEscape(vals.Get("user")), http.StatusFound)
	})
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("user")
		fmt.Fprint(w, page("Home", `<p class="welcome">ようこそ `+user+` さん</p>
<ul><li>one</li><li>two</li><li>three</li></ul>`))
	})
	mux.HandleFunc("/prevent.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Prevent", `
<form id="f" method="post" action="/prevent-target">
<input type="text" name="x" value="1">
<input type="submit" value="Send">
</form>
<script>
document.getElementById('f').addEventListener('submit', function (ev) { ev.preventDefault(); });
</script>`))
	})
	mux.HandleFunc("/prevent-target", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.preventPosts++
		s.anyPosts++
		s.mu.Unlock()
		fmt.Fprint(w, page("Prevented?", `<p>posted</p>`))
	})
	mux.HandleFunc("/jsnav.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("JSNav", `
<button id="go">Go home</button>
<script>
document.getElementById('go').addEventListener('click', function () { location.href = '/home?user=jsnav'; });
</script>`))
	})
	mux.HandleFunc("/delayed.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Delayed", `
<div id="box"></div>
<script>
setTimeout(function () {
  var d = document.createElement('div');
  d.id = 'late';
  d.textContent = 'late arrival';
  document.getElementById('box').appendChild(d);
}, 300);
</script>`))
	})
	mux.HandleFunc("/jsvalue.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("JSValue", `
<form method="post" action="/jsvalue-target">
<input type="text" name="v" value="">
<button type="submit">Send</button>
</form>
<script>
document.querySelector('input[name=v]').value = 'from-js';
</script>`))
	})
	mux.HandleFunc("/jsvalue-target", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.jsvalueBody = string(b)
		s.anyPosts++
		s.mu.Unlock()
		fmt.Fprint(w, page("Done", `<p>done</p>`))
	})
	mux.HandleFunc("/links.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Links", `
<a href="/home?user=link">Exact Link</a>
<a href="/other">Another Page Link</a>
<a href="#sec">Fragment</a>
<h2 id="sec">Section</h2>`))
	})
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Other", `<p>other page</p>`))
	})
	mux.HandleFunc("/hidden.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Hidden", `
<button id="ghost" style="display:none">Ghost</button>
<button id="real">Real</button>`))
	})
	mux.HandleFunc("/order.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Order", `
<form id="f" method="post" action="/login">
<input type="text" name="user" value="order">
<button id="b" type="submit">Send</button>
</form>
<script>
window.__log = [];
document.getElementById('b').addEventListener('click', function () { window.__log.push('click'); });
document.getElementById('f').addEventListener('submit', function (ev) { window.__log.push('submit'); ev.preventDefault(); });
</script>`))
	})
	mux.HandleFunc("/push.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Push", `
<p id="keep">keep me</p>
<button id="push">Push state</button>
<script>
document.getElementById('push').addEventListener('click', function () {
  history.pushState({}, '', '/pushed');
});
</script>`))
	})
	mux.HandleFunc("/tile.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 200, 200, 200, 255
		}
		_ = png.Encode(w, img)
	})
	mux.HandleFunc("/shadow.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Shadow", `
<style>
.check { display: none }
.check:checked { position: absolute; display: block }
.check:checked + img { box-shadow: 0 0 0 3px #3969ef }
img { width: 100px; height: 100px }
</style>
<div style="padding:10px"><label id="tile"><input type="checkbox" class="check" id="cb"><img src="/tile.png" alt="tile"></label></div>`))
	})
	mux.HandleFunc("/labelclick.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("LabelClick", `
<label id="lab"><input type="checkbox" id="cb"> Pick me</label>
<label id="lab2"><input type="checkbox" id="cb2"> Prevented</label>
<script>
window.__log = [];
document.getElementById('cb').addEventListener('click', function () { window.__log.push('cb-click'); });
document.getElementById('cb').addEventListener('change', function () { window.__log.push('cb-change'); });
document.getElementById('cb2').addEventListener('click', function (ev) { window.__log.push('cb2-click'); ev.preventDefault(); });
</script>`))
	})
	mux.HandleFunc("/clickprevent.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("ClickPrevent", `
<form method="post" action="/prevent-target">
<input type="text" name="x" value="1">
<button id="b" type="submit">Send</button>
</form>
<script>
document.getElementById('b').addEventListener('click', function (ev) { ev.preventDefault(); });
</script>`))
	})
	mux.HandleFunc("/pushed", func(w http.ResponseWriter, r *http.Request) {
		// The pushState target: the same page, served under its new URL.
		http.Redirect(w, r, "/push.html", http.StatusFound)
	})
	mux.HandleFunc("/trap.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Trap", `
<script>
location.href = '/home?user=trap';
</script>`))
	})
	mux.HandleFunc("/radio.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Radio", `
<form>
<label><input type="radio" name="g" value="a" checked> A</label>
<label><input id="rb" type="radio" name="g" value="b"> B</label>
<label><input id="rc" type="radio" name="g" value="c"> C</label>
</form>
<script>
document.getElementById('rb').addEventListener('click', function (ev) { ev.preventDefault(); });
</script>`))
	})
	mux.HandleFunc("/busy.html", func(w http.ResponseWriter, r *http.Request) {
		// Scripts never go quiet: the settle wait can only time out.
		fmt.Fprint(w, page("Busy", `
<p id="tick">busy</p>
<script>
// The document keeps changing, so the page never settles (Issue #757:
// a timer that changes nothing no longer counts as busy).
var n = 0;
setInterval(function () { document.getElementById('tick').textContent = 'busy ' + (++n); }, 50);
</script>`))
	})
	mux.HandleFunc("/enter.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Enter", `
<form method="post" action="/login">
<input type="text" name="user">
<button type="submit">Sign in</button>
</form>`))
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func (s *testSite) url(path string) string { return s.srv.URL + path }

func (s *testSite) newDriver(t *testing.T) *driver.Driver {
	t.Helper()
	tab := browser.NewTab(&netload.Loader{Client: s.srv.Client()})
	d := driver.New(tab)
	t.Cleanup(d.Quit)
	return d
}

func (s *testSite) counts() (login, prevent, any int, jsvalue string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.loginBodies), s.preventPosts, s.anyPosts, s.jsvalueBody
}
