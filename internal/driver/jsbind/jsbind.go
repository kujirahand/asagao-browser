//go:build asagao_js

// Package jsbind binds a driver.Driver to a dedicated JavaScript
// runtime for control scripts (Issue #287, stage 1). The runtime is
// created fresh for each run and is strictly separate from any page
// runtime: the globals installed here (driver, Builder, By, until,
// Key, asagao.args, console) exist only in the control runtime, and
// no jswani value ever crosses between the two runtimes — only Go
// values and JSON do. The binding is a thin skin over internal/driver.
//
// Since Issue #305 the API is promise-based, like
// selenium-webdriver: every driver and element method runs its
// operation when called and returns a Promise that is already
// resolved with the result (or rejected with the Selenium-named
// error), so scripts use await throughout. User scripts run wrapped
// in an async function, which is what makes top-level await work.
package jsbind

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/jswani-go/jswani"
)

type Binding struct {
	driver  *driver.Driver
	factory func() (*driver.Driver, error)
	vm      *jswani.Runtime
	args    []string
	stdout  io.Writer
	stderr  io.Writer

	// waitPoll is the JavaScript polling loop driver.wait uses for
	// function conditions (see installWaitPoll).
	waitPoll jswani.Callable

	// Registries keep Go handles on the Go side: scripts only ever
	// see a numeric id, never the *driver.Element / driver.Condition
	// itself, so a script cannot reach through a wrapper into the
	// page's DOM or bypass the driver's checks (Codex Sol review).
	nextID     int64
	elements   map[int64]*driver.Element
	conditions map[int64]driver.Condition
}

func New(d *driver.Driver, args []string, stdout, stderr io.Writer) *Binding {
	b := &Binding{
		driver:     d,
		vm:         jswani.New(),
		args:       append([]string(nil), args...),
		stdout:     stdout,
		stderr:     stderr,
		elements:   map[int64]*driver.Element{},
		conditions: map[int64]driver.Condition{},
	}
	b.install()
	return b
}

// SetDriverFactory installs the constructor Builder.build() uses to
// create additional drivers (each over its own new tab). Without a
// factory, build() throws.
func (b *Binding) SetDriverFactory(f func() (*driver.Driver, error)) {
	b.factory = f
}

func (b *Binding) Runtime() *jswani.Runtime {
	return b.vm
}

// runHarness is a small closure that records how a wrapped user
// script's promise settles. It is evaluated fresh for every
// RunScript call and the resulting object is kept on the Go side
// only, so script code cannot see, overwrite or collide with the
// completion state (Codex Sol review of PR for Issue #305).
const runHarness = `(() => {
  let state = 0;
  let errText = "";
  return {
    set(p) {
      p.then(
        () => { state = 1; },
        (e) => {
          state = 2;
          try {
            errText = (e && e.stack) ? String(e.stack) : String(e);
          } catch (_) {
            errText = "unknown error";
          }
        });
    },
    get() { return state + "\n" + errText; },
  };
})()`

// RunScript runs source as a control script. The source is wrapped
// in an async function so top-level await works; the run ends when
// the wrapped function's promise settles, and a rejection becomes
// the returned error. Because every binding promise is settled by
// the operation itself (synchronously, before the method returns),
// jswani drains the microtask queue whenever control returns to the
// evaluator, so by the time the harness is read the promise has
// settled — unless user code created a promise that never settles
// (for example new Promise(() => {})), which is reported as such.
func (b *Binding) RunScript(name, source string) error {
	source = stripHashbang(source)
	harnessVal, err := b.vm.RunScript(name+" (harness)", runHarness)
	if err != nil {
		return err
	}
	harness := harnessVal.ToObject(b.vm)
	set, _ := jswani.AssertFunction(harness.Get("set"))
	get, _ := jswani.AssertFunction(harness.Get("get"))
	if set == nil || get == nil {
		return errors.New("jsbind: run harness is broken")
	}
	promise, err := b.vm.RunScript(name, "(async () => {\n"+source+"\n})()")
	if err != nil {
		var exc *jswani.Exception
		if errors.As(err, &exc) {
			return fmt.Errorf("%s", exc.String())
		}
		return err
	}
	if _, err := set(jswani.Undefined(), promise); err != nil {
		return err
	}
	stateVal, err := get(jswani.Undefined())
	if err != nil {
		return err
	}
	state, errText, _ := strings.Cut(stateVal.String(), "\n")
	switch state {
	case "1":
		return nil
	case "2":
		return errors.New(errText)
	default:
		return errors.New("jsbind: script did not finish: a promise never settled")
	}
}

