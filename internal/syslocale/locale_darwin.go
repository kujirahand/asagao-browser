//go:build darwin

package syslocale

import (
	"context"
	"os/exec"
	"time"
)

// osLocale reports the macOS language: the first AppleLanguages entry, else
// AppleLocale. It is a variable so tests can replace it.
var osLocale = func() string {
	if s := firstDefaultsElement(defaultsRead("AppleLanguages")); s != "" {
		return s
	}
	return firstDefaultsElement(defaultsRead("AppleLocale"))
}

func defaultsRead(key string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", key).Output()
	if err != nil {
		return ""
	}
	return string(out)
}
