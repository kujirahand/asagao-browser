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
	"runtime"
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
	mux.HandleFunc("/busy.html", func(w http.ResponseWriter, r *http.Request) {
		// Scripts never go quiet: the settle wait can only time out.
		fmt.Fprint(w, `<!DOCTYPE html><html><head><title>Busy</title></head><body>
<p id="tick">busy</p><script>var n = 0; setInterval(function () { document.getElementById('tick').textContent = 'busy ' + (++n); }, 50);</script></body></html>`)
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
await driver.get("`+srv.URL+`/login.html");
try {
  await driver.findElement(By.id("missing"));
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
await driver.get("`+srv.URL+`/login.html");
await (await driver.findElement(By.name("user"))).sendKeys("alice");
await (await driver.findElement(By.css("button[type=submit]"))).click();
await driver.wait(until.urlContains("/home"), 5000);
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

func TestRunUncaughtNamedErrorExits1(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/login.html");
await driver.findElement(By.id("missing"));
console.log("unreached");
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stdout = %s)", code, out.String())
	}
	if !strings.Contains(errb.String(), "NoSuchElementError") {
		t.Errorf("stderr = %q, want the NoSuchElementError name", errb.String())
	}
	if strings.Contains(out.String(), "unreached") {
		t.Errorf("script continued past the rejected await: %q", out.String())
	}
}

func TestRunPromiseCatch(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/login.html");
await driver.findElement(By.id("missing")).catch(function (e) {
  console.log("caught " + e.name);
});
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

func TestRunFunctionConditionSyncAndTimeout(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/home?user=cond");
const v = await driver.wait(function (d) { return "sync-ok"; }, 1000);
console.log("sync: " + v);
try {
  await driver.wait(async function (d) { return false; }, 200);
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
	if !strings.Contains(out.String(), "sync: sync-ok") {
		t.Errorf("stdout = %q, want the sync condition result", out.String())
	}
	if !strings.Contains(out.String(), "caught TimeoutError") {
		t.Errorf("stdout = %q, want 'caught TimeoutError'", out.String())
	}
}

func TestRunBuilderCreatesIndependentDriver(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/login.html");
const second = new Builder().build();
await second.get("`+srv.URL+`/home?user=second");
console.log("first: " + (await driver.getTitle()));
console.log("second: " + (await second.getTitle()));
console.log("second url: " + (await second.getCurrentUrl()));
await second.quit();
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "first: Login") {
		t.Errorf("stdout = %q, want the global driver still on Login", out.String())
	}
	if !strings.Contains(out.String(), "second: Home") {
		t.Errorf("stdout = %q, want the Builder driver on Home", out.String())
	}
}

func TestRunGetTimeoutError(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
try {
  await driver.get("`+srv.URL+`/busy.html");
  console.log("no error");
} catch (e) {
  console.log("caught " + e.name);
}
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-timeout", "300ms", script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "caught TimeoutError") {
		t.Errorf("stdout = %q, want 'caught TimeoutError'", out.String())
	}
}

func TestRunGetTimeoutErrorUncaught(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/busy.html");
console.log("unreached");
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-timeout", "300ms", script}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stdout = %s)", code, out.String())
	}
	if !strings.Contains(errb.String(), "TimeoutError") {
		t.Errorf("stderr = %q, want the TimeoutError name", errb.String())
	}
}

func TestRunFileAPI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	script := writeScript(t, `
await asagao.writeFile(asagao.args[0], "hello file");
const text = await asagao.readFile(asagao.args[0]);
console.log("read: " + text);
`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script, path}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "read: hello file") {
		t.Errorf("stdout = %q, want the round-tripped text", out.String())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello file" {
		t.Errorf("file content = %q, want %q", b, "hello file")
	}
}

func TestRunShebangScript(t *testing.T) {
	script := writeScript(t, "#!/usr/bin/env gao\nconsole.log(\"shebang ok\");\n")
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "shebang ok") {
		t.Errorf("stdout = %q, want the script output", out.String())
	}
}