// stripHashbang removes a leading "#!" line: a hashbang is only
// valid at the very start of a file, and wrapping moves the user's
// first line away from there (Codex Sol review).
func stripHashbang(source string) string {
	if !strings.HasPrefix(source, "#!") {
		return source
	}
	if i := strings.IndexByte(source, '\n'); i >= 0 {
		return source[i+1:]
	}
	return ""
}

func (b *Binding) RunFile(path string) error {
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return b.RunScript(path, string(source))
}

func (b *Binding) install() {
	global := b.vm.GlobalObject()

	_ = global.Set("driver", b.newDriverObject(b.driver))
	_ = global.Set("By", b.newByObject())
	_ = global.Set("until", b.newUntilObject())
	_ = global.Set("Key", map[string]string{
		"ENTER": driver.EnterKey,
	})
	_ = global.Set("asagao", b.newAsagaoObject())
	_ = global.Set("console", b.newConsoleObject())
	b.installBuilder(global)
	b.installWaitPoll(global)
}

// installWaitPoll defines the JavaScript polling loop that
// driver.wait uses when the condition is a JavaScript function. The
// loop cannot live in Go: a function condition may itself await
// driver calls, and those awaits only make progress when control
// returns to the script evaluator between polls — a blocking Go
// loop would freeze the microtask queue and deadlock the wait.
// Registry (until.*) conditions stay on the Go polling loop, which
// never awaits anything. The sleep function is captured in a
// closure and its global removed again.
func (b *Binding) installWaitPoll(global *jswani.Object) {
	_ = global.Set("__asagaoSleep", func(call jswani.FunctionCall) jswani.Value {
		time.Sleep(time.Duration(call.Argument(0).ToInteger()) * time.Millisecond)
		return jswani.Undefined()
	})
	_, err := b.vm.RunScript("jsbind-waitpoll", `
globalThis.__asagaoWaitPoll = (function (sleep) {
  return async function (drv, cond, timeoutMs, message) {
    const start = Date.now();
    const deadline = start + timeoutMs;
    const timeoutError = function () {
      const err = new Error((message ? message + ": " : "") +
        "condition was not met within " + timeoutMs + "ms");
      err.name = "TimeoutError";
      return err;
    };
    for (;;) {
      let v;
      let err;
      let hasErr = false;
      try {
        v = cond(drv);
        if (v && typeof v.then === "function") {
          // Await the condition's promise without giving up the
          // deadline: one microtask turn drains every continuation
          // the (synchronously settled) binding promises can
          // produce, so a promise still pending after that waits
          // on something that does not exist in this runtime. Poll
          // its settlement in 50ms steps until the deadline.
          let settled = false;
          let rejected = false;
          let value;
          let rerr;
          v.then(
            function (x) { settled = true; value = x; },
            function (e) { settled = true; rejected = true; rerr = e; });
          while (!settled) {
            await null;
            if (!settled) {
              if (Date.now() >= deadline) { throw timeoutError(); }
              sleep(50);
            }
          }
          if (rejected) { throw rerr; }
          v = value;
        }
      } catch (e) {
        if (e && e.name === "TimeoutError") { throw e; }
        err = e;
        hasErr = true;
      }
      if (hasErr) {
        if (err && (err.name === "NoSuchElementError" || err.name === "StaleElementReferenceError")) {
          v = false;
        } else {
          throw err;
        }
      }
      if (v) { return v; }
      if (Date.now() >= deadline) { throw timeoutError(); }
      sleep(50);
    }
  };
})(globalThis.__asagaoSleep);
delete globalThis.__asagaoSleep;
`)
	if err != nil {
		panic(err)
	}
	poll, ok := jswani.AssertFunction(b.vm.Get("__asagaoWaitPoll"))
	if !ok {
		panic("jsbind: wait poller missing")
	}
	b.waitPoll = poll
	_, _ = b.vm.RunScript("jsbind-waitpoll-cleanup", "delete globalThis.__asagaoWaitPoll;")
}

