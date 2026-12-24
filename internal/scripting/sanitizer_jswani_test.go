//go:build asagao_js

package scripting

// Tests for the Sanitizer interface itself (Issue #953, part 1): the
// constructor, config canonicalization and validity checks, get() and its
// ordering, the modifier methods, removeUnsafe(), and the built-in safe
// default / safe baseline configurations. Expectations follow the vendored
// WPT files in testdata/wpt/sanitizer-api (sanitizer-config.html,
// sanitizer-get.html, sanitizer-modifiers.html, sanitizer-boolean-defaults.html,
// sanitizer-default-config.html, sanitizer-removeUnsafe.html and
// sanitizer-base-immutable.html).

import (
	"strings"
	"testing"
)

// sanitizerTestHelpers is prepended to every script. nn renders a name list
// as "[a,b@html,c@http://example.org/]": attributes in the null namespace are
// bare, well-known namespaces are abbreviated, and an absent list is "-".
const sanitizerTestHelpers = `
var XHTML = "http://www.w3.org/1999/xhtml";
var SVG = "http://www.w3.org/2000/svg";
var MATHML = "http://www.w3.org/1998/Math/MathML";
var NS = "http://example.org/";
function nsName(n) {
  if (n === null) return "null";
  if (n === XHTML) return "html";
  if (n === SVG) return "svg";
  if (n === MATHML) return "math";
  return n;
}
function nn(list) {
  if (list === undefined) return "-";
  return "[" + list.map(function (e) {
    return e.namespace === null ? e.name : e.name + "@" + nsName(e.namespace);
  }).join(",") + "]";
}
function ea(e) { return e.name + " a=" + nn(e.attributes) + " r=" + nn(e.removeAttributes); }
function find(list, name, ns) {
  for (var i = 0; i < list.length; i++) {
    if (list[i].name === name && list[i].namespace === ns) return list[i];
  }
  return null;
}
function namesIn(list, ns) {
  return list.filter(function (e) { return e.namespace === ns; })
    .map(function (e) { return e.name; }).join(",");
}
function throwsType(f) {
  try { f(); return "no-throw"; } catch (e) { return e instanceof TypeError ? "TypeError" : "other:" + e; }
}
function keys(o) { return Object.keys(o).sort().join(","); }
`

func runSanitizerJS(t *testing.T, src string) string {
	t.Helper()
	return runJS(t, sanitizerTestHelpers+src)
}

func checkSanitizerLog(t *testing.T, got string, want ...string) {
	t.Helper()
	w := strings.Join(want, "|")
	if got != w {
		t.Errorf("log mismatch\n got: %q\nwant: %q", got, w)
	}
}

// Built-in safe default configuration, per sanitizer-default-config.html.
const (
	defaultMathMLElements = "a,math,merror,mfrac,mi,mmultiscripts,mn,mo,mover,mpadded,mphantom,mprescripts,mroot,mrow,ms,mspace,msqrt,mstyle,msub,msubsup,msup,mtable,mtd,mtext,mtr,munder,munderover,semantics"
	defaultHTMLElements   = "a,abbr,address,article,aside,b,bdi,bdo,blockquote,body,br,caption,cite,code,col,colgroup,data,dd,del,dfn,div,dl,dt,em,figcaption,figure,footer,h1,h2,h3,h4,h5,h6,head,header,hgroup,hr,html,i,ins,kbd,li,main,mark,menu,nav,ol,p,pre,q,rp,rt,ruby,s,samp,search,section,small,span,strong,sub,sup,table,tbody,td,tfoot,th,thead,time,title,tr,u,ul,var,wbr"
	defaultSVGElements    = "a,circle,defs,desc,ellipse,foreignObject,g,line,marker,metadata,path,polygon,polyline,rect,svg,text,textPath,title,tspan"
	defaultAttributes     = "alignment-baseline,baseline-shift,clip-path,clip-rule,color,color-interpolation,cursor,dir,direction,display,displaystyle,dominant-baseline,fill,fill-opacity,fill-rule,font-family,font-size,font-size-adjust,font-stretch,font-style,font-variant,font-weight,lang,letter-spacing,marker-end,marker-mid,marker-start,mathbackground,mathcolor,mathsize,opacity,paint-order,pointer-events,scriptlevel,shape-rendering,stop-color,stop-opacity,stroke,stroke-dasharray,stroke-dashoffset,stroke-linecap,stroke-linejoin,stroke-miterlimit,stroke-opacity,stroke-width,text-anchor,text-decoration,text-overflow,text-rendering,title,transform,transform-origin,unicode-bidi,vector-effect,visibility,white-space,word-spacing,writing-mode"
)