func TestRunNeverSettlingConditionTimesOut(t *testing.T) {
	srv := testServer(t)
	script := writeScript(t, `
await driver.get("`+srv.URL+`/home?user=cond");
try {
  await driver.wait(function (d) { return new Promise(function () {}); }, 200);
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
	if !strings.Contains(out.String(), "caught TimeoutError") {
		t.Errorf("stdout = %q, want 'caught TimeoutError'", out.String())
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
await driver.manage().setTimeouts({implicit: 250});
const t = await driver.manage().getTimeouts();
if (t.implicit !== 250) { throw new Error("implicit timeout not kept: " + t.implicit); }
await driver.get("`+srv.URL+`/home?user=wait");
const v = await driver.wait(async function (d) { return (await d.getTitle()) === "Home" ? "yes" : false; }, 3000);
if (v !== "yes") { throw new Error("wait returned " + v); }
const shot = await driver.takeScreenshot();
if (shot.indexOf("iVBOR") !== 0) { throw new Error("takeScreenshot is not base64 PNG"); }
const n = await driver.executeScript("return 1 + 2");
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

// The -profile directory holds cookies and Web Storage, so Run
// creates it with 0o700 permissions (Issue #330).
func TestRunProfileDirPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits are not meaningful on Windows")
	}
	profile := filepath.Join(t.TempDir(), "nested", "profile")
	// Pre-create the profile loosely, as an older version did:
	// Run must tighten it, not leave it at 0o755.
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	script := writeScript(t, `console.log("hi");`)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-profile", profile, script}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	fi, err := os.Stat(profile)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 || perm&0o700 != 0o700 {
		t.Errorf("profile dir mode = %v, want owner-only 0700", perm)
	}
}

func TestRunEvalInlineCode(t *testing.T) {
	// The Issue #319 example: -e runs the code immediately.
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-e", "console.log(3+5)"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "8" {
		t.Errorf("stdout = %q, want %q", out.String(), "8")
	}
}

func TestRunEvalAliasAndRepeatable(t *testing.T) {
	// -eval is an alias for -e, and repeated flags run in
	// command-line order sharing one runtime.
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{
		"-e", "globalThis.x = 40;",
		"-eval", "console.log(x + 2);",
	}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "42" {
		t.Errorf("stdout = %q, want %q", out.String(), "42")
	}
}

func TestRunEvalPositionalArgsAreScriptArgs(t *testing.T) {
	// In eval mode positional arguments are asagao.args, not a
	// script file: "script.js" here must not be opened as a file.
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-e", "console.log(asagao.args.join(','));", "script.js", "hello"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "script.js,hello" {
		t.Errorf("stdout = %q, want %q", out.String(), "script.js,hello")
	}
}

func TestRunEvalCanDrivePage(t *testing.T) {
	srv := testServer(t)
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-e", "await driver.get('" + srv.URL + "/home?user=eval'); console.log(await driver.getTitle());"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "Home") {
		t.Errorf("stdout = %q, want the page title %q", out.String(), "Home")
	}
}

func TestRunEvalExceptionExits1(t *testing.T) {
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-e", `throw new Error("eval kaboom");`}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "eval kaboom") {
		t.Errorf("stderr = %q, want the exception message", errb.String())
	}
}

func TestRunEvalStopsAtFirstFailure(t *testing.T) {
	// A failing -e must not run the following ones.
	var out, errb bytes.Buffer
	code := runcmd.Run([]string{"-e", `throw new Error("first fails");`, "-e", "console.log('should not run');"}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if strings.Contains(out.String(), "should not run") {
		t.Errorf("stdout = %q, the second -e ran after a failure", out.String())
	}
}

func TestRunEvalEmptyCodeAndMissingValue(t *testing.T) {
	// -e "" is a valid (empty) program, distinct from no -e at all.
	var out, errb bytes.Buffer
	if code := runcmd.Run([]string{"-e", ""}, &out, &errb); code != 0 {
		t.Errorf("exit = %d for -e \"\", want 0 (stderr = %s)", code, errb.String())
	}
	// -e without a value is a usage error.
	var out2, errb2 bytes.Buffer
	if code := runcmd.Run([]string{"-e"}, &out2, &errb2); code != 2 {
		t.Errorf("exit = %d for a missing -e value, want 2", code)
	}
}
