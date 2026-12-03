//go:build asagao_js

package runcmd_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/cli/runcmd"
)

// testServer serves a minimal login site for run-command tests.
func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!DOCTYPE html><html><head><title>Login</title></head><body>
<form method="post" action="/login">
<input type="text" name="user">
<input type="password" name="pass">
<button type="submit">Sign in</button>
</form></body></html>`)
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(body))
		w.Header().Set("Set-Cookie", "session=abc; Path=/")
		http.Redirect(w, r, "/home?user="+url.QueryEscape(vals.Get("user")), http.StatusFound)
	})
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!DOCTYPE html><html><head><title>Home</title></head><body>
<p class="welcome">ようこそ `+r.URL.Query().Get("user")+` さん</p>
<ul><li>one</li><li>two</li></ul></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func writeScript(t *testing.T, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "script.js")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func examplesDir(t *testing.T) string {
	t.Helper()
	// internal/cli/runcmd -> repository root is three levels up.
	abs, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(abs, "examples", "drive")
}

func TestRunLoginExample(t *testing.T) {
	srv := testServer(t)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{filepath.Join(examplesDir(t), "login.js"), srv.URL + "/login.html"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "ようこそ alice さん") {
		t.Errorf("stdout = %q, want the welcome message", out.String())
	}
	if !strings.Contains(out.String(), "items: 2") {
		t.Errorf("stdout = %q, want executeScript result 'items: 2'", out.String())
	}
}

func TestRunScreenshotExample(t *testing.T) {
	srv := testServer(t)
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "shot.png")
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{filepath.Join(examplesDir(t), "screenshot.js"), srv.URL + "/home?user=shot", pngPath}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	b, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("saved file is not a PNG (%d bytes)", len(b))
	}
}

func TestRunUncaughtExceptionExits1(t *testing.T) {
	script := writeScript(t, `throw new Error("kaboom");`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "kaboom") {
		t.Errorf("stderr = %q, want the exception message", errb.String())
	}
}

func TestRunErrorNameIsSeleniumStyle(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
driver.get("`+srv.URL+`/login.html");
try {
  driver.findElement(By.id("missing"));
  console.log("no error");
} catch (e) {
  console.log("caught " + e.name);
}
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "caught NoSuchElementError") {
		t.Errorf("stdout = %q, want 'caught NoSuchElementError'", out.String())
	}
}

func TestRunDefaultProfileLeavesUserStoresAlone(t *testing.T) {
	srv := testServer(t)
	userDir := t.TempDir()
	cookieFile := filepath.Join(userDir, "cookies.json")
	storageFile := filepath.Join(userDir, "localstorage.json")
	t.Setenv("ASAGAO_COOKIE_FILE", cookieFile)
	t.Setenv("ASAGAO_STORAGE_FILE", storageFile)
	script := writeScript(t, `
driver.get("`+srv.URL+`/login.html");
driver.findElement(By.name("user")).sendKeys("alice");
driver.findElement(By.css("button[type=submit]")).click();
driver.wait(until.urlContains("/home"), 5000);
console.log("landed");
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	// The run set a session cookie and used Web Storage defaults;
	// with the throwaway profile neither user store may appear.
	if _, err := os.Stat(cookieFile); !os.IsNotExist(err) {
		t.Errorf("user cookie store was created by a default-profile run")
	}
	if _, err := os.Stat(storageFile); !os.IsNotExist(err) {
		t.Errorf("user storage file was created by a default-profile run")
	}
}

func TestRunUsageError(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runcmd.Run(nil, &out, &errb); code != 2 {
		t.Errorf("exit = %d, want 2 for no arguments", code)
	}
}

func TestRunJSFunctionWaitAndTimeouts(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
driver.manage().setTimeouts({implicit: 250});
const t = driver.manage().getTimeouts();
if (t.implicit !== 250) { throw new Error("implicit timeout not kept: " + t.implicit); }
driver.get("`+srv.URL+`/home?user=wait");
const v = driver.wait(function (d) { return d.getTitle() === "Home" ? "yes" : false; }, 3000);
if (v !== "yes") { throw new Error("wait returned " + v); }
const shot = driver.takeScreenshot();
if (shot.indexOf("iVBOR") !== 0) { throw new Error("takeScreenshot is not base64 PNG"); }
const n = driver.executeScript("return 1 + 2");
if (n !== 3) { throw new Error("executeScript returned " + n); }
console.log("all good");
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "all good") {
		t.Errorf("stdout = %q", out.String())
	}
}