// installBuilder defines the Builder class. The factory function is
// captured in a closure and its global is removed again, so scripts
// cannot call it directly.
func (b *Binding) installBuilder(global *jswani.Object) {
	_ = global.Set("__asagaoNewDriver", func(jswani.FunctionCall) jswani.Value {
		if b.factory == nil {
			b.throw(fmt.Errorf("Builder: this run cannot create additional drivers"))
		}
		d, err := b.factory()
		if err != nil {
			b.throw(err)
		}
		return b.newDriverObject(d).Val()
	})
	_, err := b.vm.RunScript("jsbind-builder", `
globalThis.Builder = (function (factory) {
  return class Builder {
    forBrowser() { return this; }
    withCapabilities() { return this; }
    build() { return factory(); }
  };
})(globalThis.__asagaoNewDriver);
delete globalThis.__asagaoNewDriver;
`)
	if err != nil {
		panic(err)
	}
}

// newAsagaoObject builds the asagao global: the script arguments and
// the file API (Issue #305). Paths are relative to the process
// working directory, and the file methods return promises like the
// rest of the API.
func (b *Binding) newAsagaoObject() *jswani.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("args", b.args)
	_ = obj.Set("readFile", func(call jswani.FunctionCall) jswani.Value {
		data, err := os.ReadFile(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(string(data)))
	})
	_ = obj.Set("writeFile", func(call jswani.FunctionCall) jswani.Value {
		err := os.WriteFile(call.Argument(0).String(), []byte(call.Argument(1).String()), 0o644)
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(jswani.Undefined())
	})
	return obj
}

// driverHandle is one JS driver object and the Go driver behind it.
// The prebuilt global driver and every Builder-built driver get
// their own handle (and their own tab).
type driverHandle struct {
	b   *Binding
	d   *driver.Driver
	obj *jswani.Object
}

