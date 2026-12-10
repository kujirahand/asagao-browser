//go:build asagao_js && asagao_websocket

package cdpcmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestNodeCDPE2E drives the CDP server with the real Playwright and
// Puppeteer Node.js clients (testdata/playwright_e2e.js and
// puppeteer_e2e.js), following the servecmd node_e2e_test.go pattern:
// the server runs in-process (startServer), the fixture is a local
// httptest server on a dynamic port, and the test is skipped unless
// node is on PATH and both *-core packages are resolvable: set
// CDP_E2E_NODE_MODULES to a node_modules directory that contains
// them, or run "npm ci" in testdata/ (see docs/cdp.md).
func TestNodeCDPE2E(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	nodePath := os.Getenv("CDP_E2E_NODE_MODULES")
	if nodePath == "" {
		nodePath = filepath.Join("testdata", "node_modules")
	}
	for _, pkg := range []string{"playwright-core", "puppeteer-core"} {
		if _, err := os.Stat(filepath.Join(nodePath, pkg)); err != nil {
			t.Skipf("%s is not installed (set CDP_E2E_NODE_MODULES or run npm ci in testdata/)", pkg)
		}
	}
	nodePath, err = filepath.Abs(nodePath)
	if err != nil {
		t.Fatal(err)
	}

	// The fixture page the E2E scripts assert on: title
	// "Asagao Fixture 652", an #h heading "Hello CDP" and the
	// marker text "fixture-text-652" in the body. It is served on a
	// dynamic port and its URL is passed to the scripts, so no
	// fixed port is involved.
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, page("Asagao Fixture 652", `<h1 id="h">Hello CDP</h1><p>fixture-text-652</p>`))
	}))
	t.Cleanup(fixture.Close)

	port, _ := startServer(t)

	runNode := func(script, passMarker string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, node, append([]string{filepath.Join("testdata", script)}, args...)...)
		cmd.Env = append(os.Environ(), "NODE_PATH="+nodePath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node %s failed: %v\n%s", script, err, out)
		}
		if !strings.Contains(string(out), passMarker) {
			t.Fatalf("node %s did not report %q:\n%s", script, passMarker, out)
		}
	}

	// Playwright connects over the /cdp/<token> base URL.
	runNode("playwright_e2e.js", "PLAYWRIGHT E2E PASS",
		"http://127.0.0.1:"+port+"/cdp/"+testToken, fixture.URL)

	// Puppeteer connects with the webSocketDebuggerUrl of
	// /json/version, which carries the token as a query.
	version := getObject(t, "http://127.0.0.1:"+port+"/json/version", testToken)
	wsURL, ok := version["webSocketDebuggerUrl"].(string)
	if !ok || wsURL == "" {
		t.Fatalf("/json/version has no webSocketDebuggerUrl: %v", version)
	}
	runNode("puppeteer_e2e.js", "PUPPETEER E2E PASS", wsURL, fixture.URL)
}
