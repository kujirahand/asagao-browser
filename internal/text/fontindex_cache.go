package text

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A disk cache for the font family index (Issue #627, item 4).
// Building the index parses every font file in the font directories
// (about 2.5s on a machine with ~3700 font files), while the result is
// only a family name -> file reference table; the faces themselves are
// still loaded lazily by FontSet.load. The cache therefore stores that
// table as JSON under the user cache directory, keyed by a fingerprint
// of the directory list and every font file's path, size and mtime:
// adding or removing a font file, and any replacement that changes its
// size or mtime (as normal installs and updates do), changes the
// fingerprint and the index is rebuilt. A replacement that preserves
// both size and mtime is not detected; that is the accepted limit of a
// metadata fingerprint, shared with other font caches. Every failure
// (no cache directory, corrupt file, fingerprint mismatch) is a
// silent miss and falls back to the full scan, and saving is
// best-effort.
//
// Version 2 stores each family's candidate faces (see family.cands)
// alongside the chosen slots, so an index served from the cache is
// identical to a fresh scan, including the fallback that drops a face
// that turns out not to load (Issue #635). Version 1 files, which lack
// the candidates, are treated as a miss and rebuilt.

// Bump this version whenever the rules that decide what scanFaces
// accepts or how a face is named change: the fingerprint covers only
// file metadata, so a cached index built by older scanning rules would
// otherwise keep being served.
const fontIndexCacheVersion = 2

type fontIndexDisk struct {
	Version     int                            `json:"version"`
	Fingerprint string                         `json:"fingerprint"`
	Families    map[string]fontIndexDiskFamily `json:"families"`
}

type fontIndexDiskFamily struct {
	Regular    fontIndexDiskRef    `json:"regular"`
	Bold       fontIndexDiskRef    `json:"bold"`
	Italic     fontIndexDiskRef    `json:"italic"`
	BoldItalic fontIndexDiskRef    `json:"boldItalic"`
	Cands      []fontIndexDiskCand `json:"cands"`
}

// fontIndexDiskCand is one candidate face of a family, as scanFaces
// reported it (see faceInfo).
type fontIndexDiskCand struct {
	Path      string `json:"path"`
	Idx       int    `json:"idx"`
	Family    string `json:"family"`
	Subfamily string `json:"subfamily"`
	Bold      bool   `json:"bold"`
}

type fontIndexDiskRef struct {
	Path string `json:"path"`
	Idx  int    `json:"idx"`
}

// fontIndexCacheEnabled gates the cache; tests turn it off to produce
// a direct-scan reference to compare cached runs against.
var fontIndexCacheEnabled = true

// fontIndexCachePathOverride replaces the cache file path in tests.
var fontIndexCachePathOverride = ""

func fontIndexCachePath() (string, bool) {
	if fontIndexCachePathOverride != "" {
		return fontIndexCachePathOverride, true
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, "asagao-browser", "fonts", "font-index.json"), true
}

func scanFontFiles(dirs []string) (files []string, fingerprint string) {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "font-index-cache-v%d\x00", fontIndexCacheVersion)

	seen := map[string]bool{}
	seenDirs := map[string]bool{}
	for _, dir := range dirs {
		if seenDirs[dir] {
			continue // a repeated directory contributes nothing new
		}
		seenDirs[dir] = true
		_, _ = fmt.Fprintf(h, "dir\x00%s\x00", dir)
		for _, path := range listFontFiles(dir) {
			if abs, err := filepath.Abs(path); err == nil {
				path = abs
			}
			if seen[path] {
				continue
			}
			seen[path] = true
			files = append(files, path)

			info, err := os.Stat(path)
			if err != nil {
				_, _ = fmt.Fprintf(h, "file\x00%s\x00stat-error\x00", path)
				continue
			}
			_, _ = fmt.Fprintf(h, "file\x00%s\x00%d\x00%d\x00", path, info.Size(), info.ModTime().UnixNano())
		}
	}
	return files, hex.EncodeToString(h.Sum(nil))
}