func TestSanitizerInterface(t *testing.T) {
	got := runSanitizerJS(t, `
console.log(typeof Sanitizer, new Sanitizer() instanceof Sanitizer);
console.log(["get", "allowElement", "removeElement", "replaceElementWithChildren",
  "allowAttribute", "removeAttribute", "setComments", "setDataAttributes",
  "setJavascriptURLs", "removeUnsafe"].every(function (m) {
    return typeof Sanitizer.prototype[m] === "function";
  }));
console.log(throwsType(function () { Sanitizer(); }));
console.log(new Sanitizer({}) instanceof Sanitizer, new Sanitizer(null) instanceof Sanitizer,
  new Sanitizer(undefined) instanceof Sanitizer,
  new Sanitizer({testConfig: [1, 2, 3], attr: ["test", "i", "am"]}) instanceof Sanitizer);`)
	checkSanitizerLog(t, got,
		"log: function true",
		"log: true",
		"log: TypeError",
		"log: true true true true")
}

func TestSanitizerDefaultConfig(t *testing.T) {
	got := runSanitizerJS(t, `
var c = new Sanitizer().get();
console.log(keys(c));
console.log(c.elements.length, c.attributes.length, c.processingInstructions.length);
console.log(c.comments, c.dataAttributes, c.javascriptURLs);
console.log(namesIn(c.elements, MATHML));
console.log(namesIn(c.elements, XHTML));
console.log(namesIn(c.elements, SVG));
console.log(c.elements.length === c.elements.filter(function (e) {
  return e.namespace === MATHML || e.namespace === XHTML || e.namespace === SVG;
}).length);
console.log(c.attributes.map(function (a) { return a.name; }).join(","));
console.log(c.attributes.every(function (a) { return a.namespace === null; }));
console.log(nn(find(c.elements, "a", XHTML).attributes), nn(find(c.elements, "a", MATHML).attributes),
  nn(find(c.elements, "a", SVG).attributes));
console.log(nn(find(c.elements, "div", XHTML).attributes), nn(find(c.elements, "ol", XHTML).attributes),
  nn(find(c.elements, "th", XHTML).attributes));
console.log(nn(find(c.elements, "svg", SVG).attributes), nn(find(c.elements, "mtd", MATHML).attributes));
console.log(find(c.elements, "script", XHTML) === null, find(c.elements, "iframe", XHTML) === null,
  find(c.attributes, "onclick", null) === null, find(c.attributes, "style", null) === null);`)
	checkSanitizerLog(t, got,
		"log: attributes,comments,dataAttributes,elements,javascriptURLs,processingInstructions",
		"log: 122 58 0",
		"log: false false false",
		"log: "+defaultMathMLElements,
		"log: "+defaultHTMLElements,
		"log: "+defaultSVGElements,
		"log: true",
		"log: "+defaultAttributes,
		"log: true",
		"log: [href,hreflang,type] [href,hreflang,type] [href,hreflang,type]",
		"log: [] [reversed,start,type] [abbr,colspan,headers,rowspan,scope]",
		"log: [height,preserveAspectRatio,viewBox,width,x,y] [columnspan,rowspan]",
		"log: true true true true")
}

func TestSanitizerDefaultPreset(t *testing.T) {
	got := runSanitizerJS(t, `
var d = JSON.stringify(new Sanitizer().get());
console.log(JSON.stringify(new Sanitizer("default").get()) === d,
  JSON.stringify(new Sanitizer(undefined).get()) === d);
// null converts to an empty dictionary, not to the "default" preset.
console.log(JSON.stringify(new Sanitizer(null).get()) === d, new Sanitizer(null).get().comments);
console.log(throwsType(function () { new Sanitizer("bogus"); }));`)
	checkSanitizerLog(t, got,
		"log: true true",
		"log: false true",
		"log: TypeError")
}

func TestSanitizerEmptyConfigDefaults(t *testing.T) {
	got := runSanitizerJS(t, `
var c = new Sanitizer({}).get();
console.log(keys(c));
console.log(nn(c.removeElements), nn(c.removeAttributes), c.removeProcessingInstructions.length);
console.log(c.comments, c.javascriptURLs, "dataAttributes" in c);`)
	checkSanitizerLog(t, got,
		"log: comments,javascriptURLs,removeAttributes,removeElements,removeProcessingInstructions",
		"log: [] [] 0",
		"log: true true false")
}