func (b *Binding) newDriverObject(d *driver.Driver) *jswani.Object {
	h := &driverHandle{b: b, d: d}
	obj := b.vm.NewObject()
	h.obj = obj

	_ = obj.Set("get", func(call jswani.FunctionCall) jswani.Value {
		return b.promiseErr(h.d.Get(call.Argument(0).String()))
	})
	_ = obj.Set("getCurrentUrl", func(jswani.FunctionCall) jswani.Value {
		return b.resolved(b.vm.ToValue(h.d.CurrentURL()))
	})
	_ = obj.Set("getTitle", func(jswani.FunctionCall) jswani.Value {
		return b.resolved(b.vm.ToValue(h.d.Title()))
	})
	_ = obj.Set("getPageSource", func(jswani.FunctionCall) jswani.Value {
		return b.resolved(b.vm.ToValue(h.d.PageSource()))
	})
	_ = obj.Set("navigate", func(jswani.FunctionCall) jswani.Value {
		return h.newNavigationObject().Val()
	})
	_ = obj.Set("findElement", func(call jswani.FunctionCall) jswani.Value {
		el, err := h.d.FindElement(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.wrapElement(el))
	})
	_ = obj.Set("findElements", func(call jswani.FunctionCall) jswani.Value {
		elements, err := h.d.FindElements(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		values := make([]any, len(elements))
		for i, el := range elements {
			values[i] = b.wrapElement(el)
		}
		return b.resolved(b.vm.ToValue(values))
	})
	_ = obj.Set("wait", func(call jswani.FunctionCall) jswani.Value {
		// A JavaScript function condition is polled by the
		// JavaScript loop (see installWaitPoll); until.* registry
		// conditions go through the Go Wait.
		if _, ok := jswani.AssertFunction(call.Argument(0)); ok {
			message := jswani.Undefined()
			if len(call.Arguments) > 2 {
				message = call.Argument(2)
			}
			v, err := b.waitPoll(jswani.Undefined(), h.obj.Val(), call.Argument(0), call.Argument(1), message)
			if err != nil {
				b.throw(err)
			}
			return v
		}
		cond := h.unwrapCondition(call.Argument(0))
		timeout := time.Duration(call.Argument(1).ToInteger()) * time.Millisecond
		message := ""
		if len(call.Arguments) > 2 {
			message = call.Argument(2).String()
		}
		result, err := h.d.Wait(cond, timeout, message)
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.wrapResult(result))
	})
	_ = obj.Set("executeScript", func(call jswani.FunctionCall) jswani.Value {
		args := make([]any, 0, len(call.Arguments)-1)
		for _, arg := range call.Arguments[1:] {
			args = append(args, arg.Export())
		}
		result, err := h.d.ExecuteScript(call.Argument(0).String(), args...)
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(result))
	})
	_ = obj.Set("takeScreenshot", func(jswani.FunctionCall) jswani.Value {
		data, err := h.d.TakeScreenshot()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(base64.StdEncoding.EncodeToString(data)))
	})
	_ = obj.Set("saveScreenshot", func(call jswani.FunctionCall) jswani.Value {
		return b.promiseErr(h.d.SaveScreenshot(call.Argument(0).String()))
	})
	_ = obj.Set("manage", func(jswani.FunctionCall) jswani.Value {
		return h.newManageObject().Val()
	})
	_ = obj.Set("quit", func(jswani.FunctionCall) jswani.Value {
		h.d.Quit()
		return b.resolved(jswani.Undefined())
	})

	return obj
}

func (h *driverHandle) newNavigationObject() *jswani.Object {
	b := h.b
	obj := b.vm.NewObject()
	_ = obj.Set("back", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(h.d.Back())
	})
	_ = obj.Set("forward", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(h.d.Forward())
	})
	_ = obj.Set("refresh", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(h.d.Refresh())
	})
	return obj
}

func (h *driverHandle) newManageObject() *jswani.Object {
	b := h.b
	obj := b.vm.NewObject()
	_ = obj.Set("setTimeouts", func(call jswani.FunctionCall) jswani.Value {
		timeouts := call.Argument(0).ToObject(b.vm)
		h.d.SetTimeouts(
			durationProperty(timeouts, "implicit"),
			durationProperty(timeouts, "pageLoad"),
			durationProperty(timeouts, "script"),
		)
		return b.resolved(jswani.Undefined())
	})
	_ = obj.Set("getTimeouts", func(jswani.FunctionCall) jswani.Value {
		implicit, pageLoad, script := h.d.Timeouts()
		return b.resolved(b.vm.ToValue(map[string]int64{
			"implicit": implicit.Milliseconds(),
			"pageLoad": pageLoad.Milliseconds(),
			"script":   script.Milliseconds(),
		}))
	})
	return obj
}

func (b *Binding) newByObject() *jswani.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("css", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.CSS(call.Argument(0).String()))
	})
	_ = obj.Set("id", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.ID(call.Argument(0).String()))
	})
	_ = obj.Set("name", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.Name(call.Argument(0).String()))
	})
	_ = obj.Set("className", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.ClassName(call.Argument(0).String()))
	})
	_ = obj.Set("tagName", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.TagName(call.Argument(0).String()))
	})
	_ = obj.Set("linkText", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.LinkText(call.Argument(0).String()))
	})
	_ = obj.Set("partialLinkText", func(call jswani.FunctionCall) jswani.Value {
		return b.vm.ToValue(driver.PartialLinkText(call.Argument(0).String()))
	})
	return obj
}

