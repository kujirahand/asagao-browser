//go:build asagao_js && (darwin || linux || freebsd || openbsd || netbsd || dragonfly)

package scripting

import (
	"os"

	"golang.org/x/sys/unix"
)

const idbDiskSupported = true

func lockIDBFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
