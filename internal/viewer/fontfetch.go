//go:build browser

package viewer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/fontfetch"
)

// fallbackFontDeps は、フォールバックフォントの自動ダウンロード
// （Issue #340、Issue #298 §8.2）の判定に使う部品です。テストでは偽物を渡します。
type fallbackFontDeps struct {
	mode   string // "auto" | "off"
	needs  func() bool
	pick   func() (id string, pkg fontdefaults.Package, ok bool)
	should func(id string, pkg fontdefaults.Package) bool
	fetch  func(ctx context.Context, id string, pkg fontdefaults.Package) error
	logf   func(format string, args ...any)
	// notify reports the progress for the UI notice. It may be nil.
	notify func(state fontNoticeState)
}

// runFallbackFontFetch performs the trigger decision once and, when every
// gate passes, fetches. It is meant to be called in a goroutine.
//
// Gates, in order: mode is not "off"; a downloadable package exists for the
// language; the font resolution qualifies (needs); the package is not already
// fetched or ruled out (should). Downloaded fonts apply from the next start.
func runFallbackFontFetch(ctx context.Context, deps fallbackFontDeps) {
	if deps.mode == "off" {
		return
	}
	id, pkg, ok := deps.pick()
	if !ok {
		return
	}
	if !deps.needs() {
		return
	}
	if !deps.should(id, pkg) {
		return
	}
	notify := func(state fontNoticeState) {
		if deps.notify != nil {
			deps.notify(state)
		}
	}
	notify(fontNoticeDownloading)
	err := deps.fetch(ctx, id, pkg)
	switch {
	case err == nil:
		notify(fontNoticeDownloaded)
		deps.logf("font configuration: downloaded the fallback font %q; it applies after restarting the browser", id)
	case errors.Is(err, fontfetch.ErrLocked):
		notify(fontNoticeNone)
		deps.logf("font configuration: skipped downloading the fallback font %q: another download is in progress", id)
	default:
		notify(fontNoticeFailed)
		deps.logf("font configuration: could not download the fallback font %q: %v", id, err)
	}
}

// fallbackFontFetchTimeout bounds the whole background job, including
// waiting for the font set; fontfetch has its own per-download timeout.
const fallbackFontFetchTimeout = 5 * time.Minute

// startFallbackFontFetch launches the background fallback-font download for
// lang. It returns immediately; nothing waits for it, and the fonts apply from
// the next start (decision D10). mode is "auto" or "off".
func startFallbackFontFetch(table *fontdefaults.Table, lang, mode string) {
	if table == nil || mode == "off" {
		return
	}
	var fetcher fontfetch.Fetcher
	deps := fallbackFontDeps{
		mode:  mode,
		needs: renderer.NeedsFallbackFonts,
		pick: func() (string, fontdefaults.Package, bool) {
			return fontfetch.PackageForLang(table, lang)
		},
		should: func(id string, pkg fontdefaults.Package) bool {
			return fetcher.ShouldFetch(id, pkg, time.Now())
		},
		fetch: fetcher.Fetch,
		logf: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		},
		notify: func(state fontNoticeState) {
			setFontNotice(state)
			if winRef != nil {
				winRef.Invalidate()
			}
		},
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), fallbackFontFetchTimeout)
		defer cancel()
		runFallbackFontFetch(ctx, deps)
	}()
}
