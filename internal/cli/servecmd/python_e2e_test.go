//go:build asagao_js

package servecmd

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// TestPythonSeleniumE2E drives the server with the real Python
// selenium package (testdata/selenium_e2e.py). It is skipped
// unless python3 is on PATH and the selenium package is
// importable: set WD_PYTHONPATH to a directory containing it
// (e.g. a pip --target directory), or have it installed normally.
func TestPythonSeleniumE2E(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not on PATH")
	}
	env := os.Environ()
	if p := os.Getenv("WD_PYTHONPATH"); p != "" {
		env = append(env, "PYTHONPATH="+p)
	}
	probe := exec.Command(python, "-c", "import selenium")
	probe.Env = env
	if err := probe.Run(); err != nil {
		t.Skip("the selenium package is not importable (set WD_PYTHONPATH)")
	}

	site := newTestSite(t)
	loader := &netload.Loader{Client: netload.NewClient()}
	factory := func() *driver.Driver {
		tab := browser.NewTab(loader)
		tab.Timeout = 10 * time.Second
		tab.Settle = 100 * time.Millisecond
		return driver.New(tab)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	srv := newServer(testToken, "127.0.0.1", port, "test", factory)
	httpSrv := &http.Server{Handler: srv}
	go func() { _ = httpSrv.Serve(ln) }()
	defer func() {
		srv.close()
		_ = httpSrv.Close()
	}()

	serverURL := "http://127.0.0.1:" + port + "/wd/" + testToken
	cmd := exec.Command(python, filepath.Join("testdata", "selenium_e2e.py"), serverURL, site.srv.URL)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python selenium E2E failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "SELENIUM_PY_E2E_OK") {
		t.Fatalf("python selenium E2E did not report OK:\n%s", out)
	}
}
