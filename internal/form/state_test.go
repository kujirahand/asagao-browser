package form

import (
	"reflect"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func states(t *testing.T, s *State, doc *dom.Document, ids ...string) []bool {
	t.Helper()
	out := make([]bool, len(ids))
	for i, id := range ids {
		out[i] = s.Checked(byID(t, doc, id))
	}
	return out
}

func TestStateInitial(t *testing.T) {
	doc := parse(t, `<form><input type=checkbox id=a checked><input type=checkbox id=b>
<input type=radio name=r id=c><input type=radio name=r id=d checked></form>`)
	s := NewState(doc)
	got := states(t, s, doc, "a", "b", "c", "d")
	if want := []bool{true, false, false, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(s.Edits().Checked) != 0 {
		t.Errorf("fresh state has edits: %v", s.Edits().Checked)
	}
}

func TestStateRadioLastCheckedWins(t *testing.T) {
	doc := parse(t, `<form><input type=radio name=r id=a checked><input type=radio name=r id=b>
<input type=radio name=r id=c checked><input type=radio name=r id=d></form>`)
	s := NewState(doc)
	got := states(t, s, doc, "a", "b", "c", "d")
	if want := []bool{false, false, true, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStateCheckboxClick(t *testing.T) {
	doc := parse(t, `<form><input type=checkbox id=a></form>`)
	s := NewState(doc)
	a := byID(t, doc, "a")
	s.Click(a)
	if !s.Checked(a) {
		t.Error("first click should check")
	}
	s.Click(a)
	if s.Checked(a) {
		t.Error("second click should uncheck")
	}
}

func TestStateRadioClick(t *testing.T) {
	doc := parse(t, `<form id=f1><input type=radio name=r id=a checked><input type=radio name=r id=b>
<input type=radio name=other id=c checked><input type=radio id=u1 checked><input type=radio id=u2></form>
<form id=f2><input type=radio name=r id=d checked></form>
<input type=radio name=r id=e form=f1>`)
	s := NewState(doc)
	s.Click(byID(t, doc, "b"))
	got := states(t, s, doc, "a", "b", "c", "u1", "u2", "d", "e")
	if want := []bool{false, true, true, true, false, true, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("after clicking b: got %v, want %v", got, want)
	}
	// e belongs to f1 through its form attribute, so it joins b's group.
	s.Click(byID(t, doc, "e"))
	got = states(t, s, doc, "a", "b", "e", "d")
	if want := []bool{false, false, true, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("after clicking e: got %v, want %v", got, want)
	}
	// Nameless radios do not affect each other.
	s.Click(byID(t, doc, "u2"))
	got = states(t, s, doc, "u1", "u2")
	if want := []bool{true, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("nameless radios: got %v, want %v", got, want)
	}
	// Clicking the selected radio keeps it selected.
	s.Click(byID(t, doc, "e"))
	if !s.Checked(byID(t, doc, "e")) {
		t.Error("clicking a selected radio should keep it selected")
	}
}

func TestStateEdits(t *testing.T) {
	doc := parse(t, `<form><input type=checkbox id=a checked><input type=checkbox id=b>
<input type=radio name=r id=c checked><input type=radio name=r id=d></form>`)
	s := NewState(doc)
	a, b, c, d := byID(t, doc, "a"), byID(t, doc, "b"), byID(t, doc, "c"), byID(t, doc, "d")
	s.Click(a)
	s.Click(b)
	s.Click(d)
	want := map[*dom.Node]bool{a: false, b: true, c: false, d: true}
	if got := s.Edits().Checked; !reflect.DeepEqual(got, want) {
		t.Errorf("Edits = %v, want %v", got, want)
	}
	s.Click(a)
	s.Click(b)
	s.Click(c)
	if got := s.Edits().Checked; len(got) != 0 {
		t.Errorf("after undoing, Edits = %v, want empty", got)
	}
}

func TestStateEditsFeedBuild(t *testing.T) {
	doc := parse(t, `<form action="/go"><input type=checkbox name=c1 value=x id=a>
<input type=checkbox name=c2 id=b checked>
<input type=radio name=r value=one id=c checked><input type=radio name=r value=two id=d></form>`)
	s := NewState(doc)
	s.Click(byID(t, doc, "a"))
	s.Click(byID(t, doc, "b"))
	s.Click(byID(t, doc, "d"))
	sub, err := Build(doc, "http://example.com/", byTag(t, doc, "form"), nil, s.Edits())
	if err != nil {
		t.Fatal(err)
	}
	if want := "http://example.com/go?c1=x&r=two"; sub.URL != want {
		t.Errorf("URL = %s, want %s", sub.URL, want)
	}
}

func TestStateDoubleCheckedRadioFeedsBuild(t *testing.T) {
	src := `<form method="post" action="/x">
<input type="radio" name="r" value="a" checked>
<input type="radio" name="r" value="b" checked>
</form>`
	doc := parse(t, src)
	sub, err := Build(doc, "http://example.com/", byTag(t, doc, "form"), nil, NewState(doc).Edits())
	if err != nil {
		t.Fatal(err)
	}
	if string(sub.Body) != "r=b" {
		t.Errorf("body = %s, want r=b (the viewer's state and the submission must agree)", sub.Body)
	}
}

func selectedIDs(s *State, sel *dom.Node) []string {
	var ids []string
	for _, o := range s.Selected(sel) {
		ids = append(ids, o.Attr["id"])
	}
	return ids
}

func TestStateSelectInitial(t *testing.T) {
	doc := parse(t, `<form>
<select id=a><option id=a1>A<option id=a2 selected>B<option id=a3>C</select>
<select id=b><option id=b1 selected>A<option id=b2>B<option id=b3 selected>C</select>
<select id=c><option id=c1 disabled>A<option id=c2>B<option id=c3>C</select>
<select id=d multiple><option id=d1 selected>A<option id=d2>B<option id=d3 selected>C</select>
</form>`)
	s := NewState(doc)
	cases := []struct {
		sel  string
		want []string
	}{
		{"a", []string{"a2"}},
		{"b", []string{"b3"}},
		{"c", []string{"c2"}},
		{"d", []string{"d1", "d3"}},
	}
	for _, c := range cases {
		if got := selectedIDs(s, byID(t, doc, c.sel)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("select %s: selected %v, want %v", c.sel, got, c.want)
		}
	}
	if len(s.Edits().Selected) != 0 {
		t.Errorf("fresh state has select edits: %v", s.Edits().Selected)
	}
}

func TestStateSelectChoose(t *testing.T) {
	doc := parse(t, `<form>
<select id=a><option id=a1>A<option id=a2 selected>B<option id=a3 disabled>C</select>
<select id=m multiple><option id=m1 selected>A<option id=m2>B</select>
</form>`)
	s := NewState(doc)
	a, m := byID(t, doc, "a"), byID(t, doc, "m")
	s.Choose(a, byID(t, doc, "a1"))
	if got := selectedIDs(s, a); !reflect.DeepEqual(got, []string{"a1"}) {
		t.Errorf("single: selected %v, want [a1]", got)
	}
	s.Choose(a, byID(t, doc, "a3")) // disabled: ignored
	if got := selectedIDs(s, a); !reflect.DeepEqual(got, []string{"a1"}) {
		t.Errorf("disabled: selected %v, want [a1]", got)
	}
	s.Choose(a, byID(t, doc, "m2")) // not an option of a: ignored
	if got := selectedIDs(s, a); !reflect.DeepEqual(got, []string{"a1"}) {
		t.Errorf("foreign option: selected %v, want [a1]", got)
	}
	s.Choose(m, byID(t, doc, "m2"))
	if got := selectedIDs(s, m); !reflect.DeepEqual(got, []string{"m1", "m2"}) {
		t.Errorf("multiple: selected %v, want [m1 m2]", got)
	}
	s.Choose(m, byID(t, doc, "m1"))
	if got := selectedIDs(s, m); !reflect.DeepEqual(got, []string{"m2"}) {
		t.Errorf("multiple toggle: selected %v, want [m2]", got)
	}
}

func TestStateSelectEdits(t *testing.T) {
	doc := parse(t, `<form>
<select id=a><option id=a1>A<option id=a2 selected>B<option id=a3>C</select>
<select id=b><option id=b1>A<option id=b2>B</select>
</form>`)
	s := NewState(doc)
	a := byID(t, doc, "a")
	a1, a2, a3 := byID(t, doc, "a1"), byID(t, doc, "a2"), byID(t, doc, "a3")
	s.Choose(a, a3)
	want := map[*dom.Node]bool{a1: false, a2: false, a3: true}
	if got := s.Edits().Selected; !reflect.DeepEqual(got, want) {
		t.Errorf("Edits.Selected = %v, want every option of a: %v", got, want)
	}
	s.Choose(a, a2)
	if got := s.Edits().Selected; len(got) != 0 {
		t.Errorf("after restoring, Edits.Selected = %v, want empty", got)
	}
}

func TestStateSelectEditsFeedBuild(t *testing.T) {
	doc := parse(t, `<form action="/go">
<select name=s><option id=o1 value=one>1<option id=o2 value=two selected>2<option id=o3>Three</select>
<select name=m multiple><option id=m1 value=x selected>X<option id=m2 value=y>Y</select>
</form>`)
	s := NewState(doc)
	s.Choose(byID(t, doc, "o1").Parent, byID(t, doc, "o3"))
	s.Choose(byID(t, doc, "m1").Parent, byID(t, doc, "m2"))
	sub, err := Build(doc, "http://example.com/", byTag(t, doc, "form"), nil, s.Edits())
	if err != nil {
		t.Fatal(err)
	}
	if want := "http://example.com/go?s=Three&m=x&m=y"; sub.URL != want {
		t.Errorf("URL = %s, want %s", sub.URL, want)
	}
}