func TestSanitizerBooleanDefaults(t *testing.T) {
	got := runSanitizerJS(t, `
console.log(new Sanitizer().get().comments, new Sanitizer({}).get().comments,
  new Sanitizer({comments: true}).get().comments, new Sanitizer({comments: false}).get().comments);
console.log(new Sanitizer().get().javascriptURLs, new Sanitizer({}).get().javascriptURLs,
  new Sanitizer({javascriptURLs: true}).get().javascriptURLs,
  new Sanitizer({javascriptURLs: false}).get().javascriptURLs,
  new Sanitizer({javascriptURLs: undefined}).get().javascriptURLs,
  new Sanitizer({javascriptURLs: null}).get().javascriptURLs);
// dataAttributes is only kept (and defaulted to true) alongside an allow-list
// of attributes; canonicalization drops it next to removeAttributes.
console.log(new Sanitizer().get().dataAttributes, new Sanitizer({attributes: []}).get().dataAttributes,
  "dataAttributes" in new Sanitizer({}).get(),
  "dataAttributes" in new Sanitizer({removeAttributes: []}).get(),
  new Sanitizer({attributes: [], dataAttributes: true}).get().dataAttributes,
  new Sanitizer({attributes: [], dataAttributes: false}).get().dataAttributes);`)
	checkSanitizerLog(t, got,
		"log: false true true false",
		"log: false true true false true false",
		"log: false true false false true false")
}

func TestSanitizerNormalization(t *testing.T) {
	got := runSanitizerJS(t, `
function first(key, value) {
  var cfg = {};
  cfg[key] = [value];
  var list = new Sanitizer(cfg).get()[key];
  return list.length + " " + JSON.stringify(list[0]);
}
["elements", "removeElements", "replaceWithChildrenElements"].forEach(function (key) {
  console.log(key, first(key, "div"), first(key, {name: "b"}), first(key, {name: "b", namespace: null}),
    first(key, {name: "b", namespace: ""}), first(key, {name: "bla", namespace: NS}));
});
["attributes", "removeAttributes"].forEach(function (key) {
  console.log(key, first(key, "href"), first(key, {name: "href", namespace: null}),
    first(key, {name: "href", namespace: ""}),
    first(key, {name: "href", namespace: "https://www.w3.org/1999/xlink"}));
});
var s = new Sanitizer({elements: [{name: "div", attributes: ["href", "src"]}]});
var e = s.get().elements[0];
console.log("attributes" in e, "removeAttributes" in e, nn(e.attributes));
var s2 = new Sanitizer({elements: [{name: "div", removeAttributes: ["href", "src"]}]});
e = s2.get().elements[0];
console.log("attributes" in e, "removeAttributes" in e, nn(e.removeAttributes));`)
	const (
		htmlDiv  = `{"name":"div","namespace":"http://www.w3.org/1999/xhtml"`
		htmlB    = `{"name":"b","namespace":"http://www.w3.org/1999/xhtml"`
		nullB    = `{"name":"b","namespace":null`
		fantasy  = `{"name":"bla","namespace":"http://example.org/"`
		nullHref = `1 {"name":"href","namespace":null}`
	)
	// The canonical form of an elements entry always carries removeAttributes.
	elem := func(prefix string) string { return "1 " + prefix + `,"removeAttributes":[]}` }
	plain := func(prefix string) string { return "1 " + prefix + "}" }
	checkSanitizerLog(t, got,
		"log: elements "+strings.Join([]string{elem(htmlDiv), elem(htmlB), elem(nullB), elem(nullB), elem(fantasy)}, " "),
		"log: removeElements "+strings.Join([]string{plain(htmlDiv), plain(htmlB), plain(nullB), plain(nullB), plain(fantasy)}, " "),
		"log: replaceWithChildrenElements "+strings.Join([]string{plain(htmlDiv), plain(htmlB), plain(nullB), plain(nullB), plain(fantasy)}, " "),
		`log: attributes `+nullHref+" "+nullHref+" "+nullHref+` 1 {"name":"href","namespace":"https://www.w3.org/1999/xlink"}`,
		`log: removeAttributes `+nullHref+" "+nullHref+" "+nullHref+` 1 {"name":"href","namespace":"https://www.w3.org/1999/xlink"}`,
		"log: true false [href,src]",
		"log: false true [href,src]")
}

