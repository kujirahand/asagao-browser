//go:build asagao_js

// Package jsbind binds a driver.Driver to a dedicated JavaScript
// runtime for control scripts (Issue #287, stage 1). The runtime is
// created fresh for each run and is strictly separate from any page
// runtime: the globals installed here (driver, Builder, By, until,
// Key, asagao.args, console) exist only in the control runtime, and
// no sobek value ever crosses between the two runtimes — only Go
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

	"github.com/grafana/sobek"
	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
)

type Binding struct {
	driver  *driver.Driver
	factory func() (*driver.Driver, error)
	vm      *sobek.Runtime
	args    []string
	stdout  io.Writer
	stderr  io.Writer

	// waitPoll is the JavaScript polling loop driver.wait uses for
	// function conditions (see installWaitPoll).
	waitPoll sobek.Callable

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
		vm:         sobek.New(),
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

func (b *Binding) Runtime() *sobek.Runtime {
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
// sobek drains the microtask queue whenever control returns to the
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
	set, _ := sobek.AssertFunction(harness.Get("set"))
	get, _ := sobek.AssertFunction(harness.Get("get"))
	if set == nil || get == nil {
		return errors.New("jsbind: run harness is broken")
	}
	promise, err := b.vm.RunScript(name, "(async () => {\n"+source+"\n})()")
	if err != nil {
		var exc *sobek.Exception
		if errors.As(err, &exc) {
			return fmt.Errorf("%s", exc.String())
		}
		return err
	}
	if _, err := set(sobek.Undefined(), promise); err != nil {
		return err
	}
	stateVal, err := get(sobek.Undefined())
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
func (b *Binding) installWaitPoll(global *sobek.Object) {
	_ = global.Set("__asagaoSleep", func(call sobek.FunctionCall) sobek.Value {
		time.Sleep(time.Duration(call.Argument(0).ToInteger()) * time.Millisecond)
		return sobek.Undefined()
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
	poll, ok := sobek.AssertFunction(b.vm.Get("__asagaoWaitPoll"))
	if !ok {
		panic("jsbind: wait poller missing")
	}
	b.waitPoll = poll
	_, _ = b.vm.RunScript("jsbind-waitpoll-cleanup", "delete globalThis.__asagaoWaitPoll;")
}

// installBuilder defines the Builder class. The factory function is
// captured in a closure and its global is removed again, so scripts
// cannot call it directly.
func (b *Binding) installBuilder(global *sobek.Object) {
	_ = global.Set("__asagaoNewDriver", func(sobek.FunctionCall) sobek.Value {
		if b.factory == nil {
			b.throw(fmt.Errorf("Builder: this run cannot create additional drivers"))
		}
		d, err := b.factory()
		if err != nil {
			b.throw(err)
		}
		return b.newDriverObject(d)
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
func (b *Binding) newAsagaoObject() *sobek.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("args", b.args)
	_ = obj.Set("readFile", func(call sobek.FunctionCall) sobek.Value {
		data, err := os.ReadFile(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(string(data)))
	})
	_ = obj.Set("writeFile", func(call sobek.FunctionCall) sobek.Value {
		err := os.WriteFile(call.Argument(0).String(), []byte(call.Argument(1).String()), 0o644)
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(sobek.Undefined())
	})
	return obj
}

// driverHandle is one JS driver object and the Go driver behind it.
// The prebuilt global driver and every Builder-built driver get
// their own handle (and their own tab).
type driverHandle struct {
	b   *Binding
	d   *driver.Driver
	obj *sobek.Object
}

func (b *Binding) newDriverObject(d *driver.Driver) *sobek.Object {
	h := &driverHandle{b: b, d: d}
	obj := b.vm.NewObject()
	h.obj = obj

	_ = obj.Set("get", func(call sobek.FunctionCall) sobek.Value {
		return b.promiseErr(h.d.Get(call.Argument(0).String()))
	})
	_ = obj.Set("getCurrentUrl", func(sobek.FunctionCall) sobek.Value {
		return b.resolved(b.vm.ToValue(h.d.CurrentURL()))
	})
	_ = obj.Set("getTitle", func(sobek.FunctionCall) sobek.Value {
		return b.resolved(b.vm.ToValue(h.d.Title()))
	})
	_ = obj.Set("getPageSource", func(sobek.FunctionCall) sobek.Value {
		return b.resolved(b.vm.ToValue(h.d.PageSource()))
	})
	_ = obj.Set("navigate", func(sobek.FunctionCall) sobek.Value {
		return h.newNavigationObject()
	})
	_ = obj.Set("findElement", func(call sobek.FunctionCall) sobek.Value {
		el, err := h.d.FindElement(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.wrapElement(el))
	})
	_ = obj.Set("findElements", func(call sobek.FunctionCall) sobek.Value {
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
	_ = obj.Set("wait", func(call sobek.FunctionCall) sobek.Value {
		// A JavaScript function condition is polled by the
		// JavaScript loop (see installWaitPoll); until.* registry
		// conditions go through the Go Wait.
		if _, ok := sobek.AssertFunction(call.Argument(0)); ok {
			message := sobek.Undefined()
			if len(call.Arguments) > 2 {
				message = call.Argument(2)
			}
			v, err := b.waitPoll(sobek.Undefined(), h.obj, call.Argument(0), call.Argument(1), message)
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
	_ = obj.Set("executeScript", func(call sobek.FunctionCall) sobek.Value {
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
	_ = obj.Set("takeScreenshot", func(sobek.FunctionCall) sobek.Value {
		data, err := h.d.TakeScreenshot()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(base64.StdEncoding.EncodeToString(data)))
	})
	_ = obj.Set("saveScreenshot", func(call sobek.FunctionCall) sobek.Value {
		return b.promiseErr(h.d.SaveScreenshot(call.Argument(0).String()))
	})
	_ = obj.Set("manage", func(sobek.FunctionCall) sobek.Value {
		return h.newManageObject()
	})
	_ = obj.Set("quit", func(sobek.FunctionCall) sobek.Value {
		h.d.Quit()
		return b.resolved(sobek.Undefined())
	})

	return obj
}

func (h *driverHandle) newNavigationObject() *sobek.Object {
	b := h.b
	obj := b.vm.NewObject()
	_ = obj.Set("back", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(h.d.Back())
	})
	_ = obj.Set("forward", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(h.d.Forward())
	})
	_ = obj.Set("refresh", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(h.d.Refresh())
	})
	return obj
}

func (h *driverHandle) newManageObject() *sobek.Object {
	b := h.b
	obj := b.vm.NewObject()
	_ = obj.Set("setTimeouts", func(call sobek.FunctionCall) sobek.Value {
		timeouts := call.Argument(0).ToObject(b.vm)
		h.d.SetTimeouts(
			durationProperty(timeouts, "implicit"),
			durationProperty(timeouts, "pageLoad"),
			durationProperty(timeouts, "script"),
		)
		return b.resolved(sobek.Undefined())
	})
	_ = obj.Set("getTimeouts", func(sobek.FunctionCall) sobek.Value {
		implicit, pageLoad, script := h.d.Timeouts()
		return b.resolved(b.vm.ToValue(map[string]int64{
			"implicit": implicit.Milliseconds(),
			"pageLoad": pageLoad.Milliseconds(),
			"script":   script.Milliseconds(),
		}))
	})
	return obj
}

func (b *Binding) newByObject() *sobek.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("css", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.CSS(call.Argument(0).String()))
	})
	_ = obj.Set("id", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.ID(call.Argument(0).String()))
	})
	_ = obj.Set("name", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.Name(call.Argument(0).String()))
	})
	_ = obj.Set("className", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.ClassName(call.Argument(0).String()))
	})
	_ = obj.Set("tagName", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.TagName(call.Argument(0).String()))
	})
	_ = obj.Set("linkText", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.LinkText(call.Argument(0).String()))
	})
	_ = obj.Set("partialLinkText", func(call sobek.FunctionCall) sobek.Value {
		return b.vm.ToValue(driver.PartialLinkText(call.Argument(0).String()))
	})
	return obj
}