func (b *Binding) newUntilObject() *jswani.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("elementLocated", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.ElementLocated(b.unwrapLocator(call.Argument(0))))
	})
	_ = obj.Set("elementIsVisible", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.ElementIsVisible(b.unwrapElement(call.Argument(0))))
	})
	_ = obj.Set("elementTextContains", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.ElementTextContains(
			b.unwrapElement(call.Argument(0)),
			call.Argument(1).String(),
		))
	})
	_ = obj.Set("titleIs", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.TitleIs(call.Argument(0).String()))
	})
	_ = obj.Set("titleContains", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.TitleContains(call.Argument(0).String()))
	})
	_ = obj.Set("urlIs", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.URLIs(call.Argument(0).String()))
	})
	_ = obj.Set("urlContains", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.URLContains(call.Argument(0).String()))
	})
	_ = obj.Set("stalenessOf", func(call jswani.FunctionCall) jswani.Value {
		return b.wrapCondition(driver.StalenessOf(b.unwrapElement(call.Argument(0))))
	})
	return obj
}

func (b *Binding) newConsoleObject() *jswani.Object {
	obj := b.vm.NewObject()
	write := func(w io.Writer) func(jswani.FunctionCall) jswani.Value {
		return func(call jswani.FunctionCall) jswani.Value {
			parts := make([]string, len(call.Arguments))
			for i, arg := range call.Arguments {
				parts[i] = arg.String()
			}
			_, _ = fmt.Fprintln(w, strings.Join(parts, " "))
			return jswani.Undefined()
		}
	}
	_ = obj.Set("log", write(b.stdout))
	_ = obj.Set("info", write(b.stdout))
	_ = obj.Set("warn", write(b.stderr))
	_ = obj.Set("error", write(b.stderr))
	return obj
}

