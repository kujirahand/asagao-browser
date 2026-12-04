package driver

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Element references across ExecuteScript (stage 2): a script
// argument or result may be an element, which JSON cannot carry.
// The driver bridges the gap with a temporary marker attribute,
// data-asagao-wdref:
//
//   - Arguments: an *Element anywhere in the argument values (top
//     level, or nested in slices and maps) is marked in the DOM,
//     and the generated argument expression resolves the marker
//     back to the page's own element object with __find.
//   - Results: the wrapper's __conv turns returned elements —
//     the result itself, or elements nested in returned arrays
//     and plain objects — into {"__asagaoElement": id} marker
//     objects, which resolveValue turns back into *Element
//     values. The same element returned twice shares one marker.
//
// The markers are removed again before ExecuteScript returns, so
// the page never observes them outside the call.
const refAttr = "data-asagao-wdref"

const findJS = `function __find(m){var all=document.getElementsByTagName('*');for(var i=0;i<all.length;i++){if(all[i].getAttribute('` + refAttr + `')===m)return all[i];}return null;}`

const convJS = `function __conv(r){
var seen=[];
function mark(el){
  for(var i=0;i<seen.length;i++){if(seen[i]===el)return 'r'+i;}
  var m='r'+seen.length; seen.push(el); el.setAttribute('` + refAttr + `', m); return m;
}
function conv(v, depth, anc){
  if(v && typeof v === 'object'){
    if(v.nodeType === 1) return {'__asagaoElement': mark(v)};
    var isArr = Array.isArray(v);
    if(!isArr){
      var proto = Object.getPrototypeOf(v);
      if(proto !== Object.prototype && proto !== null) return v;
    }
    if(depth <= 0 || anc.indexOf(v) >= 0) return v;
    anc.push(v);
    var out, i, k;
    if(isArr){ out=[]; for(i=0;i<v.length;i++) out.push(conv(v[i], depth-1, anc)); }
    else{ out={}; for(k in v){ if(Object.prototype.hasOwnProperty.call(v, k)) out[k]=conv(v[k], depth-1, anc); } }
    anc.pop();
    return out;
  }
  return v;
}
return conv(r, 10, []);}`

// scriptPrep carries the per-call state of the argument/result
// element bridging.
type scriptPrep struct {
	d      *Driver
	seq    int
	marked []*dom.Node // argument elements marked by this call
}

// argExpr renders one argument value as a JavaScript expression:
// elements become __find calls, everything else its JSON form.
func (p *scriptPrep) argExpr(v any) (string, error) {
	switch t := v.(type) {
	case *Element:
		if t == nil {
			return "null", nil
		}
		if err := t.checkStale(); err != nil {
			return "", err
		}
		p.seq++
		id := "a" + strconv.Itoa(p.seq)
		t.sync(func(n *dom.Node) {
			if n.Attr == nil {
				n.Attr = map[string]string{}
			}
			n.Attr[refAttr] = id
		})
		p.marked = append(p.marked, t.node)
		return "__find(" + strconv.Quote(id) + ")", nil
	case []any:
		parts := make([]string, len(t))
		for i, el := range t {
			s, err := p.argExpr(el)
			if err != nil {
				return "", err
			}
			parts[i] = s
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		// Deterministic key order is not required (JS objects are
		// unordered for this use), but sorted output keeps tests
		// and debugging sane.
		sortStrings(keys)
		parts := make([]string, 0, len(t))
		for _, k := range keys {
			s, err := p.argExpr(t[k])
			if err != nil {
				return "", err
			}
			parts = append(parts, strconv.Quote(k)+":"+s)
		}
		return "({" + strings.Join(parts, ",") + "})", nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return "", newError(JavascriptError, "arguments are not JSON values: %v", err)
		}
		return string(b), nil
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// argsExpr renders the whole argument list as a JavaScript array
// expression.
func (p *scriptPrep) argsExpr(args []any) (string, error) {
	parts := make([]string, len(args))
	for i, a := range args {
		s, err := p.argExpr(a)
		if err != nil {
			return "", err
		}
		parts[i] = s
	}
	return "[" + strings.Join(parts, ",") + "]", nil
}

// unmark removes the marker attribute from every node this call
// marked, argument elements and result elements alike (result
// nodes are collected by findMarked during resolveValue).
func (p *scriptPrep) unmark() {
	if len(p.marked) == 0 {
		return
	}
	sess := p.d.tab.Session()
	if sess == nil {
		return
	}
	marked := p.marked
	sess.Sync(func() {
		for _, n := range marked {
			delete(n.Attr, refAttr)
		}
	})
}

// resolveValue turns marker objects in the script result back into
// elements, recursively through slices and maps.
func (p *scriptPrep) resolveValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		if id, ok := t["__asagaoElement"].(string); ok && len(t) == 1 {
			if el := p.findMarked(id); el != nil {
				return el
			}
			return nil
		}
		for k, el := range t {
			t[k] = p.resolveValue(el)
		}
		return t
	case []any:
		for i, el := range t {
			t[i] = p.resolveValue(el)
		}
		return t
	default:
		return v
	}
}

// findMarked locates the node carrying marker id in the current
// document and returns it as an element. The marker is left in
// place — the same element may be referenced more than once in
// one result — and removed by unmark once resolution is done.
func (p *scriptPrep) findMarked(id string) *Element {
	doc := p.d.tab.Doc()
	if doc == nil || doc.Body == nil {
		return nil
	}
	var found *dom.Node
	p.d.tab.Session().Sync(func() {
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if found != nil {
				return
			}
			if n.Attr[refAttr] == id {
				found = n
				return
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(doc.Body)
	})
	if found == nil {
		return nil
	}
	p.marked = append(p.marked, found)
	return &Element{d: p.d, node: found, gen: p.d.tab.Gen()}
}

// wrapScript builds the Eval source for ExecuteScript: the argument
// expressions, the marker helpers, and the result conversion.
func wrapScript(src, argsExpr string) string {
	return fmt.Sprintf("(function(){\n%s\n%s\nreturn JSON.stringify(__conv((function(){\n%s\n}).apply(null, %s)));\n})()",
		findJS, convJS, src, argsExpr)
}
