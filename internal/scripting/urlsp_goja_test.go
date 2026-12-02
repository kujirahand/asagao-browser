//go:build asagao_js

package scripting

import (
	"testing"
	"time"
)

// The KonaWiki3 drawer iterates new URLSearchParams(location.search).entries();
// URLSearchParams used to lack entries/keys/values/forEach/append/set/delete.
func TestURLSearchParamsIteration(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p></p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var p = new URLSearchParams('?Page&action=edit&x=1&x=2');
		var out = [];
		for (const [k, v] of p.entries()) out.push(k + '=' + v);
		p.append('y', '3'); p.set('x', '9'); p.delete('action');
		console.log(out.join(','), p.toString(), p.getAll('x').length);
	`}})
	s.sync(func() {})
	want := "log: Page=,action=edit,x=1,x=2 Page=&x=9&y=3 1"
	if got := logs.String(); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestURLSearchParamsLiveBehavior(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p></p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
 var p = new URLSearchParams('a=1');
 var it = p.entries(); p.append('b', '2');
 console.log(it.next().value.join(':'), it.next().value.join(':'), it.next().done, [...p].length);
 var seen = [];
 p.forEach((v, k, owner) => { seen.push(k + (owner === p)); if (k === 'a') p.append('c', '3'); });
 console.log(seen.join(','));
 try { p.forEach(() => { throw new Error('boom'); }); } catch (e) { console.log(e.message); }
 try { p.forEach(null); } catch (e) { console.log(e instanceof TypeError); }
 var u = new URL('https://example.com/?a=1#x');
 u.searchParams.set('a', '2'); console.log(u.href, u.search, u.toString());
 u.searchParams.delete('a'); console.log(u.href, u.search);
 `}})
	s.sync(func() {})
	want := "log: a:1 b:2 true 2|log: atrue,btrue,ctrue|log: boom|log: true|log: https://example.com/?a=2#x ?a=2 https://example.com/?a=2#x|log: https://example.com/#x "
	if got := logs.String(); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