func (b *Binding) wrapElement(el *driver.Element) jswani.Value {
	obj := b.vm.NewObject()
	b.nextID++
	_ = obj.Set("_asagaoId", b.nextID)
	b.elements[b.nextID] = el

	_ = obj.Set("click", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(el.Click())
	})
	_ = obj.Set("sendKeys", func(call jswani.FunctionCall) jswani.Value {
		text := ""
		for _, arg := range call.Arguments {
			text += arg.String()
		}
		return b.promiseErr(el.SendKeys(text))
	})
	_ = obj.Set("clear", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(el.Clear())
	})
	_ = obj.Set("submit", func(jswani.FunctionCall) jswani.Value {
		return b.promiseErr(el.Submit())
	})
	_ = obj.Set("getText", func(jswani.FunctionCall) jswani.Value {
		text, err := el.Text()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(text))
	})
	_ = obj.Set("getAttribute", func(call jswani.FunctionCall) jswani.Value {
		value, ok, err := el.Attribute(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		if !ok {
			return b.resolved(jswani.Null())
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getProperty", func(call jswani.FunctionCall) jswani.Value {
		value, err := el.Property(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isDisplayed", func(jswani.FunctionCall) jswani.Value {
		value, err := el.IsDisplayed()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isEnabled", func(jswani.FunctionCall) jswani.Value {
		value, err := el.IsEnabled()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isSelected", func(jswani.FunctionCall) jswani.Value {
		value, err := el.IsSelected()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getTagName", func(jswani.FunctionCall) jswani.Value {
		value, err := el.TagName()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getRect", func(jswani.FunctionCall) jswani.Value {
		rect, err := el.Rect()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.rectValue(rect))
	})
	_ = obj.Set("findElement", func(call jswani.FunctionCall) jswani.Value {
		child, err := el.FindElement(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.wrapElement(child))
	})
	_ = obj.Set("findElements", func(call jswani.FunctionCall) jswani.Value {
		children, err := el.FindElements(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		values := make([]any, len(children))
		for i, child := range children {
			values[i] = b.wrapElement(child)
		}
		return b.resolved(b.vm.ToValue(values))
	})

	return obj.Val()
}

func (b *Binding) unwrapElement(value jswani.Value) *driver.Element {
	if el := b.tryUnwrapElement(value); el != nil {
		return el
	}
	b.throw(fmt.Errorf("expected an Element"))
	return nil
}

func (b *Binding) unwrapLocator(value jswani.Value) driver.Locator {
	loc, ok := value.Export().(driver.Locator)
	if !ok {
		b.throw(fmt.Errorf("expected a locator"))
	}
	return loc
}

func (b *Binding) wrapCondition(cond driver.Condition) jswani.Value {
	obj := b.vm.NewObject()
	b.nextID++
	_ = obj.Set("_asagaoId", b.nextID)
	b.conditions[b.nextID] = cond
	return obj.Val()
}

// unwrapCondition turns a JS wait argument into a Go condition.
// Only until.* registry values reach here: JavaScript function
// conditions are intercepted by driver.wait and polled in
// JavaScript (see installWaitPoll).
func (h *driverHandle) unwrapCondition(value jswani.Value) driver.Condition {
	b := h.b
	obj, ok := value.AsObject()
	if !ok {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	idv := obj.Get("_asagaoId")
	if idv.IsZero() {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	cond, ok := b.conditions[idv.ToInteger()]
	if !ok {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	return cond
}

func (b *Binding) tryUnwrapElement(value jswani.Value) *driver.Element {
	obj, ok := value.AsObject()
	if !ok {
		return nil
	}
	idv := obj.Get("_asagaoId")
	if idv.IsZero() {
		return nil
	}
	return b.elements[idv.ToInteger()]
}

func (b *Binding) wrapResult(value any) jswani.Value {
	if el, ok := value.(*driver.Element); ok {
		return b.wrapElement(el)
	}
	return b.vm.ToValue(value)
}

func (b *Binding) rectValue(rect browser.Rect) jswani.Value {
	return b.vm.ToValue(map[string]float64{
		"x":      rect.X,
		"y":      rect.Y,
		"width":  rect.Width,
		"height": rect.Height,
	})
}

// resolved returns a promise already resolved with v.
func (b *Binding) resolved(v jswani.Value) jswani.Value {
	p, resolve, _ := b.vm.NewPromise()
	_ = resolve(v)
	return b.vm.ToValue(p)
}

// rejected returns a promise already rejected with err as a
// JavaScript Error carrying the Selenium-style name.
func (b *Binding) rejected(err error) jswani.Value {
	p, _, reject := b.vm.NewPromise()
	_ = reject(b.errorValue(err))
	return b.vm.ToValue(p)
}

// promiseErr settles a promise by err alone: rejected on failure,
// resolved with undefined on success.
func (b *Binding) promiseErr(err error) jswani.Value {
	if err != nil {
		return b.rejected(err)
	}
	return b.resolved(jswani.Undefined())
}

// errorValue builds the JavaScript Error for err, naming it after
// the Selenium-style driver error when err is one.
func (b *Binding) errorValue(err error) jswani.Value {
	obj := b.vm.NewGoError(err)
	var derr *driver.Error
	if errors.As(err, &derr) {
		_ = obj.Set("name", derr.Name)
	}
	return obj.Val()
}

func (b *Binding) throw(err error) {
	panic(b.errorValue(err))
}

// durationProperty reads a millisecond timeout from a setTimeouts
// object; a missing property is -1, which SetTimeouts treats as
// "leave it alone".
func durationProperty(obj *jswani.Object, name string) time.Duration {
	value := obj.Get(name)
	if value.IsZero() || jswani.IsUndefined(value) || jswani.IsNull(value) {
		return -1
	}
	return time.Duration(value.ToInteger()) * time.Millisecond
}
