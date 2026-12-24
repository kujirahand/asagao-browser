//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/jswani-go/jswani"
)

// datasetAttr maps a dataset property name to its attribute: "fooBar" is
// "data-foo-bar". ok is false for a name that cannot be an attribute (an
// uppercase letter after a hyphen is not round-trippable).
func datasetAttr(prop string) (string, bool) {
	var sb strings.Builder
	sb.WriteString("data-")
	for i := 0; i < len(prop); i++ {
		c := prop[i]
		switch {
		case c >= 'A' && c <= 'Z':
			sb.WriteByte('-')
			sb.WriteByte(c + 'a' - 'A')
		case c == '-' && i+1 < len(prop) && prop[i+1] >= 'a' && prop[i+1] <= 'z':
			return "", false
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String(), true
}

// datasetProp is the inverse of datasetAttr for an attribute name.
func datasetProp(attr string) (string, bool) {
	if !strings.HasPrefix(attr, "data-") {
		return "", false
	}
	rest := attr[len("data-"):]
	var sb strings.Builder
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '-' && i+1 < len(rest) && rest[i+1] >= 'a' && rest[i+1] <= 'z' {
			i++
			sb.WriteByte(rest[i] - 'a' + 'A')
			continue
		}
		sb.WriteByte(c)
	}
	return sb.String(), true
}

type datasetObject struct {
	vm *jswani.Runtime
	b  *docBinding
	n  *dom.Node
}

func newDatasetObject(vm *jswani.Runtime, b *docBinding, n *dom.Node) jswani.Value {
	return vm.NewDynamicObject(&datasetObject{vm, b, n}).Val()
}

func (d *datasetObject) Get(key string) jswani.Value {
	if a, ok := datasetAttr(key); ok {
		if v, has := d.n.Attr[a]; has {
			return d.vm.ToValue(v)
		}
	}
	return jswani.Value{}
}

func (d *datasetObject) Set(key string, val jswani.Value) bool {
	a, ok := datasetAttr(key)
	if !ok {
		return false
	}
	d.b.setAttrMutating(d.n, a, val.String())
	return true
}

func (d *datasetObject) Has(key string) bool {
	a, ok := datasetAttr(key)
	if !ok {
		return false
	}
	_, has := d.n.Attr[a]
	return has
}

func (d *datasetObject) Delete(key string) bool {
	if a, ok := datasetAttr(key); ok {
		d.b.deleteAttrMutating(d.n, a)
	}
	return true
}

// Keys lists the dataset property names in attribute order, as the
// supported property names of DOMStringMap are (Issue #905).
func (d *datasetObject) Keys() []string {
	var keys []string
	for _, e := range d.n.AttrEntries() {
		if p, ok := datasetProp(e.Key); ok {
			keys = append(keys, p)
		}
	}
	return keys
}