func (b *Binding) newUntilObject() *sobek.Object {
	obj := b.vm.NewObject()
	_ = obj.Set("elementLocated", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.ElementLocated(b.unwrapLocator(call.Argument(0))))
	})
	_ = obj.Set("elementIsVisible", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.ElementIsVisible(b.unwrapElement(call.Argument(0))))
	})
	_ = obj.Set("elementTextContains", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.ElementTextContains(
			b.unwrapElement(call.Argument(0)),
			call.Argument(1).String(),
		))
	})
	_ = obj.Set("titleIs", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.TitleIs(call.Argument(0).String()))
	})
	_ = obj.Set("titleContains", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.TitleContains(call.Argument(0).String()))
	})
	_ = obj.Set("urlIs", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.URLIs(call.Argument(0).String()))
	})
	_ = obj.Set("urlContains", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.URLContains(call.Argument(0).String()))
	})
	_ = obj.Set("stalenessOf", func(call sobek.FunctionCall) sobek.Value {
		return b.wrapCondition(driver.StalenessOf(b.unwrapElement(call.Argument(0))))
	})
	return obj
}

func (b *Binding) newConsoleObject() *sobek.Object {
	obj := b.vm.NewObject()
	write := func(w io.Writer) func(sobek.FunctionCall) sobek.Value {
		return func(call sobek.FunctionCall) sobek.Value {
			parts := make([]string, len(call.Arguments))
			for i, arg := range call.Arguments {
				parts[i] = arg.String()
			}
			_, _ = fmt.Fprintln(w, strings.Join(parts, " "))
			return sobek.Undefined()
		}
	}
	_ = obj.Set("log", write(b.stdout))
	_ = obj.Set("info", write(b.stdout))
	_ = obj.Set("warn", write(b.stderr))
	_ = obj.Set("error", write(b.stderr))
	return obj
}

