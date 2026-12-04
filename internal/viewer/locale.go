//go:build browser

package viewer

import (
	"os"
	"strings"
)

// The viewer's own UI text (the popup menu and the save-result
// window titles) follows the system locale: Japanese for a
// ja locale, English for any other set locale. With no locale
// set at all it defaults to Japanese. Detection reads the
// usual environment variables — LANGUAGE (first entry), then
// LC_ALL, LC_MESSAGES and LANG — so it follows the environment
// the process was launched with.

type uiStrings struct {
	Back                                                         string
	Forward                                                      string
	Reload                                                       string
	CopyURL                                                      string
	SavePDF                                                      string
	SavePNG                                                      string
	Saved                                                        string
	SaveFailed                                                   string
	Bookmarks                                                    string
	Debug                                                        string
	ViewSource                                                   string
	ClipboardRead, ClipboardAllow, ClipboardDeny, ClipboardLocal string
}

var uiStringsJA = uiStrings{
	Back: "戻る", Forward: "進む", Reload: "再読み込み", CopyURL: "URLをコピー",
	SavePDF: "ページをPDFで保存", SavePNG: "ページをPNGで保存",
	Saved: "保存しました", SaveFailed: "保存に失敗しました",
	Bookmarks: "ブックマーク管理",
	Debug:     "デバッグ", ViewSource: "ソースコードを表示",
	ClipboardRead: "クリップボードの読み取り", ClipboardAllow: "許可", ClipboardDeny: "拒否", ClipboardLocal: "ローカルファイル",
}

var uiStringsEN = uiStrings{
	Back: "Back", Forward: "Forward", Reload: "Reload", CopyURL: "Copy URL",
	SavePDF: "Save Page as PDF", SavePNG: "Save Page as PNG",
	Saved: "Saved", SaveFailed: "Failed to save",
	Bookmarks: "Manage Bookmarks",
	Debug:     "Debug", ViewSource: "View Page Source",
	ClipboardRead: "Read clipboard", ClipboardAllow: "Allow", ClipboardDeny: "Deny", ClipboardLocal: "Local file",
}

// uiText is the UI text for this run, chosen once at startup.
var uiText = currentUIStrings()

func currentUIStrings() uiStrings {
	return uiStringsForLocale(pickLocale(os.Getenv))
}

// pickLocale returns the first set locale variable, in the
// order gettext uses.
func pickLocale(getenv func(string) string) string {
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		v := getenv(key)
		if key == "LANGUAGE" {
			v = strings.Split(v, ":")[0]
		}
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func uiStringsForLocale(loc string) uiStrings {
	if loc == "" {
		return uiStringsJA
	}
	if strings.HasPrefix(strings.ToLower(loc), "ja") {
		return uiStringsJA
	}
	return uiStringsEN
}
