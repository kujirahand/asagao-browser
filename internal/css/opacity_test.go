package css

import "testing"

func TestOpacityValues(t *testing.T) {
	doc, cs := compute(t, `<style>
.def { }
.half { opacity: 0.5 }
.pct { opacity: 50% }
.zero { opacity: 0 }
.neg { opacity: -1 }
.big { opacity: 2 }
.bigpct { opacity: 250% }
.bad { opacity: 0.5; opacity: nonsense }
.invalid { opacity: abc }
</style><div class="def"></div><div class="half"></div><div class="pct"></div><div class="zero"></div>
<div class="neg"></div><div class="big"></div><div class="bigpct"></div><div class="bad"></div><div class="invalid"></div>`)
	for class, want := range map[string]float64{
		"def": 1, "half": 0.5, "pct": 0.5, "zero": 0, "neg": 0, "big": 1, "bigpct": 1, "bad": 0.5, "invalid": 1,
	} {
		if got := cs.Style(findClass(doc.Body, class)).Opacity; got != want {
			t.Errorf(".%s opacity = %v, want %v", class, got, want)
		}
	}
}

func TestOpacityNotInherited(t *testing.T) {
	doc, cs := compute(t, `<style>
.outer { opacity: 0.5 }
.keep { opacity: inherit }
.reset { opacity: initial }
</style><div class="outer"><p class="child"></p><p class="keep"></p><p class="reset"></p></div>`)
	for class, want := range map[string]float64{"outer": 0.5, "child": 1, "keep": 0.5, "reset": 1} {
		if got := cs.Style(findClass(doc.Body, class)).Opacity; got != want {
			t.Errorf(".%s opacity = %v, want %v", class, got, want)
		}
	}
}

func TestOpacitySupported(t *testing.T) {
	for _, v := range []string{"0", "0.5", "1", "50%", "-1", "2"} {
		if !supported["opacity"](v) {
			t.Errorf("opacity: %s reported unsupported", v)
		}
	}
	for _, v := range []string{"abc", ""} {
		if supported["opacity"](v) {
			t.Errorf("opacity: %q reported supported", v)
		}
	}
}
