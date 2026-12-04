//go:build windows

package syslocale

import (
	"syscall"
	"unsafe"
)

const muiLanguageName = 0x8 // MUI_LANGUAGE_NAME

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetUserPreferredUILangs  = kernel32.NewProc("GetUserPreferredUILanguages")
	procGetUserDefaultLocaleName = kernel32.NewProc("GetUserDefaultLocaleName")
)

// osLocale reports the Windows language: the first preferred UI language, else
// the user default locale name. It is a variable so tests can replace it.
var osLocale = func() string {
	if s := preferredUILanguage(); s != "" {
		return s
	}
	return defaultLocaleName()
}

func preferredUILanguage() string {
	var n, size uint32
	r, _, _ := procGetUserPreferredUILangs.Call(muiLanguageName,
		uintptr(unsafe.Pointer(&n)), 0, uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 {
		return ""
	}
	buf := make([]uint16, size)
	r, _, _ = procGetUserPreferredUILangs.Call(muiLanguageName,
		uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	// The buffer is a double-null-terminated multi-string; take the first.
	for i, c := range buf {
		if c == 0 {
			return syscall.UTF16ToString(buf[:i])
		}
	}
	return ""
}

func defaultLocaleName() string {
	buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	r, _, _ := procGetUserDefaultLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
