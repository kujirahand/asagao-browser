package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func TestWaitOptionsValidate(t *testing.T) {
	base := WaitOptions{Timeout: 10 * time.Second, Settle: 300 * time.Millisecond}
	if err := base.Validate(true); err != nil {
		t.Fatalf("base.Validate(true) = %v", err)
	}
	if base.HasExplicitWait() {
		t.Error("base.HasExplicitWait() = true, want false")
	}

	cases := []struct {
		name  string
		opts  WaitOptions
		runJS bool
		want  string
	}{
		{
			name:  "zero timeout",
			opts:  WaitOptions{Timeout: 0, Settle: 0},
			runJS: true,
			want:  "-timeout",
		},
		{
			name:  "negative settle",
			opts:  WaitOptions{Timeout: time.Second, Settle: -time.Millisecond},
			runJS: true,
			want:  "-settle",
		},
		{
			name:  "negative wait-timeout",
			opts:  WaitOptions{Timeout: time.Second, WaitTimeout: -time.Millisecond},
			runJS: true,
			want:  "-wait-timeout",
		},
		{
			name:  "negative wait-ms",
			opts:  WaitOptions{Timeout: time.Second, Delay: -time.Millisecond},
			runJS: true,
			want:  "-wait-ms",
		},
		{
			name: "invalid selector",
			// "div[broken" would be valid: EOF closes the
			// attribute block (CSS Syntax). An empty
			// attribute selector is not.
			opts:  WaitOptions{Timeout: time.Second, Selector: "div[]"},
			runJS: true,
			want:  "-wait-selector",
		},
		{
			name:  "wait-script with nojs",
			opts:  WaitOptions{Timeout: time.Second, Script: "true"},
			runJS: false,
			want:  "-wait-script",
		},
	}
	for _, tc := range cases {
		err := tc.opts.Validate(tc.runJS)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate = %v, want error containing %q", tc.name, err, tc.want)
		}
	}
}

func TestWaitPageStaticNoJS(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><body><div class="ready">ok</div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sess := scripting.NewSession(doc, nil, nil, nil)
	defer sess.Close()

	// Matching selector succeeds immediately even without JS.
	opts := WaitOptions{
		Selector: ".ready",
		Timeout:  2 * time.Second,
	}
	if err := WaitPage(doc, sess, false, opts, nil); err != nil {
		t.Fatalf("WaitPage(.ready, jsOn=false) = %v", err)
	}

	// Missing selector fails immediately without waiting for timeout when JS is off.
	start := time.Now()
	opts.Selector = ".missing"
	err = WaitPage(doc, sess, false, opts, nil)
	if err == nil || !strings.Contains(err.Error(), "JavaScript is disabled") {
		t.Fatalf("WaitPage(.missing, jsOn=false) = %v, want disabled-JS error", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("WaitPage(.missing, jsOn=false) took %v, expected immediate failure", elapsed)
	}

	// -wait-script without JS returns an error.
	err = WaitPage(doc, sess, false, WaitOptions{Script: "true", Timeout: time.Second}, nil)
	if err == nil || !strings.Contains(err.Error(), "asagao_js") {
		t.Fatalf("WaitPage(script, jsOn=false) = %v, want asagao_js error", err)
	}

	// -wait-ms sleeps even when JS is off.
	start = time.Now()
	err = WaitPage(doc, sess, false, WaitOptions{Delay: 40 * time.Millisecond, Timeout: time.Second}, nil)
	if err != nil {
		t.Fatalf("WaitPage(delay) = %v", err)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Errorf("WaitPage(delay=40ms) took %v, want >= 30ms", elapsed)
	}
}
