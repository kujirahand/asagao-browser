package netload

import (
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

func TestNewClientUsesReqguard(t *testing.T) {
	c := NewClient()
	if _, ok := c.Transport.(*reqguard.Transport); !ok {
		t.Fatalf("NewClient transport = %T, want *reqguard.Transport", c.Transport)
	}
}

func TestPersistentClientUsesReqguard(t *testing.T) {
	c, err := NewPersistentClient(filepath.Join(t.TempDir(), "cookies.json"))
	if err != nil {
		t.Fatal(err)
	}
	ct, ok := c.Transport.(*cookieTransport)
	if !ok {
		t.Fatalf("persistent transport = %T, want *cookieTransport", c.Transport)
	}
	if _, ok := ct.base.(*reqguard.Transport); !ok {
		t.Fatalf("cookieTransport.base = %T, want *reqguard.Transport", ct.base)
	}
}