// loadFontIndexCache reads the saved index. files is the file list the
// fingerprint was computed over: a reference to a file outside it, or
// with a negative face index, cannot come from a real scan, so the
// entry is treated as corrupt and reported as a miss.
func loadFontIndexCache(fingerprint string, files []string) (map[string]*family, bool) {
	path, ok := fontIndexCachePath()
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}

	var disk fontIndexDisk
	if err := json.Unmarshal(data, &disk); err != nil ||
		disk.Version != fontIndexCacheVersion ||
		disk.Fingerprint != fingerprint {
		return nil, false
	}

	known := make(map[string]bool, len(files))
	for _, p := range files {
		known[p] = true
	}
	validRef := func(r fontIndexDiskRef) bool {
		return r.Idx >= 0 && (r.Path == "" || known[r.Path])
	}
	for name, fam := range disk.Families {
		if !validRef(fam.Regular) || !validRef(fam.Bold) ||
			!validRef(fam.Italic) || !validRef(fam.BoldItalic) {
			return nil, false
		}
		candRefs := make(map[fontIndexDiskRef]bool, len(fam.Cands))
		for _, c := range fam.Cands {
			if !validRef(fontIndexDiskRef{Path: c.Path, Idx: c.Idx}) ||
				c.Family == "" || strings.ToLower(c.Family) != name {
				return nil, false
			}
			candRefs[fontIndexDiskRef{Path: c.Path, Idx: c.Idx}] = true
		}
		// The chosen slots come from the candidates; a slot that names
		// no candidate cannot come from a real scan.
		for _, r := range []fontIndexDiskRef{fam.Regular, fam.Bold, fam.Italic, fam.BoldItalic} {
			if r.Path != "" && len(candRefs) > 0 && !candRefs[r] {
				return nil, false
			}
		}
	}

	index := make(map[string]*family, len(disk.Families))
	for name, diskFamily := range disk.Families {
		fam := &family{
			regular:    faceRef{path: diskFamily.Regular.Path, idx: diskFamily.Regular.Idx},
			bold:       faceRef{path: diskFamily.Bold.Path, idx: diskFamily.Bold.Idx},
			italic:     faceRef{path: diskFamily.Italic.Path, idx: diskFamily.Italic.Idx},
			boldItalic: faceRef{path: diskFamily.BoldItalic.Path, idx: diskFamily.BoldItalic.Idx},
		}
		for _, c := range diskFamily.Cands {
			fam.cands = append(fam.cands, faceInfo{
				path: c.Path, index: c.Idx, family: c.Family,
				subfamily: c.Subfamily, bold: c.Bold,
			})
		}
		index[name] = fam
	}
	return index, true
}

func saveFontIndexCache(fingerprint string, index map[string]*family) {
	path, ok := fontIndexCachePath()
	if !ok {
		return
	}

	disk := fontIndexDisk{
		Version:     fontIndexCacheVersion,
		Fingerprint: fingerprint,
		Families:    make(map[string]fontIndexDiskFamily, len(index)),
	}
	for name, fam := range index {
		diskFamily := fontIndexDiskFamily{
			Regular:    fontIndexDiskRef{Path: fam.regular.path, Idx: fam.regular.idx},
			Bold:       fontIndexDiskRef{Path: fam.bold.path, Idx: fam.bold.idx},
			Italic:     fontIndexDiskRef{Path: fam.italic.path, Idx: fam.italic.idx},
			BoldItalic: fontIndexDiskRef{Path: fam.boldItalic.path, Idx: fam.boldItalic.idx},
		}
		for _, c := range fam.cands {
			diskFamily.Cands = append(diskFamily.Cands, fontIndexDiskCand{
				Path: c.path, Idx: c.index, Family: c.family,
				Subfamily: c.subfamily, Bold: c.bold,
			})
		}
		disk.Families[name] = diskFamily
	}

	data, err := json.Marshal(disk)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".font-index-*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	saved := false
	defer func() {
		if !saved {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return
	}
	if err := tmp.Close(); err != nil {
		return
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return
	}
	saved = true
}
