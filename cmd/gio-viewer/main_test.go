//go:build browser

package main

import "testing"

func TestScriptNavGenerationDiscardsStale(t *testing.T) {
	st := &browserState{}
	gen1 := st.beginNavGeneration()
	st.offerScriptNav(scriptNavReq{url: "http://a/", gen: gen1})

	// A new page is applied: the slot is cleared and the generation bumped.
	gen2 := st.beginNavGeneration()
	if got := st.takeScriptNav(); got != nil {
		t.Fatalf("request from the replaced page survived apply: %+v", got)
	}

	// A late write from the old session carries the old generation.
	st.offerScriptNav(scriptNavReq{url: "http://stale/", gen: gen1})
	if got := st.takeScriptNav(); got != nil {
		t.Fatalf("stale request was not discarded: %+v", got)
	}

	// A late write from the old session must not overwrite a valid
	// request the current page already stored.
	st.offerScriptNav(scriptNavReq{url: "http://b/", replace: true, reload: true, gen: gen2})
	st.offerScriptNav(scriptNavReq{url: "http://stale2/", gen: gen1})
	got := st.takeScriptNav()
	if got == nil || got.url != "http://b/" || !got.replace || !got.reload {
		t.Fatalf("takeScriptNav = %+v, want the current request", got)
	}
	if again := st.takeScriptNav(); again != nil {
		t.Fatalf("second takeScriptNav = %+v, want nil", again)
	}
}
