//go:build asagao_js

package scripting

import "testing"

// Issue #866, surrogate phase: lone surrogates must survive the
// JS <-> Go round trip. jswani carries them across the boundary in
// WTF-8 (jswani-go issue #201); the CharacterData offset methods
// must convert with the WTF-8-aware helpers instead of
// utf16.Encode([]rune(...)) / utf16.Decode, which replaced lone
// surrogates with U+FFFD. Cases mirror WPT
// dom/nodes/CharacterData-surrogates.html and the surrogate cases
// of ParentNode-querySelector-escapes.html.

func TestCharacterDataSurrogates866(t *testing.T) {
	check866(t, `<!doctype html><div id="log"></div>`, `
function testNode(create, type) {
  var node = create();
  eq(type + " init", node.data, "test");
  node.data = "🌠 test 🌠 TEST";
  eq(type + " substringData", node.substringData(1, 8), "\uDF20 test \uD83C");

  node = create();
  node.data = "🌠 test 🌠 TEST";
  node.replaceData(1, 4, "--");
  eq(type + " replaceData 1", node.data, "\uD83C--st 🌠 TEST");
  node.replaceData(1, 2, "\uDF1F ");
  eq(type + " replaceData 2", node.data, "🌟 st 🌠 TEST");
  node.replaceData(5, 2, "---");
  eq(type + " replaceData 3", node.data, "🌟 st---\uDF20 TEST");
  node.replaceData(6, 2, " \uD83D");
  eq(type + " replaceData 4", node.data, "🌟 st- 🜠 TEST");

  node = create();
  node.data = "🌠 test 🌠 TEST";
  node.deleteData(1, 4);
  eq(type + " deleteData 1", node.data, "\uD83Cst 🌠 TEST");
  node.deleteData(1, 4);
  eq(type + " deleteData 2", node.data, "🌠 TEST");

  node = create();
  node.data = "🌠 test 🌠 TEST";
  node.insertData(1, "--");
  eq(type + " insertData 1", node.data, "\uD83C--\uDF20 test 🌠 TEST");
  node.insertData(1, "\uDF1F ");
  eq(type + " insertData 2", node.data, "🌟 --\uDF20 test 🌠 TEST");
  node.insertData(5, " \uD83D");
  eq(type + " insertData 3", node.data, "🌟 -- 🜠 test 🌠 TEST");
}
testNode(function() { return document.createTextNode("test"); }, "Text");
testNode(function() { return document.createComment("test"); }, "Comment");
`)
}

func TestLoneSurrogateRoundTrip866(t *testing.T) {
	check866(t, `<!doctype html><div></div>`, `
var t = document.createTextNode("test");
t.data = "\uD800x\uDC00";
eq("length", t.length, 3);
eq("cc0", t.data.charCodeAt(0), 0xD800);
eq("cc1", t.data.charCodeAt(1), 0x78);
eq("cc2", t.data.charCodeAt(2), 0xDC00);
eq("data", t.data, "\uD800x\uDC00");
t.appendData("\uD83D");
eq("appended length", t.length, 4);
eq("appended cc3", t.data.charCodeAt(3), 0xD83D);
eq("substring", t.substringData(0, 1), "\uD800");
// splitText cutting a surrogate pair in half: both halves keep
// their lone surrogate.
var p = document.createElement("p");
var s = document.createTextNode("🌠x");
p.appendChild(s);
var tail = s.splitText(1);
eq("split head", s.data, "\uD83C");
eq("split tail", tail.data, "\uDF20x");
// nodeValue and textContent take the same path.
s.nodeValue = "\uDC00";
eq("nodeValue", s.data.charCodeAt(0), 0xDC00);
s.textContent = "\uD800";
eq("textContent", s.data.charCodeAt(0), 0xD800);
`)
}

func TestQuerySelectorSurrogateEscapes866(t *testing.T) {
	check866(t, `<!doctype html><div></div>`, `
function matched(id, selector) {
  var container = document.createElement("div");
  var child = document.createElement("span");
  child.id = id;
  container.appendChild(child);
  return container.querySelector(selector) === child;
}
function neverMatched(id, selector) {
  var container = document.createElement("div");
  var child = document.createElement("span");
  child.id = id;
  container.appendChild(child);
  return container.querySelector(selector) === null;
}
// A CSS escape of a surrogate code point yields U+FFFD, so it
// matches an id holding U+FFFD, never one holding the lone
// surrogate itself.
ok("fffd matches", matched("\uFFFDsurrogateFirst", "#\\d83d surrogateFirst"));
ok("lone does not match", neverMatched("\uD83DsurrogateFirst", "#\\d83d surrogateFirst"));
ok("fffd second", matched("surrogateSecond\uFFFD", "#surrogateSecond\\dd11"));
ok("lone second", neverMatched("surrogateSecond\uDD11", "#surrogateSecond\\dd11"));
// The id itself round-trips: reading it back keeps the surrogate.
var el = document.createElement("span");
el.id = "\uD83Dx";
eq("id cc0", el.id.charCodeAt(0), 0xD83D);
eq("getElementById miss", document.getElementById("\uFFFDx"), null);
`)
}
