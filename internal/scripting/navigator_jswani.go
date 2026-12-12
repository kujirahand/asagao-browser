//go:build asagao_js

package scripting

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// installNavigator exposes the read-only navigator object on the global
// scope (navigator / window.navigator).
func (s *jswaniSession) installNavigator() {
	vm := s.vm
	info := newNavigatorInfo()
	nav := vm.NewObject()

	ro := func(name string, v any) {
		val := vm.ToValue(v)
		nav.DefineAccessorProperty(name, vm.ToValue(func() jswani.Value { return val }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}

	// userAgent and appVersion are read from the session on each access:
	// the host sets the configured User-Agent (Issue #393) after the
	// session is created, and installNavigator runs before that, so a
	// value captured here would always be the default. The host sets it
	// once, before the initial scripts run, so scripts never observe a
	// change.
	nav.DefineAccessorProperty("userAgent", vm.ToValue(func() jswani.Value {
		return vm.ToValue(s.ua())
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	nav.DefineAccessorProperty("appVersion", vm.ToValue(func() jswani.Value {
		return vm.ToValue(strings.TrimPrefix(s.ua(), "Mozilla/"))
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	ro("appName", info.AppName)
	ro("appCodeName", info.AppCodeName)
	ro("product", info.Product)
	ro("productSub", info.ProductSub)
	ro("vendor", info.Vendor)
	ro("vendorSub", info.VendorSub)
	ro("platform", info.Platform)
	// language and languages are read from the session on each access
	// for the same reason as userAgent (Issue #458).
	nav.DefineAccessorProperty("language", vm.ToValue(func() jswani.Value {
		return vm.ToValue(s.languages()[0])
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	// Return a fresh array on each access so scripts cannot mutate the
	// underlying slice shared across reads.
	nav.DefineAccessorProperty("languages", vm.ToValue(func() jswani.Value {
		langs := s.languages()
		arr := make([]any, len(langs))
		for i, l := range langs {
			arr[i] = l
		}
		return vm.NewArray(arr...).Val()
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	ro("onLine", info.OnLine)
	ro("cookieEnabled", info.CookieEnabled)
	ro("hardwareConcurrency", info.HardwareConcurrency)
	ro("maxTouchPoints", info.MaxTouchPoints)
	ro("webdriver", info.Webdriver)
	nav.DefineAccessorProperty("doNotTrack", vm.ToValue(func() jswani.Value { return jswani.Null() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	nav.Set("javaEnabled", func() bool { return false })
	// sendBeacon queues a fire-and-forget POST (Issue #397). The result
	// never reaches the script: true only means the request was accepted.
	nav.Set("sendBeacon", func(call jswani.FunctionCall) jswani.Value {
		raw := ""
		if a := call.Argument(0); !jswani.IsUndefined(a) && !jswani.IsNull(a) {
			raw = a.String()
		}
		if raw == "" {
			return vm.ToValue(false)
		}
		target, err := resolveXHRURL(s.resolveBaseURL(), raw)
		if err != nil {
			return vm.ToValue(false)
		}
		body, contentType := s.extractBodyBytes(call.Argument(1))
		if len(body) > 64*1024 {
			return vm.ToValue(false)
		}
		hdrs := http.Header{}
		hdrs.Set("User-Agent", s.ua())
		hdrs.Set("Accept-Language", s.acceptLanguage())
		if contentType != "" {
			hdrs.Set("Content-Type", contentType)
		}
		client := s.getHTTPClient()
		docURL := s.currentURL()
		go func() {
			// Deliberately not tied to s.ctx: a beacon is meant to
			// outlive the page that queued it.
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			executeCORSRequest(ctx, client, corsFetchRequest{
				Doc:     docURL,
				Method:  http.MethodPost,
				Target:  target,
				Headers: hdrs,
				Body:    body,
				// The Beacon specification sets the request's
				// credentials mode to "include" (Sol review, #397).
				Credentialed: true,
				Credentials:  credentialsModeForFlag(true),
			})
		}()
		return vm.ToValue(true)
	})

	if clipboardOriginAllowed(s.pageURL) {
		ro("clipboard", s.newClipboardObject())
	}

	vm.GlobalObject().DefineAccessorProperty("navigator", vm.ToValue(func() jswani.Value { return nav.Val() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}
