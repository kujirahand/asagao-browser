//go:build asagao_js

package tests

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// TestRequestGuardAgainstDummyServer is the Issue #142 end-to-end
// check: a Python dummy server (tests/testdata/dummy_server.py)
// serves a page that tries hard to make the browser repeat requests —
// the same image referenced four times, two concurrent fetch() calls
// for one URL, and an EventSource against a 429 endpoint — and counts
// what actually arrives. The guarded client stack (netload +
// reqguard) must keep every count at 1.
func TestRequestGuardAgainstDummyServer(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	script, err := filepath.Abs("testdata/dummy_server.py")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, script, "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()

	// The server prints "PORT <n>" once it is listening.
	portCh := make(chan int, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if f := strings.Fields(sc.Text()); len(f) == 2 && f[0] == "PORT" {
				if n, err := strconv.Atoi(f[1]); err == nil {
					portCh <- n
					return
				}
			}
		}
	}()
	var port int
	select {
	case port = <-portCh:
	case <-time.After(10 * time.Second):
		t.Fatal("dummy server did not start")
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)

	counts := func() map[string]int {
		resp, err := http.Get(base + "/__counts")
		if err != nil {
			return nil
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		m := map[string]int{}
		_ = json.Unmarshal(b, &m)
		return m
	}

	// Load the page through the real loader (guarded client).
	loader := &netload.Loader{Client: netload.NewClient()}
	nd, err := loader.Load(context.Background(), netload.Request{URL: base + "/page.html"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	defer nd.Cleanup()

	// Run the page's scripts through the real browser pipeline.
	parsed, err := giobackend.ParseFileAt(nd.Path, nd.Base)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Session != nil {
		defer parsed.Session.Close()
	}

	// Wait until the script's fetch and EventSource attempts have
	// reached the server, then give any erroneous repeats time to
	// happen before taking the final count.
	deadline := time.Now().Add(10 * time.Second)
	for {
		c := counts()
		if c["/api"] >= 1 && c["/sse"] >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("script requests never arrived; counts=%v", c)
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(2 * time.Second)

	c := counts()
	for path, want := range map[string]int{
		"/page.html": 1,
		"/style.css": 1,
		"/app.js":    1,
		"/img.png":   1, // referenced 4 times (3 <img> + 1 CSS url())
		"/api":       1, // two concurrent fetch() calls, coalesced
		"/sse":       1, // EventSource vs 429 + Retry-After: 30
	} {
		if got := c[path]; got != want {
			t.Errorf("server saw %s %d times, want %d (all counts: %v)", path, got, want, c)
		}
	}
}
