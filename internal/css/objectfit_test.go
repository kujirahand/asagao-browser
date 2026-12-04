package css

import "testing"

func TestObjectFitKeywords(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { object-fit: contain }
.b { object-fit: cover }
.c { object-fit: none }
.d { object-fit: scale-down }
.e { object-fit: fill }
.f { object-fit: bogus }
</style><i class="a"></i><i class="b"></i><i class="c"></i><i class="d"></i><i class="e"></i><i class="f"></i><i class="g"></i>`)
	for class, want := range map[string]string{
		"a": "contain", "b": "cover", "c": "none", "d": "scale-down",
		"e": "fill", "f": "fill", "g": "fill",
	} {
		if got := cs.Style(findClass(doc.Body, class)).ObjectFit; got != want {
			t.Errorf(".%s ObjectFit = %q, want %q", class, got, want)
		}
	}
}

func TestObjectPosition(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { object-position: left top }
.b { object-position: right bottom }
.c { object-position: 25% 75% }
.d { object-position: 10px 20px }
.e { object-position: left }
.f { object-position: bogus }
.g { object-position: left top 10px }
</style><i class="a"></i><i class="b"></i><i class="c"></i><i class="d"></i><i class="e"></i><i class="f"></i><i class="g"></i><i class="h"></i>`)
	pct := func(v float64) Length { return Length{Value: v, Unit: UnitPercent} }
	px := func(v float64) Length { return Length{Value: v, Unit: UnitPX} }
	for _, tc := range []struct {
		class string
		x, y  Length
	}{
		{"a", pct(0), pct(0)},
		{"b", pct(100), pct(100)},
		{"c", pct(25), pct(75)},
		{"d", px(10), px(20)},
		{"e", pct(0), pct(50)},
		{"f", pct(50), pct(50)},
		{"g", pct(50), pct(50)},
		{"h", pct(50), pct(50)},
	} {
		s := cs.Style(findClass(doc.Body, tc.class))
		if s.ObjectPosX != tc.x || s.ObjectPosY != tc.y {
			t.Errorf(".%s = %+v %+v, want %+v %+v", tc.class, s.ObjectPosX, s.ObjectPosY, tc.x, tc.y)
		}
	}
}
