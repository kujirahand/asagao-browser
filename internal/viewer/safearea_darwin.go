//go:build browser && darwin

package viewer

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

static double asagaoTopSafeInset(uintptr_t viewRef) {
	@autoreleasepool {
		NSView *view = (__bridge NSView *)(void *)viewRef;
		NSScreen *screen = view.window.screen;
		if (screen == nil) {
			screen = NSScreen.mainScreen;
		}
		if (screen == nil) {
			return 0;
		}
		if (@available(macOS 12.0, *)) {
			return screen.safeAreaInsets.top;
		}
		return 0;
	}
}
*/
import "C"

import "gioui.org/app"

// topSafeInsetDp は、ウィンドウがあるスクリーンの上端のセーフエリア（ノッチ帯）の
// 高さを dp（ポイント）で返す。ノッチのないスクリーンや取得できないときは 0。
// Gio は macOS のフルスクリーンで画面全体をビューの大きさとして渡すが、
// ノッチ付きの MacBook ではその上端がノッチ帯に隠れる。
func topSafeInsetDp(view app.ViewEvent) float32 {
	v, ok := view.(app.AppKitViewEvent)
	if !ok || v.View == 0 {
		return 0
	}
	return float32(C.asagaoTopSafeInset(C.uintptr_t(v.View)))
}
