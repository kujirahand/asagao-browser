//go:build asagao_js && !windows && !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package scripting

import (
	"errors"
	"os"
)

const idbDiskSupported = false

func lockIDBFile(string) (*os.File, error) {
	return nil, errors.New("IndexedDB file locking is unavailable")
}