func TestSanitizerInvalidConfig(t *testing.T) {
	got := runSanitizerJS(t, `
function bad(cfg) { return throwsType(function () { new Sanitizer(cfg); }); }
// Mutually exclusive keys.
console.log(bad({elements: [], removeElements: []}), bad({attributes: [], removeAttributes: []}),
  bad({processingInstructions: [], removeProcessingInstructions: []}));
// Duplicates; elements and attributes have different default namespaces.
var dupElems = [["", ""], ["abc", "abc"], ["abc", {name: "abc"}],
  [{name: "abc", namespace: "xyz"}, {name: "abc", namespace: "xyz"}],
  [{name: "abc", namespace: ""}, {name: "abc", namespace: null}],
  ["abc", {name: "abc", namespace: XHTML}], [{name: "abc"}, {name: "abc", namespace: XHTML}]];
var dupAttrs = [["", ""], ["data-xyz", "data-xyz"], ["abc", {name: "abc"}],
  [{name: "abc", namespace: ""}, {name: "abc", namespace: null}],
  ["abc", {name: "abc", namespace: null}]];
["elements", "removeElements", "replaceWithChildrenElements"].forEach(function (key) {
  console.log(key, dupElems.map(function (names) { var c = {}; c[key] = names; return bad(c); }).join(" "));
});
["attributes", "removeAttributes"].forEach(function (key) {
  console.log(key, dupAttrs.map(function (names) { var c = {}; c[key] = names; return bad(c); }).join(" "));
});
// The same name in different namespaces is not a duplicate.
console.log(bad({elements: [{name: "abc"}, {name: "abc", namespace: null}]}) === "TypeError");
// Non-replaceable elements.
console.log(["html", {name: "html", namespace: XHTML}, {name: "svg", namespace: SVG},
  {name: "math", namespace: MATHML}].map(function (e) {
    return bad({replaceWithChildrenElements: [e]});
  }).join(" "));
// Intersections.
console.log(bad({elements: ["abc"], replaceWithChildrenElements: [{name: "abc"}]}),
  bad({removeElements: ["abc"], replaceWithChildrenElements: ["abc"]}),
  bad({attributes: ["abc"], elements: [{name: "div", attributes: [{name: "abc", namespace: null}]}]}),
  bad({removeAttributes: ["abc"], elements: [{name: "div", attributes: ["abc"]}]}),
  bad({removeAttributes: ["abc"], elements: [{name: "div", removeAttributes: ["abc"]}]}));
// Per-element lists.
console.log(bad({attributes: [], elements: [{name: "div", attributes: ["x", "x"]}]}),
  bad({attributes: ["class"], elements: [{name: "div", removeAttributes: ["title"]}]}),
  bad({removeAttributes: [], elements: [{name: "div", attributes: [], removeAttributes: []}]}),
  bad({removeAttributes: [], elements: [{name: "div", removeAttributes: ["x", "x"]}]}));
// dataAttributes constraints.
console.log(bad({attributes: ["data-bar"], dataAttributes: true}),
  bad({attributes: [], dataAttributes: true, elements: [{name: "div", attributes: ["data-foo"]}]}),
  bad({removeAttributes: [], dataAttributes: true}), bad({removeAttributes: [], dataAttributes: false}));`)
	five := "TypeError TypeError TypeError TypeError TypeError"
	seven := "TypeError TypeError " + five
	checkSanitizerLog(t, got,
		"log: TypeError TypeError TypeError",
		"log: elements "+seven,
		"log: removeElements "+seven,
		"log: replaceWithChildrenElements "+seven,
		"log: attributes "+five,
		"log: removeAttributes "+five,
		// {name:"abc"} is in the XHTML namespace, so it is distinct.
		"log: false",
		"log: TypeError TypeError TypeError TypeError",
		"log: "+five,
		"log: TypeError TypeError TypeError TypeError",
		"log: TypeError TypeError TypeError TypeError")
}

func TestSanitizerGetOrdering(t *testing.T) {
	// get() sorts by namespace first (null before any string), then by name.
	got := runSanitizerJS(t, `
var cases = [
  ["b", "a"],
  ["c", "b", "a"],
  [{name: "b", namespace: null}, {name: "a", namespace: null}],
  [{name: "_", namespace: "a"}, {name: "_", namespace: null}],
  [{name: "_", namespace: "b"}, {name: "_", namespace: "a"}],
  [{name: "a", namespace: "b"}, {name: "z", namespace: "a"}, {name: "b", namespace: "b"}]
];
["attributes", "removeAttributes", "elements", "removeElements", "replaceWithChildrenElements"].forEach(function (key) {
  console.log(key, cases.map(function (input) {
    var cfg = {};
    cfg[key] = input;
    return nn(new Sanitizer(cfg).get()[key]);
  }).join(" "));
});
["attributes", "removeAttributes"].forEach(function (key) {
  console.log("element " + key, cases.map(function (input) {
    var el = {name: "_"};
    el[key] = input;
    return nn(new Sanitizer({elements: [el]}).get().elements[0][key]);
  }).join(" "));
});`)
	attrs := "[a,b] [a,b,c] [a,b] [_,_@a] [_@a,_@b] [z@a,a@b,b@b]"
	elems := "[a@html,b@html] [a@html,b@html,c@html] [a,b] [_,_@a] [_@a,_@b] [z@a,a@b,b@b]"
	checkSanitizerLog(t, got,
		"log: attributes "+attrs,
		"log: removeAttributes "+attrs,
		"log: elements "+elems,
		"log: removeElements "+elems,
		"log: replaceWithChildrenElements "+elems,
		"log: element attributes "+attrs,
		"log: element removeAttributes "+attrs)
}

