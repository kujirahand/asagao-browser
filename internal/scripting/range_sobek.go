//go:build asagao_js

package scripting

import (
	"math"
	"strconv"
	"strings"

	"github.com/grafana/sobek"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// addRangeMembers gives <input type=range> wrappers value, valueAsNumber,
// min, max, step, stepUp and stepDown. The layout and the viewer read the
// value attribute directly, so a change shows at the next layout. Setting
// value does not fire events; stepUp / stepDown fire input and change.
func (s *sobekSession) addRangeMembers(o *sobek.Object, n *dom.Node) {
	if n.Tag != "input" || strings.ToLower(strings.TrimSpace(n.Attr["type"])) != "range" {
		return
	}
	vm := s.vm
	store := func(v float64) {
		s.b.setAttrMutating(n, "value", form.FormatRangeValue(form.RangeSpecOf(n).Sanitize(v)))
	}
	o.DefineAccessorProperty("value",
		vm.ToValue(func() string { return form.FormatRangeValue(form.RangeValue(n)) }),
		vm.ToValue(func(v string) {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				// An invalid value falls back to the default (the midpoint).
				sp := form.RangeSpecOf(n)
				f = sp.Min + (sp.Max-sp.Min)/2
			}
			store(f)
		}), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	o.DefineAccessorProperty("valueAsNumber",
		vm.ToValue(func() float64 { return form.RangeValue(n) }),
		vm.ToValue(func(v float64) {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				sp := form.RangeSpecOf(n)
				v = sp.Min + (sp.Max-sp.Min)/2
			}
			store(v)
		}), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	for _, name := range []string{"min", "max", "step"} {
		name := name
		o.DefineAccessorProperty(name, vm.ToValue(func() string { return n.Attr[name] }),
			vm.ToValue(func(v string) { s.b.setAttrMutating(n, name, v) }), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	}
	stepBy := func(dir float64) func(call sobek.FunctionCall) sobek.Value {
		return func(call sobek.FunctionCall) sobek.Value {
			count := 1.0
			if a := call.Argument(0); !sobek.IsUndefined(a) {
				// The step count is a WebIDL long: fractions truncate
				// toward zero, so stepUp(0.5) is a no-op.
				count = math.Trunc(a.ToFloat())
			}
			if math.IsNaN(count) || math.IsInf(count, 0) {
				return sobek.Undefined()
			}
			sp := form.RangeSpecOf(n)
			step := sp.Step
			if sp.StepAny {
				step = 1
			}
			cur := form.RangeValue(n)
			next := sp.Sanitize(cur + dir*step*count)
			if next == cur {
				return sobek.Undefined()
			}
			s.b.setAttrMutating(n, "value", form.FormatRangeValue(next))
			s.fireOpts("input", n, new(bool), new(bool), true)
			s.fireOpts("change", n, new(bool), new(bool), true)
			return sobek.Undefined()
		}
	}
	o.Set("stepUp", stepBy(1))
	o.Set("stepDown", stepBy(-1))
}
