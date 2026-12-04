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

// TestNodeSeleniumE2E drives the server with the real
// selenium-webdriver Node.js client (testdata/selenium_e2e.js).
// It is skipped unless node is on PATH and the selenium-webdriver
// package is resolvable: set WD_NODE_MODULES to a node_modules
// directory that contains it, e.g. after "npm install
// selenium-webdriver" somewhere.
func TestNodeSeleniumE2E(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	nodePath := os.Getenv("WD_NODE_MODULES")
	if nodePath == "" {
		if _, err := os.Stat(filepath.Join("testdata", "node_modules", "selenium-webdriver")); err == nil {
			nodePath = filepath.Join("testdata", "node_modules")
		} else {
			t.Skip("selenium-webdriver is not installed (set WD_NODE_MODULES or install it under testdata/)")
		}
	}
	if _, err := os.Stat(filepath.Join(nodePath, "selenium-webdriver")); err != nil {
		t.Skipf("selenium-webdriver not found under WD_NODE_MODULES=%s", nodePath)
	}
	nodePath, err = filepath.Abs(nodePath)
	if err != nil {
		t.Fatal(err)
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
	cmd := exec.Command(node, filepath.Join("testdata", "selenium_e2e.js"), serverURL, site.srv.URL)
	cmd.Env = append(os.Environ(), "NODE_PATH="+nodePath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node selenium E2E failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "SELENIUM_E2E_OK") {
		t.Fatalf("node selenium E2E did not report OK:\n%s", out)
	}
}