func TestSanitizerGetReturnsCopies(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer();
var initial = JSON.stringify(s.get());
var c1 = s.get(), c2 = s.get();
console.log(c1 !== c2, c1.elements !== c2.elements, c1.attributes !== c2.attributes,
  c1.elements[0] !== c2.elements[0]);
c1.elements.push({name: "evil-element", namespace: XHTML});
c1.attributes.push({name: "evil-attr", namespace: null});
c1.comments = true;
c1.elements[0].name = "mutated-tag";
console.log(JSON.stringify(s.get()) === initial, JSON.stringify(new Sanitizer().get()) === initial);
var input = {elements: ["div", "span"], attributes: ["title"]};
var s2 = new Sanitizer(input);
input.elements.push("script");
input.elements[0] = "iframe";
input.attributes.push("onclick");
console.log(nn(s2.get().elements), nn(s2.get().attributes));`)
	checkSanitizerLog(t, got,
		"log: true true true true",
		"log: true true",
		"log: [div@html,span@html] [title]")
}

func TestSanitizerModifyingDoesNotAffectDefault(t *testing.T) {
	got := runSanitizerJS(t, `
var initial = JSON.stringify(new Sanitizer().get());
var s = new Sanitizer();
s.allowElement("custom-elem");
s.removeElement("div");
s.replaceElementWithChildren("p");
s.allowAttribute("custom-attr");
s.removeAttribute("dir");
s.setComments(true);
s.setDataAttributes(true);
s.removeUnsafe();
console.log(JSON.stringify(s.get()) !== initial,
  JSON.stringify(new Sanitizer().get()) === initial,
  JSON.stringify(new Sanitizer("default").get()) === initial);
var b = new Sanitizer({});
b.removeUnsafe();
var baseline = JSON.stringify(b.get());
var m = new Sanitizer({});
m.removeUnsafe();
m.allowElement("script");
m.allowAttribute("onclick");
var b2 = new Sanitizer({});
b2.removeUnsafe();
console.log(JSON.stringify(b2.get()) === baseline);`)
	checkSanitizerLog(t, got,
		"log: true true true",
		"log: true")
}

func TestSanitizerAllowAttribute(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({attributes: []});
console.log(s.allowAttribute("id"), nn(s.get().attributes));
console.log(s.allowAttribute({name: "id", namespace: null}), nn(s.get().attributes));
console.log(s.allowAttribute({name: "id", namespace: NS}), nn(s.get().attributes), nn(s.get().removeElements));
s = new Sanitizer({removeAttributes: ["title"]});
console.log(s.allowAttribute("id"), nn(s.get().removeAttributes));
console.log(s.allowAttribute({name: "title", namespace: NS}), nn(s.get().removeAttributes));
console.log(s.allowAttribute("title"), nn(s.get().removeAttributes));
s = new Sanitizer({attributes: [], elements: [{name: "id", attributes: ["href", {name: "title", namespace: NS}]}]});
console.log(s.allowAttribute("class"), nn(s.get().attributes));
console.log(s.allowAttribute("class"), nn(s.get().attributes));
console.log(s.allowAttribute("title"), nn(s.get().attributes), nn(s.get().elements[0].attributes));
// Allowing globally drops the now-redundant per-element entry.
console.log(s.allowAttribute({name: "title", namespace: NS}), nn(s.get().attributes), nn(s.get().elements[0].attributes));
s = new Sanitizer({removeAttributes: ["id"], elements: [{name: "div", attributes: ["href"]}]});
console.log(s.allowAttribute("class"), s.allowAttribute("id"), nn(s.get().removeAttributes),
  s.allowAttribute("href"), s.allowAttribute("title"), ea(s.get().elements[0]));`)
	checkSanitizerLog(t, got,
		"log: true [id]",
		"log: false [id]",
		"log: true [id,id@http://example.org/] []",
		"log: false [title]",
		"log: false [title]",
		"log: true []",
		"log: true [class]",
		"log: false [class]",
		"log: true [class,title] [href,title@http://example.org/]",
		"log: true [class,title,title@http://example.org/] [href]",
		"log: false true [] false false div a=[href] r=-")
}

