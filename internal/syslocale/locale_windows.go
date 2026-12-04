//go:build windows

package syslocale

import (
	"syscall"
	"unsafe"

	"github.com/kujirahand/asagao-browser/internal/locale"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultLocaleName = kernel32.NewProc("GetUserDefaultLocaleName")
)

// osLocale reports the Windows language: the first preferred UI language
// (via internal/locale, shared with the viewer's language detection), else
// the user default locale name. It is a variable so tests can replace it.
var osLocale = func() string {
	if s := locale.DisplayLanguage(); s != "" {
		return s
	}
	return defaultLocaleName()
}

func defaultLocaleName() string {
	buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	r, _, _ := procGetUserDefaultLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
