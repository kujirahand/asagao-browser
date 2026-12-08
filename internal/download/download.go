// Package download decides whether a response should be saved to disk
// instead of rendered, picks the saved file's name and location, and
// writes it (Issue #586). It does no networking.
package download

import (
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// MaxBytes is the largest download Save accepts (2 GiB).
const MaxBytes int64 = 2 << 30

const fallbackName = "download"

// DefaultDir returns the directory downloads are saved to when none is
// configured: the XDG download directory on Linux when it is set to an
// absolute path, otherwise ~/Downloads. Without a home directory it
// returns the relative "Downloads".
func DefaultDir() string {
	if runtime.GOOS == "linux" {
		if d := os.Getenv("XDG_DOWNLOAD_DIR"); filepath.IsAbs(d) {
			return d
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "Downloads"
	}
	return filepath.Join(home, "Downloads")
}

// IsDownload reports whether a response with the given Content-Type and
// Content-Disposition headers should be saved rather than rendered.
// force makes it true unconditionally (<a download>). A missing
// Content-Type is not a download, so the caller can sniff the body.
func IsDownload(contentType, contentDisposition string, force bool) bool {
	if force {
		return true
	}
	if contentDisposition != "" {
		if typ, _, err := mime.ParseMediaType(contentDisposition); err == nil && strings.ToLower(typ) == "attachment" {
			return true
		}
	}
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = contentType
		if i := strings.IndexByte(mt, ';'); i >= 0 {
			mt = mt[:i]
		}
	}
	mt = strings.ToLower(strings.TrimSpace(mt))
	switch {
	case mt == "":
		return false
	case strings.HasPrefix(mt, "text/"), strings.HasPrefix(mt, "image/"):
		return false
	case mt == "application/xhtml+xml", mt == "application/json", mt == "application/xml":
		return false
	case strings.HasSuffix(mt, "+xml"):
		return false
	}
	return true
}

// Filename picks the name a download is saved under. In order of
// preference: the Content-Disposition filename* / filename, suggested
// (the <a download> value), the last element of pageURL's path, and
// "download" with an extension guessed from contentType. The result
// is a plain file name: directories, control characters and "."/".."
// are removed.
func Filename(contentDisposition string, pageURL *url.URL, suggested, contentType string) string {
	if contentDisposition != "" {
		if _, params, err := mime.ParseMediaType(contentDisposition); err == nil || params != nil {
			if n := sanitize(decodeExtValue(params["filename*"])); n != "" {
				return n
			}
			if n := sanitize(params["filename"]); n != "" {
				return n
			}
		}
	}
	if n := sanitize(suggested); n != "" {
		return n
	}
	if pageURL != nil {
		if n := sanitize(path.Base(pageURL.Path)); n != "" && pageURL.Path != "" {
			return n
		}
	}
	name := fallbackName
	if mt, _, err := mime.ParseMediaType(contentType); err == nil {
		if exts, err := mime.ExtensionsByType(mt); err == nil && len(exts) > 0 {
			name += exts[0]
		}
	}
	return name
}

// decodeExtValue decodes an RFC 5987 value of the form
// charset'lang'percent-encoded. Only UTF-8 is decoded; any other input
// yields "". mime.ParseMediaType already decodes filename* values, so
// the raw form is handled only if it is still present.
func decodeExtValue(v string) string {
	if v == "" {
		return ""
	}
	parts := strings.SplitN(v, "'", 3)
	if len(parts) != 3 {
		// Already decoded by mime.ParseMediaType.
		return v
	}
	if !strings.EqualFold(parts[0], "utf-8") {
		return ""
	}
	dec, err := url.PathUnescape(parts[2])
	if err != nil || !utf8.ValidString(dec) {
		return ""
	}
	return dec
}

// sanitize reduces name to a safe single file name, or "" if nothing
// usable remains.
func sanitize(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.TrimRight(name, ". ")
	if name == "" {
		return ""
	}
	return name
}

// Save writes body to a new file called name in dir, creating dir if
// needed. An existing file is never overwritten: "name (1).ext",
// "name (2).ext" and so on are tried instead. It returns the saved
// path and the byte count. A body larger than MaxBytes fails and
// leaves no partial file.
func Save(dir, name string, body io.Reader) (string, int64, error) {
	return saveWithLimit(dir, name, body, MaxBytes)
}

func saveWithLimit(dir, name string, body io.Reader, limit int64) (string, int64, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	name = sanitize(name)
	if name == "" {
		name = fallbackName
	}
	f, p, err := createUnique(dir, name)
	if err != nil {
		return "", 0, err
	}
	n, err := io.Copy(f, io.LimitReader(body, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("download exceeds %d bytes", limit)
	}
	if err != nil {
		os.Remove(p)
		return "", 0, err
	}
	return p, n, nil
}

// createUnique creates dir/name exclusively, adding " (N)" before the
// extension until the name is free.
func createUnique(dir, name string) (*os.File, string, error) {
	ext := ""
	stem := name
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		stem, ext = name[:i], name[i:]
	}
	for i := 0; ; i++ {
		cand := name
		if i > 0 {
			cand = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		p := filepath.Join(dir, cand)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return f, p, nil
		}
		if !os.IsExist(err) || i > 9999 {
			return nil, "", err
		}
	}
}
