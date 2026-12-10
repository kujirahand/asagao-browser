package css

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// TestClassesMatchCachedEqualsScan pins the cached classesMatch to the
// scanning version for whitespace kinds, repeated tokens and wants of
// every size path (one, several, more than 64).
func TestClassesMatchCachedEqualsScan(t *testing.T) {
	haves := []string{
		"", " ", "a", "a b", "  a\tb\nc\fd\re ", "a a b", "a b", "a　b",
		"ab", "x-y z_w", strings.Repeat("k ", 100),
	}
	var many []string
	for i := 0; i < 70; i++ {
		many = append(many, "k")
	}
	wantsList := [][]string{
		{"a"}, {"b"}, {"ab"}, {"a", "b"}, {"b", "a"}, {"a", "a"}, {"a", "e"},
		{"a", "z"}, {"x-y", "z_w"}, {"k"}, many, append(append([]string{}, many...), "q"),
	}
	for _, have := range haves {
		for _, wants := range wantsList {
			want := classesMatchScan(have, wants)
			for round := 0; round < 2; round++ { // miss, then hit
				if got := classesMatch(have, wants); got != want {
					t.Errorf("classesMatch(%q, %q) round %d = %v, want %v", have, wants, round, got, want)
				}
			}
		}
	}
}

// TestClassTokenCacheReusesSet checks that the same class string yields
// the same token set object, that over-long strings are not cached and
// that the cache is cleared instead of growing past its limit.
func TestClassTokenCacheReusesSet(t *testing.T) {
	c := &classTokenCache{sets: map[string]map[string]struct{}{}}
	s1, ok := c.get("a b a")
	if !ok {
		t.Fatal("short string not cached")
	}
	if want := map[string]struct{}{"a": {}, "b": {}}; !reflect.DeepEqual(s1, want) {
		t.Fatalf("tokens = %v, want %v", s1, want)
	}
	// A distinct string value with the same contents hits the same entry.
	s2, _ := c.get(strings.Join([]string{"a", "b", "a"}, " "))
	if reflect.ValueOf(s1).Pointer() != reflect.ValueOf(s2).Pointer() {
		t.Error("same class string built a new token set")
	}
	if c.size() != 1 {
		t.Errorf("size = %d, want 1", c.size())
	}

	long := strings.Repeat("x", classCacheMaxLen+1)
	if _, ok := c.get(long); ok {
		t.Error("over-long string was cached")
	}
	if !classesMatch(long, []string{long}) || classesMatch(long, []string{"x"}) {
		t.Error("over-long string fallback mismatched")
	}

	for i := 0; c.size() < classCacheMaxEntries; i++ {
		c.get(fmt.Sprintf("c%d", i))
	}
	c.get("overflow")
	if c.size() != 1 {
		t.Errorf("size after overflow = %d, want 1 (cleared)", c.size())
	}
}

// TestClassTokenCacheConcurrent exercises the shared cache from several
// goroutines; run with -race to check the locking.
func TestClassTokenCacheConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				have := fmt.Sprintf("p%d q%d shared", i%50, g)
				if !classesMatch(have, []string{"shared", fmt.Sprintf("q%d", g)}) {
					t.Errorf("no match for %q", have)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

// TestRareClassBucketKey pins the bucket key choice: the least frequent
// class of the rightmost compound, the first one on a tie, and the first
// one without a frequency table.
func TestRareClassBucketKey(t *testing.T) {
	rules := parseSheet(`.a.b.c{color:red}.p.q{color:blue}#i.a.b{color:green}`)
	freq := map[string]int{"a": 9, "b": 2, "c": 2, "p": 3, "q": 3}
	keys := func(ix *ruleIndex) map[string][]int {
		out := map[string][]int{}
		for k, v := range ix.byClass {
			out[k] = v
		}
		return out
	}
	got := keys(newRuleIndexFreq(rules, freq))
	// .a.b.c -> b (rarest, before c on the tie); .p.q -> p (tie);
	// #i.a.b stays in byID.
	if want := map[string][]int{"b": {0}, "p": {1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("with freq: byClass = %v, want %v", got, want)
	}
	got = keys(newRuleIndex(rules))
	if want := map[string][]int{"a": {0}, "p": {1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("without freq: byClass = %v, want %v", got, want)
	}
	// A class absent from the document counts as 0 and wins.
	got = keys(newRuleIndexFreq(parseSheet(`.a.zz{color:red}`), freq))
	if _, ok := got["zz"]; !ok {
		t.Errorf("absent class not chosen: %v", got)
	}
	if !hasMultiClassKey(rules) || hasMultiClassKey(parseSheet(`.a{x:y}#i.a.b{x:y}`)) {
		t.Error("hasMultiClassKey mismatch")
	}
}

// TestClassFrequencies counts each element once per distinct token,
// shadow trees included.
func TestClassFrequencies(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><body><div class="a a b"><p class="a">t</p><span class=" b  c ">s</span></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	host := doc.Body.Children[0]
	host.ShadowRoot = &dom.Node{Tag: "#shadow-root", Children: []*dom.Node{{Tag: "i", Attr: map[string]string{"class": "c"}}}}
	got := classFrequencies(doc.Body)
	want := map[string]int{"a": 2, "b": 2, "c": 2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("classFrequencies = %v, want %v", got, want)
	}
}

// TestRuleIndexFreqMatchesBruteForce proves the frequency-keyed index
// returns exactly what matchRules returns for every element.
func TestRuleIndexFreqMatchesBruteForce(t *testing.T) {
	src := `<html><body><div id="a" class="x y z"><p class="x y">t</p><p class="y z w">u</p>` +
		`<span class="x">s</span></div><ul><li class="w y">1</li><li class="y">2</li></ul></body></html>`
	sheet := `.x.y{color:red}.y.z{color:blue}.z.y.x{color:green}p.w.y{color:gray}.x.missing{color:black}` +
		`div .y.x{color:teal}li.y.w:first-child{color:olive}.y{color:pink}*.z.w{color:navy}:is(.x).y{color:lime}`
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	start := doc.Body
	for start.Parent != nil && !start.Parent.IsText() {
		start = start.Parent
	}
	rules := parseSheet(sheet)
	ix := newRuleIndexFreq(rules, classFrequencies(start))
	var walk func(n *dom.Node)
	checked := 0
	walk = func(n *dom.Node) {
		if !n.IsText() {
			checked++
			want := matchRules(rules, n, nil)
			got := ix.match(n, nil)
			if (len(want) != 0 || len(got) != 0) && !reflect.DeepEqual(want, got) {
				t.Errorf("node <%s class=%q>: mismatch\nwant: %+v\ngot:  %+v", n.Tag, n.Attr["class"], want, got)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(start)
	if checked == 0 {
		t.Fatal("no nodes checked")
	}
}
