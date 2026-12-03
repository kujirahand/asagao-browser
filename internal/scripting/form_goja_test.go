//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

func TestFormControlValueAccessors(t *testing.T) {
	got := runDisclosure(t, `
		<input id="nums" type="text" value="4649" name="n" placeholder="hint">
		<input id="empty">
		<input id="cb" type="checkbox" checked>
		<textarea id="ta">hello</textarea>
		<select id="sel">
			<option value="a">Alpha</option>
			<option value="b" selected>Beta</option>
			<option>Gamma</option>
		</select>
		<button id="btn" value="ok">OK</button>
		<div id="toast">old</div>
	`, `
		var nums = document.getElementById("nums");
		console.log("init", nums.value, nums.type, nums.name, nums.placeholder);
		nums.value = 1122;
		console.log("set", nums.value, nums.getAttribute("value"), nums.defaultValue);
		nums.value = null;
		console.log("null", JSON.stringify(nums.value));

		var empty = document.getElementById("empty");
		console.log("empty", JSON.stringify(empty.value), empty.type);

		var cb = document.getElementById("cb");
		console.log("cb1", cb.checked, cb.disabled);
		cb.checked = false;
		cb.disabled = true;
		console.log("cb2", cb.checked, cb.disabled, cb.hasAttribute("checked"), cb.hasAttribute("disabled"));

		var ta = document.getElementById("ta");
		console.log("ta1", ta.value);
		ta.value = "world";
		console.log("ta2", ta.value, ta.textContent, ta.defaultValue);

		var sel = document.getElementById("sel");
		console.log("sel1", sel.value);
		sel.value = "Gamma";
		console.log("sel2", sel.value);
		sel.value = "missing";
		console.log("unmatched", JSON.stringify(sel.value));

		var btn = document.getElementById("btn");
		console.log("btn", btn.value, btn.type);

		var toast = document.getElementById("toast");
		toast.innerText = "copied";
		console.log("toast", toast.innerText, toast.textContent);

		window.scrollTo({ top: 0, behavior: "smooth" });
		window.scroll(0, 0);
		window.scrollBy(0, 10);
		console.log("efp", document.elementFromPoint(10, 10));
	`)
	for _, frag := range []string{
		"log: init 4649 text n hint",
		"log: set 1122 4649 4649",
		`log: null ""`,
		`log: empty "" text`,
		"log: cb1 true false",
		"log: cb2 false true true true",
		"log: ta1 hello",
		"log: ta2 world hello hello",
		"log: sel1 b",
		"log: sel2 Gamma",
		`log: unmatched ""`,
		"log: btn ok submit",
		"log: toast copied copied",
		"log: efp null",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs:\n%s", frag, got)
		}
	}
}

func TestInlineFormEventHandlers(t *testing.T) {
	ts := newTestSession(t, `
		<form id="f" onsubmit="console.log('submit', event.type); return false;">
			<input id="in" type="text" value="4649" oninput="console.log('input', this.value)" onchange="console.log('change', this.value)">
		</form>
	`)
	in := findByID(ts.doc.Body, "in")
	f := findByID(ts.doc.Body, "f")

	ran, prevented := ts.dispatchEvent("input", in)
	if !ran || prevented {
		t.Fatalf("input: ran=%v prevented=%v, want true/false", ran, prevented)
	}
	ran, prevented = ts.dispatchEvent("change", in)
	if !ran || prevented {
		t.Fatalf("change: ran=%v prevented=%v, want true/false", ran, prevented)
	}
	if !ts.dispatchSubmit(f) {
		t.Fatalf("onsubmit returning false should prevent default")
	}

	got := ts.logs.String()
	for _, frag := range []string{
		"log: input 4649",
		"log: change 4649",
		"log: submit submit",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs:\n%s", frag, got)
		}
	}
}

func TestNavigatorClipboard(t *testing.T) {
	ts := newTestSession(t, `<div id="out"></div>`)
	if _, _, err := ts.eval(`
		navigator.clipboard.writeText("よろしく").then(function() {
			return navigator.clipboard.readText();
		}).then(function(txt) {
			document.getElementById("out").innerText = txt;
		});
	`, "clipboard"); err != nil {
		t.Fatal(err)
	}
	out := findByID(ts.doc.Body, "out")
	if got := textContent(out); got != "よろしく" {
		t.Fatalf("out = %q, want よろしく (logs: %s)", got, ts.logs.String())
	}
}

func TestNamedFormControlsInChangeHandler(t *testing.T) {
	ts := newTestSession(t, `<form id="convert">
		<select id="era" name="selectWareki" onchange="document.title = this.parentElement.selectWareki.value + ':' + this.parentElement.textNen.value">
			<option>令和</option><option>大正</option>
		</select>
		<input id="year" name="textNen" value="1">
	</form>`)
	_, _, err := ts.eval(`document.getElementById("era").value = "大正"`, "select")
	if err != nil {
		t.Fatal(err)
	}
	n := findByID(ts.doc.Body, "era")
	if ran, _ := ts.dispatchEvent("change", n); !ran {
		t.Fatal("change handler did not run")
	}
	got, _, err := ts.eval("document.title", "result")
	if got != "大正:1" || err != nil {
		t.Fatalf("result = %q, %v", got, err)
	}
}
