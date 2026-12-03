//go:build asagao_js

package scripting

import (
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

	ro("userAgent", info.UserAgent)
	ro("appName", info.AppName)
	ro("appCodeName", info.AppCodeName)
	ro("appVersion", info.AppVersion)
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

	clipboardText := ""
	cb := vm.NewObject()
	cb.Set("writeText", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) > 0 {
			clipboardText = call.Argument(0).String()
		} else {
			clipboardText = ""
		}
		p, resolve, _ := vm.NewPromise()
		_ = resolve(goja.Undefined())
		return vm.ToValue(p)
	})
	cb.Set("readText", func(call goja.FunctionCall) goja.Value {
		p, resolve, _ := vm.NewPromise()
		_ = resolve(vm.ToValue(clipboardText))
		return vm.ToValue(p)
	})
	nav.DefineAccessorProperty("clipboard", vm.ToValue(func() goja.Value { return cb }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	vm.GlobalObject().DefineAccessorProperty("navigator", vm.ToValue(func() goja.Value { return nav }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
}
