package netload

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/proxycfg"
)

// TestNewClientThroughProxyEnv checks the wiring of Issue #369:
// a client from NewClient sends its requests through the proxy
// named by ASAGAO_PROXY.
func TestNewClientThroughProxyEnv(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "http://asagao.test/" {
			t.Errorf("proxy got request for %q", r.URL)
		}
		io.WriteString(w, "via proxy")
	}))
	defer proxy.Close()

	t.Setenv(proxycfg.EnvVar, proxy.URL)
	resp, err := NewClient().Get("http://asagao.test/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "via proxy" {
		t.Errorf("body = %q, want the proxy response", body)
	}
}
