//go:build browser

package viewer

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func savePage(p *giobackend.Parsed, format string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return savePageTo(p, format, filepath.Join(home, "Downloads"))
}

func savePageTo(p *giobackend.Parsed, format, downloads string) (string, error) {
	files, err := renderer.Export(p, format)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no pages to save")
	}
	if err := os.MkdirAll(downloads, 0o700); err != nil {
		return "", err
	}
	// Give each export its own directory so repeat saves never overwrite
	// an earlier export and all images from a multi-page export stay together.
	dir, err := os.MkdirTemp(downloads, "asagao-")
	if err != nil {
		return "", err
	}
	for i, data := range files {
		name := "page." + format
		if len(files) > 1 {
			name = fmt.Sprintf("page-%03d.%s", i+1, format)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}