func TestSanitizerRemoveAttribute(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({attributes: ["id"]});
console.log(s.removeAttribute("title"), s.removeAttribute({name: "id", namespace: NS}), nn(s.get().attributes));
console.log(s.removeAttribute("id"), nn(s.get().attributes));
s = new Sanitizer({removeAttributes: ["id"]});
console.log(s.removeAttribute("title"), nn(s.get().removeAttributes));
console.log(s.removeAttribute({name: "id", namespace: NS}), nn(s.get().removeAttributes));
console.log(s.removeAttribute("id"), nn(s.get().removeAttributes));
s = new Sanitizer({attributes: ["id", "title"],
  elements: [{name: "div", attributes: ["class", "dir"], removeAttributes: ["title"]}]});
console.log(s.removeAttribute("dir"), nn(s.get().attributes), ea(s.get().elements[0]));
console.log(s.removeAttribute("id"), nn(s.get().attributes));
console.log(s.removeAttribute("id"), nn(s.get().attributes));
console.log(s.removeAttribute("title"), nn(s.get().attributes), ea(s.get().elements[0]));
console.log(s.removeAttribute("class"), nn(s.get().attributes), ea(s.get().elements[0]));
s = new Sanitizer({removeAttributes: ["title"], elements: [{name: "div", attributes: ["class"]}]});
console.log(s.removeAttribute({name: "title", namespace: null}), nn(s.get().removeAttributes));
console.log(s.removeAttribute("dir"), nn(s.get().removeAttributes));
console.log(s.removeAttribute("class"), nn(s.get().removeAttributes), nn(s.get().elements[0].attributes));
s = new Sanitizer({removeAttributes: ["title"], elements: [{name: "div", removeAttributes: ["id"]}]});
console.log(s.removeAttribute("id"), nn(s.get().removeAttributes), nn(s.get().elements[0].removeAttributes));`)
	checkSanitizerLog(t, got,
		"log: false false [id]",
		"log: true []",
		"log: true [id,title]",
		"log: true [id,title,id@http://example.org/]",
		"log: false [id,title,id@http://example.org/]",
		"log: true [id,title] div a=[class] r=[title]",
		"log: true [title]",
		"log: false [title]",
		"log: true [] div a=[class] r=[]",
		"log: true [] div a=[] r=[]",
		"log: false [title]",
		"log: true [dir,title]",
		"log: true [class,dir,title] []",
		"log: true [id,title] []")
}

func TestSanitizerRemoveElement(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({elements: ["p", {name: "p", namespace: NS}], replaceWithChildrenElements: ["b"]});
function show() { var c = s.get(); return nn(c.elements || c.removeElements) + " " + nn(c.replaceWithChildrenElements); }
console.log(s.removeElement("span"), show());
console.log(s.removeElement("b"), show());
console.log(s.removeElement("p"), show());
console.log(s.removeElement({name: "p", namespace: NS}), show());
s = new Sanitizer({removeElements: ["p", {name: "p", namespace: NS}], replaceWithChildrenElements: ["b"]});
console.log(s.removeElement("p"), show());
console.log(s.removeElement({name: "p", namespace: NS}), show());
console.log(s.removeElement("span"), show());
console.log(s.removeElement("b"), show());`)
	checkSanitizerLog(t, got,
		"log: false [p@http://example.org/,p@html] [b@html]",
		"log: true [p@http://example.org/,p@html] []",
		"log: true [p@http://example.org/] []",
		"log: true [] []",
		"log: false [p@http://example.org/,p@html] [b@html]",
		"log: false [p@http://example.org/,p@html] [b@html]",
		"log: true [p@http://example.org/,p@html,span@html] [b@html]",
		"log: true [p@http://example.org/,b@html,p@html,span@html] []")
}

func TestSanitizerReplaceElementWithChildren(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({replaceWithChildrenElements: ["a"], elements: ["b"]});
function show() { var c = s.get(); return nn(c.replaceWithChildrenElements) + " " + nn(c.elements || c.removeElements); }
console.log(s.replaceElementWithChildren("a"), show());
console.log(s.replaceElementWithChildren("span"), show());
console.log(s.replaceElementWithChildren("b"), show());
s = new Sanitizer({replaceWithChildrenElements: ["a"], removeElements: ["b"]});
console.log(s.replaceElementWithChildren("a"), show());
console.log(s.replaceElementWithChildren("span"), show());
console.log(s.replaceElementWithChildren("b"), show());
console.log(["html", {name: "html", namespace: XHTML}, {name: "svg", namespace: SVG},
  {name: "math", namespace: MATHML}].map(function (e) {
    var d = new Sanitizer();
    return d.replaceElementWithChildren(e) + "/" + ("replaceWithChildrenElements" in d.get());
  }).join(" "));`)
	checkSanitizerLog(t, got,
		"log: false [a@html] [b@html]",
		"log: true [a@html,span@html] [b@html]",
		"log: true [a@html,b@html,span@html] []",
		"log: false [a@html] [b@html]",
		"log: true [a@html,span@html] [b@html]",
		"log: true [a@html,b@html,span@html] []",
		"log: false/false false/false false/false false/false")
}

func TestSanitizerAllowElement(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({elements: ["a"], replaceWithChildrenElements: ["b"]});
function show() { var c = s.get(); return nn(c.elements || c.removeElements) + " " + nn(c.replaceWithChildrenElements); }
console.log(s.allowElement("a"), show());
console.log(s.allowElement({name: "a", namespace: NS}), show());
console.log(s.allowElement("b"), show());
s = new Sanitizer({removeElements: ["a"], replaceWithChildrenElements: ["b"]});
console.log(s.allowElement("span"), show());
console.log(s.allowElement({name: "a", namespace: NS}), show());
console.log(s.allowElement("b"), show());
// With a remove-list, per-element attribute lists are not supported.
console.log(s.allowElement({name: "a", attributes: ["dir"]}),
  s.allowElement({name: "a", removeAttributes: ["dir"]}),
  s.allowElement({name: "a", attributes: ["title"], removeAttributes: ["dir"]}), show());
console.log(s.allowElement({name: "a", removeAttributes: []}), show());`)
	checkSanitizerLog(t, got,
		"log: false [a@html] [b@html]",
		"log: true [a@http://example.org/,a@html] [b@html]",
		"log: true [a@http://example.org/,a@html,b@html] []",
		"log: false [a@html] [b@html]",
		"log: false [a@html] [b@html]",
		"log: true [a@html] []",
		"log: false false false [a@html] []",
		"log: true [] []")
}