func (b *Binding) wrapElement(el *driver.Element) sobek.Value {
	obj := b.vm.NewObject()
	b.nextID++
	_ = obj.Set("_asagaoId", b.nextID)
	b.elements[b.nextID] = el

	_ = obj.Set("click", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(el.Click())
	})
	_ = obj.Set("sendKeys", func(call sobek.FunctionCall) sobek.Value {
		text := ""
		for _, arg := range call.Arguments {
			text += arg.String()
		}
		return b.promiseErr(el.SendKeys(text))
	})
	_ = obj.Set("clear", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(el.Clear())
	})
	_ = obj.Set("submit", func(sobek.FunctionCall) sobek.Value {
		return b.promiseErr(el.Submit())
	})
	_ = obj.Set("getText", func(sobek.FunctionCall) sobek.Value {
		text, err := el.Text()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(text))
	})
	_ = obj.Set("getAttribute", func(call sobek.FunctionCall) sobek.Value {
		value, ok, err := el.Attribute(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		if !ok {
			return b.resolved(sobek.Null())
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getProperty", func(call sobek.FunctionCall) sobek.Value {
		value, err := el.Property(call.Argument(0).String())
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isDisplayed", func(sobek.FunctionCall) sobek.Value {
		value, err := el.IsDisplayed()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isEnabled", func(sobek.FunctionCall) sobek.Value {
		value, err := el.IsEnabled()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("isSelected", func(sobek.FunctionCall) sobek.Value {
		value, err := el.IsSelected()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getTagName", func(sobek.FunctionCall) sobek.Value {
		value, err := el.TagName()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.vm.ToValue(value))
	})
	_ = obj.Set("getRect", func(sobek.FunctionCall) sobek.Value {
		rect, err := el.Rect()
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.rectValue(rect))
	})
	_ = obj.Set("findElement", func(call sobek.FunctionCall) sobek.Value {
		child, err := el.FindElement(b.unwrapLocator(call.Argument(0)))
		if err != nil {
			return b.rejected(err)
		}
		return b.resolved(b.wrapElement(child))
	})
	_ = obj.Set("findElements", func(call sobek.FunctionCall) sobek.Value {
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

	return obj
}

func (b *Binding) unwrapElement(value sobek.Value) *driver.Element {
	if el := b.tryUnwrapElement(value); el != nil {
		return el
	}
	b.throw(fmt.Errorf("expected an Element"))
	return nil
}

func (b *Binding) unwrapLocator(value sobek.Value) driver.Locator {
	loc, ok := value.Export().(driver.Locator)
	if !ok {
		b.throw(fmt.Errorf("expected a locator"))
	}
	return loc
}

func (b *Binding) wrapCondition(cond driver.Condition) sobek.Value {
	obj := b.vm.NewObject()
	b.nextID++
	_ = obj.Set("_asagaoId", b.nextID)
	b.conditions[b.nextID] = cond
	return obj
}

// unwrapCondition turns a JS wait argument into a Go condition.
// Only until.* registry values reach here: JavaScript function
// conditions are intercepted by driver.wait and polled in
// JavaScript (see installWaitPoll).
func (h *driverHandle) unwrapCondition(value sobek.Value) driver.Condition {
	b := h.b
	obj, ok := value.(*sobek.Object)
	if !ok {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	idv := obj.Get("_asagaoId")
	if idv == nil {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	cond, ok := b.conditions[idv.ToInteger()]
	if !ok {
		b.throw(fmt.Errorf("expected a condition or function"))
	}
	return cond
}

func (b *Binding) tryUnwrapElement(value sobek.Value) *driver.Element {
	obj, ok := value.(*sobek.Object)
	if !ok {
		return nil
	}
	idv := obj.Get("_asagaoId")
	if idv == nil {
		return nil
	}
	return b.elements[idv.ToInteger()]
}

func (b *Binding) wrapResult(value any) sobek.Value {
	if el, ok := value.(*driver.Element); ok {
		return b.wrapElement(el)
	}
	return b.vm.ToValue(value)
}

func (b *Binding) rectValue(rect browser.Rect) sobek.Value {
	return b.vm.ToValue(map[string]float64{
		"x":      rect.X,
		"y":      rect.Y,
		"width":  rect.Width,
		"height": rect.Height,
	})
}

// resolved returns a promise already resolved with v.
func (b *Binding) resolved(v sobek.Value) sobek.Value {
	p, resolve, _ := b.vm.NewPromise()
	_ = resolve(v)
	return b.vm.ToValue(p)
}

// rejected returns a promise already rejected with err as a
// JavaScript Error carrying the Selenium-style name.
func (b *Binding) rejected(err error) sobek.Value {
	p, _, reject := b.vm.NewPromise()
	_ = reject(b.errorValue(err))
	return b.vm.ToValue(p)
}

// promiseErr settles a promise by err alone: rejected on failure,
// resolved with undefined on success.
func (b *Binding) promiseErr(err error) sobek.Value {
	if err != nil {
		return b.rejected(err)
	}
	return b.resolved(sobek.Undefined())
}

// errorValue builds the JavaScript Error for err, naming it after
// the Selenium-style driver error when err is one.
func (b *Binding) errorValue(err error) sobek.Value {
	obj := b.vm.NewGoError(err)
	var derr *driver.Error
	if errors.As(err, &derr) {
		_ = obj.Set("name", derr.Name)
	}
	return obj
}

func (b *Binding) throw(err error) {
	panic(b.errorValue(err))
}

// durationProperty reads a millisecond timeout from a setTimeouts
// object; a missing property is -1, which SetTimeouts treats as
// "leave it alone".
func durationProperty(obj *sobek.Object, name string) time.Duration {
	value := obj.Get(name)
	if value == nil || sobek.IsUndefined(value) || sobek.IsNull(value) {
		return -1
	}
	return time.Duration(value.ToInteger()) * time.Millisecond
}
