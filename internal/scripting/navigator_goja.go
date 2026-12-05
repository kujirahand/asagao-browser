//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/dop251/goja"
)

// installNavigator exposes the read-only navigator object on the global
// scope (navigator / window.navigator).
func (s *gojaSession) installNavigator() {
	vm := s.vm
	info := newNavigatorInfo()
	nav := vm.NewObject()

	ro := func(name string, v any) {
		val := vm.ToValue(v)
		nav.DefineAccessorProperty(name, vm.ToValue(func() goja.Value { return val }),
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}

	// userAgent and appVersion are read from the session on each access:
	// the host sets the configured User-Agent (Issue #393) after the
	// session is created, and installNavigator runs before that, so a
	// value captured here would always be the default. The host sets it
	// once, before the initial scripts run, so scripts never observe a
	// change.
	nav.DefineAccessorProperty("userAgent", vm.ToValue(func() goja.Value {
		return vm.ToValue(s.ua())
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	nav.DefineAccessorProperty("appVersion", vm.ToValue(func() goja.Value {
		return vm.ToValue(strings.TrimPrefix(s.ua(), "Mozilla/"))
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	ro("appName", info.AppName)
	ro("appCodeName", info.AppCodeName)
	ro("product", info.Product)
	ro("productSub", info.ProductSub)
	ro("vendor", info.Vendor)
	ro("vendorSub", info.VendorSub)
	ro("platform", info.Platform)
	ro("language", info.Language)

	// Return a fresh array on each access so scripts cannot mutate the
	// underlying slice shared across reads.
	nav.DefineAccessorProperty("languages", vm.ToValue(func() goja.Value {
		arr := make([]any, len(info.Languages))
		for i, l := range info.Languages {
			arr[i] = l
		}
		return vm.NewArray(arr...)
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	ro("onLine", info.OnLine)
	ro("cookieEnabled", info.CookieEnabled)
	ro("hardwareConcurrency", info.HardwareConcurrency)
	ro("maxTouchPoints", info.MaxTouchPoints)
	ro("webdriver", info.Webdriver)
	nav.DefineAccessorProperty("doNotTrack", vm.ToValue(func() goja.Value { return goja.Null() }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	nav.Set("javaEnabled", func() bool { return false })
	nav.Set("sendBeacon", func(call goja.FunctionCall) goja.Value {
		msg := "navigator.sendBeacon is not supported"
		if len(call.Arguments) > 0 {
			msg += ": " + call.Argument(0).String()
		}
		s.log("warn", msg)
		return vm.ToValue(false)
	})

	if clipboardOriginAllowed(s.pageURL) {
		ro("clipboard", s.newClipboardObject())
	}

	vm.GlobalObject().DefineAccessorProperty("navigator", vm.ToValue(func() goja.Value { return nav }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
}