func TestSanitizerAllowElementAttributeLists(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({elements: [], attributes: ["id"]});
function el() { var c = s.get(); return c.elements.length + " " + ea(c.elements[0]); }
console.log(s.allowElement({name: "p", attributes: ["id", "title"]}), el());
console.log(s.allowElement({name: "p", attributes: ["id", "title"]}), el());
console.log(s.allowElement({name: "p", removeAttributes: ["id", "class"]}), el());
console.log(s.allowElement({name: "p", attributes: ["id", "dir"], removeAttributes: ["id", "lang"]}), el());
console.log(s.allowElement({name: "p"}), el());
console.log(s.allowElement("p"), el());
console.log(s.allowElement({name: "p", attributes: ["dir", "dir"]}), el());
console.log(s.allowElement({name: "p", removeAttributes: ["id", "id"]}), el());
s = new Sanitizer({elements: [], removeAttributes: ["id"]});
console.log(s.allowElement({name: "p", attributes: ["id", "title"]}), el());
console.log(s.allowElement({name: "p", removeAttributes: ["id", "class"]}), el());
console.log(s.allowElement({name: "p", attributes: ["id", "dir", "lang"], removeAttributes: ["id", "lang"]}), el());
console.log(s.allowElement({name: "p"}), el());
// Re-allowing an element replaces its per-element attribute list.
s = new Sanitizer({elements: [{name: "div", attributes: ["href", "src"]}]});
console.log(s.allowElement({name: "div", namespace: XHTML, attributes: ["class"]}), el());`)
	checkSanitizerLog(t, got,
		"log: true 1 p a=[title] r=-",
		"log: false 1 p a=[title] r=-",
		"log: true 1 p a=- r=[id]",
		"log: true 1 p a=[dir] r=[id]",
		"log: true 1 p a=- r=[]",
		"log: false 1 p a=- r=[]",
		"log: true 1 p a=[dir] r=-",
		"log: true 1 p a=- r=[id]",
		"log: true 1 p a=[title] r=-",
		"log: true 1 p a=- r=[class]",
		"log: true 1 p a=[dir] r=-",
		"log: true 1 p a=- r=[]",
		"log: true 1 div a=[class] r=-")
}

func TestSanitizerElementListEdits(t *testing.T) {
	// sanitizer-config.html: moving entries between the three element lists.
	got := runSanitizerJS(t, `
var s = new Sanitizer({elements: ["div", "p"]});
var n = [s.get().elements.length];
s.allowElement("bla"); n.push(s.get().elements.length);
s.removeElement({name: "div"}); n.push(s.get().elements.length);
s.replaceElementWithChildren({name: "p", namespace: XHTML}); n.push(s.get().elements.length);
console.log(n.join(","), JSON.stringify(s.get().elements[0]));
s = new Sanitizer({removeElements: ["div", "p"]});
n = [s.get().removeElements.length];
s.removeElement("bla"); n.push(s.get().removeElements.length);
s.replaceElementWithChildren({name: "div"}); n.push(s.get().removeElements.length);
s.allowElement({name: "p", namespace: XHTML}); n.push(s.get().removeElements.length);
console.log(n.join(","), JSON.stringify(s.get().removeElements[0]));
s = new Sanitizer({replaceWithChildrenElements: ["div", "p"]});
n = [s.get().replaceWithChildrenElements.length];
s.replaceElementWithChildren("bla"); n.push(s.get().replaceWithChildrenElements.length);
s.allowElement({name: "div"}); n.push(s.get().replaceWithChildrenElements.length);
s.removeElement({name: "p", namespace: XHTML}); n.push(s.get().replaceWithChildrenElements.length);
console.log(n.join(","), JSON.stringify(s.get().replaceWithChildrenElements[0]));`)
	checkSanitizerLog(t, got,
		`log: 2,3,2,1 {"name":"bla","namespace":"http://www.w3.org/1999/xhtml","removeAttributes":[]}`,
		`log: 2,3,2,1 {"name":"bla","namespace":"http://www.w3.org/1999/xhtml"}`,
		`log: 2,3,2,1 {"name":"bla","namespace":"http://www.w3.org/1999/xhtml"}`)
}

func TestSanitizerBooleanSetters(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer();
console.log(s.setJavascriptURLs(false), s.setJavascriptURLs(true), s.get().javascriptURLs,
  s.setJavascriptURLs(true), s.setJavascriptURLs(false), s.get().javascriptURLs);
console.log(s.setJavascriptURLs("abc"), s.get().javascriptURLs, s.setJavascriptURLs(1),
  s.setJavascriptURLs(0), s.get().javascriptURLs);
s = new Sanitizer();
console.log(s.setComments(false), s.setComments(true), s.get().comments,
  s.setComments(true), s.setComments(false), s.get().comments);
console.log(s.setComments("abc"), s.get().comments);
s = new Sanitizer({attributes: []});
console.log(s.setDataAttributes(true), s.setDataAttributes(false), s.get().dataAttributes,
  s.setDataAttributes(false), s.setDataAttributes(true), s.get().dataAttributes);
s = new Sanitizer();
console.log(s.setDataAttributes(true), s.get().dataAttributes, s.setDataAttributes(false),
  s.get().dataAttributes, s.setDataAttributes("abc"), s.get().dataAttributes);
// Without an attribute allow-list there is no dataAttributes to set.
s = new Sanitizer({removeAttributes: []});
console.log(s.setDataAttributes(true), "dataAttributes" in s.get());`)
	checkSanitizerLog(t, got,
		"log: false true true false true false",
		"log: true true false true false",
		"log: false true true false true false",
		"log: true true",
		"log: false true false false true true",
		"log: true true true false true true",
		"log: false false")
}

