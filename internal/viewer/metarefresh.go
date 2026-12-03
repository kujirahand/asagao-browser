//go:build browser

package viewer

import (
	"net/url"
	"path/filepath"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

type scheduledRefresh struct {
	at        time.Time
	loc, frag string
	reload    bool
}

// scheduleMetaRefresh handles the first valid directive in the loaded markup.
// It runs once per page, not on relayouts or JavaScript DOM mutations.
func (lp *loadedPage) scheduleMetaRefresh(doc *dom.Document, now time.Time, scriptsEnabled bool) *scheduledRefresh {
	if doc == nil || isBookmarksLoc(lp.loc) {
		return nil
	}
	for _, directive := range doc.MetaRefreshes {
		if directive.InNoscript && scriptsEnabled {
			continue
		}
		loc, frag, ok := lp.metaRefreshTarget(directive.URL)
		if ok {
			return &scheduledRefresh{
				at: now.Add(directive.Delay), loc: loc, frag: frag,
				reload: loc == lp.loc && frag == lp.frag,
			}
		}
	}
	return nil
}

// metaRefreshTarget resolves relative URLs using the document base, not the
// temporary file netload uses. Remote documents may only navigate to HTTP(S).
// A local document can also navigate to relative local files.
func (lp *loadedPage) metaRefreshTarget(href string) (loc, frag string, ok bool) {
	if href == "" {
		return lp.loc, lp.frag, lp.loc != ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", "", false
	}
	base, dir := lp.linkTarget()
	if base != nil {
		u = base.ResolveReference(u)
	}
	frag, u.Fragment, u.RawFragment = u.EscapedFragment(), "", ""
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() == "" {
			return "", "", false
		}
		return u.String(), frag, true
	case "":
		if base != nil || dir == "" || u.Host != "" || filepath.IsAbs(filepath.FromSlash(u.Path)) || filepath.VolumeName(filepath.FromSlash(u.Path)) != "" {
			return "", "", false
		}
		if u.Path == "" {
			return lp.loc, frag, true
		}
		return filepath.Join(dir, filepath.FromSlash(u.Path)), frag, true
	default:
		return "", "", false
	}
}

func (st *browserState) armMetaRefresh(now time.Time) {
	st.refresh = st.page.scheduleMetaRefresh(st.page.doc.DOM, now, scripting.New().Enabled())
}

func (st *browserState) takeMetaRefresh(now time.Time) *scheduledRefresh {
	if st.loading || st.refresh == nil || now.Before(st.refresh.at) {
		return nil
	}
	req := st.refresh
	st.refresh = nil
	return req
}
