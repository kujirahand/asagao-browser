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