func TestSanitizerRemoveUnsafeBaseline(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({});
var changed = s.removeUnsafe();
var c = s.get();
console.log(changed, "elements" in c, "replaceWithChildrenElements" in c, "attributes" in c, c.javascriptURLs);
console.log(nn(c.removeElements));
console.log(c.removeAttributes.length > 0, c.removeAttributes.every(function (a) {
  return a.name.indexOf("on") === 0 && a.namespace === null;
}), find(c.removeAttributes, "onclick", null) !== null, find(c.removeAttributes, "onload", null) !== null);`)
	checkSanitizerLog(t, got,
		"log: true false false false false",
		"log: [base@html,embed@html,frame@html,iframe@html,object@html,script@html,script@svg,use@svg]",
		"log: true true true true")
}

func TestSanitizerRemoveUnsafeDefault(t *testing.T) {
	got := runSanitizerJS(t, `
var before = new Sanitizer("default").get();
var s = new Sanitizer("default");
s.removeUnsafe();
var after = s.get();
console.log(before.elements.length, after.elements.length, before.attributes.length, after.attributes.length);
console.log(before.javascriptURLs, after.javascriptURLs);
console.log("replaceWithChildrenElements" in after, "removeElements" in after, "removeAttributes" in after);`)
	checkSanitizerLog(t, got,
		"log: 122 122 58 58",
		"log: false false",
		"log: false false false")
}

func TestSanitizerRemoveUnsafeJavascriptURLs(t *testing.T) {
	got := runSanitizerJS(t, `
var s = new Sanitizer({javascriptURLs: true});
console.log(s.get().javascriptURLs, s.removeUnsafe(), s.get().javascriptURLs);
var s2 = new Sanitizer({javascriptURLs: false});
s2.removeUnsafe();
console.log(s2.get().javascriptURLs);`)
	checkSanitizerLog(t, got,
		"log: true true false",
		"log: false")
}

func TestSanitizerRemoveUnsafeAllowList(t *testing.T) {
	// The baseline list is namespace specific: an HTML "use" survives while
	// SVG "use" and both HTML and SVG "script" are dropped. Event handler
	// attributes leave both the global and the per-element allow-lists.
	got := runSanitizerJS(t, `
var s = new Sanitizer({
  elements: [{name: "div", attributes: ["id", "onclick"]}, "script", "iframe", "use",
    {name: "use", namespace: SVG}, {name: "script", namespace: SVG}, {name: "script", namespace: MATHML}],
  attributes: ["title", "onload"],
  javascriptURLs: true
});
console.log(s.removeUnsafe());
var c = s.get();
console.log(nn(c.elements), nn(c.attributes), ea(find(c.elements, "div", XHTML)), c.javascriptURLs);
console.log(s.removeUnsafe());`)
	checkSanitizerLog(t, got,
		"log: true",
		"log: [script@math,div@html,use@html] [title] div a=[id] r=- false",
		"log: false")
}
