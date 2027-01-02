//go:build browser

package viewer

import (
	"os"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/locale"
)

// The viewer's own UI text (the popup menu and the save-result
// window titles) follows the system locale: Japanese for a
// ja locale, English for any other set locale. With no locale
// set at all it defaults to Japanese. Detection reads the
// usual environment variables — LANGUAGE (first entry), then
// LC_ALL, LC_MESSAGES and LANG — and falls back to the user's
// display language on Windows if no language is specified.

type uiStrings struct {
	Bookmarks                                                       string
	History                                                         string
	HistoryList                                                     string
	Back                                                            string
	Forward                                                         string
	Reload                                                          string
	Settings                                                        string
	Save                                                            string
	SavePDF                                                         string
	SavePNG                                                         string
	SaveText                                                        string
	Saved                                                           string
	SaveFailed                                                      string
	Debug                                                           string
	Console, ConsoleInput, ConsoleDisabled, ConsoleBusy, Run, Close string
	ViewSource                                                      string
	LintHTML, LintCSS, PageInfo, ClearLog                           string
	FilterAll, FilterErrors, FilterWarnings                         string
	CopyLog, SaveLog, ConsoleCounts                                 string
	OK                                                              string
	Cancel                                                          string
	ClipboardRead, ClipboardAllow, ClipboardDeny, ClipboardLocal    string
	NewTab, CloseTab, Loading, LoadFailed                           string
	FontDownloading, FontDownloaded, FontDownloadFailed             string
	Copy, OpenInNewTab, ShowInfo                                    string
	InfoTitle, InfoPageTitle, InfoURL, InfoElement, InfoSelector    string
	InfoLink, InfoErrors, InfoNone                                  string
	InfoCopyHint, Copied                                            string
	TextSizeMenu, TextSize, LineSpacing, OriginalSize               string
}

var uiStringsJA = uiStrings{
	Bookmarks: "ブックマーク",
	History:   "履歴", HistoryList: "一覧表示",
	Back: "戻る", Forward: "進む", Reload: "ページを更新",
	Settings: "設定",
	Save:     "保存", SavePDF: "PDFで保存", SavePNG: "PNGで保存", SaveText: "テキストで保存",
	Saved: "保存しました", SaveFailed: "保存に失敗しました",
	Debug: "デバッグ", ViewSource: "ソースコードを表示",
	Console: "コンソール", ConsoleInput: "JavaScript を入力", ConsoleDisabled: "このページでは JavaScript を実行できません。",
	ConsoleBusy: "実行中…", Run: "実行", Close: "閉じる",
	LintHTML: "HTMLをリント", LintCSS: "CSSをリント", PageInfo: "ページ情報", ClearLog: "ログを消去",
	FilterAll: "すべて表示", FilterErrors: "エラーのみ", FilterWarnings: "警告とエラー",
	CopyLog: "ログをコピー", SaveLog: "ログを保存", ConsoleCounts: "（エラー %d・警告 %d）",
	OK: "OK", Cancel: "キャンセル",
	ClipboardRead: "クリップボードの読み取り", ClipboardAllow: "許可", ClipboardDeny: "拒否", ClipboardLocal: "ローカルファイル",
	FontDownloading:    "日本語フォントをダウンロードしています… ダウンロードが終わるまで、一部の文字が □ で表示されます",
	FontDownloaded:     "日本語フォントのダウンロードが完了しました。再起動すると日本語が正しく表示されます",
	FontDownloadFailed: "日本語フォントのダウンロードに失敗しました。次回起動時に再試行します",
	NewTab:             "新しいタブ", CloseTab: "タブを閉じる", Loading: "読み込み中…", LoadFailed: "読み込めませんでした",
	Copy: "コピー", OpenInNewTab: "新しいタブで開く", ShowInfo: "情報を表示",
	InfoTitle: "情報", InfoPageTitle: "タイトル", InfoURL: "URL", InfoElement: "要素", InfoSelector: "CSSセレクタ",
	InfoLink: "リンク", InfoErrors: "エラー", InfoNone: "なし",
	InfoCopyHint: "項目をクリックするとコピーできます", Copied: "コピーしました",
	TextSizeMenu: "文字サイズ…", TextSize: "文字サイズ", LineSpacing: "行間", OriginalSize: "元のサイズ",
}

var uiStringsEN = uiStrings{
	Bookmarks: "Bookmarks",
	History:   "History", HistoryList: "Show History",
	Back: "Back", Forward: "Forward", Reload: "Reload Page",
	Settings: "Settings",
	Save:     "Save", SavePDF: "Save as PDF", SavePNG: "Save as PNG", SaveText: "Save as Text",
	Saved: "Saved", SaveFailed: "Failed to save",
	Debug: "Debug", ViewSource: "View Page Source",
	Console: "Console", ConsoleInput: "Enter JavaScript", ConsoleDisabled: "JavaScript is unavailable on this page.",
	ConsoleBusy: "Running…", Run: "Run", Close: "Close",
	LintHTML: "Lint HTML", LintCSS: "Lint CSS", PageInfo: "Page Info", ClearLog: "Clear Log",
	FilterAll: "Show All", FilterErrors: "Errors Only", FilterWarnings: "Warnings & Errors",
	CopyLog: "Copy Log", SaveLog: "Save Log", ConsoleCounts: "(%d errors, %d warnings)",
	OK: "OK", Cancel: "Cancel",
	ClipboardRead: "Read clipboard", ClipboardAllow: "Allow", ClipboardDeny: "Deny", ClipboardLocal: "Local file",
	FontDownloading:    "Downloading a Japanese font… Some characters are shown as boxes until it finishes",
	FontDownloaded:     "The Japanese font has been downloaded. Restart the browser to display Japanese correctly",
	FontDownloadFailed: "Downloading the Japanese font failed. It will be retried on the next start",
	NewTab:             "New Tab", CloseTab: "Close Tab", Loading: "Loading…", LoadFailed: "Could not load the page",
	Copy: "Copy", OpenInNewTab: "Open in New Tab", ShowInfo: "Show Info",
	InfoTitle: "Info", InfoPageTitle: "Title", InfoURL: "URL", InfoElement: "Element", InfoSelector: "CSS Selector",
	InfoLink: "Link", InfoErrors: "Errors", InfoNone: "None",
	InfoCopyHint: "Click an item to copy it", Copied: "Copied",
	TextSizeMenu: "Text Size…", TextSize: "Text size", LineSpacing: "Line spacing", OriginalSize: "Original",
}

// uiText is the UI text for this run, chosen once at startup.
var uiText = currentUIStrings()

func currentUIStrings() uiStrings {
	return uiStringsForLocale(resolveUILocale(os.Getenv, locale.DisplayLanguage))
}

func resolveUILocale(getenv func(string) string, displayLanguage func() string) string {
	loc := pickLocale(getenv)
	switch strings.ToUpper(strings.SplitN(loc, ".", 2)[0]) {
	case "", "C", "POSIX":
		if native := displayLanguage(); native != "" {
			return native
		}
	}
	return loc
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
