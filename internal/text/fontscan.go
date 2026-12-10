package text

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// faceInfo is what the family index needs to know about one face of a font
// file: where it is and how it is named. It is read without loading the
// font (see scanFaces).
type faceInfo struct {
	path      string
	index     int    // face number within a collection, 0 for single-face fonts
	family    string // typographic family name (NameID 16, else 1)
	subfamily string // lower-cased subfamily name (NameID 17, else 2)
	bold      bool   // subfamily says Bold, or OS/2 fsSelection has the bold bit
}

// Limits for scanFaces, so a corrupt or hostile file cannot make it read
// or allocate much.
const (
	maxScanFaces     = 256     // members of one collection
	maxScanTables    = 1024    // entries of one table directory
	maxScanNameTable = 1 << 20 // bytes of one name table
)

// scanFaces returns the names of every face of the font file at path. It
// reads only the file header, each face's table directory, its name table
// and the start of its OS/2 table, never the outlines, so indexing all
// installed fonts costs a few kilobytes per file instead of the files
// themselves (Issue #635). The names match those newFace records for a
// face loaded from the same file (faceNames).
func scanFaces(path string) ([]faceInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("text: open font %s: %w", path, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("text: stat font %s: %w", path, err)
	}
	r := &fontReader{r: f, size: st.Size()}
	hdr, err := r.read(0, 12)
	if err != nil {
		return nil, fmt.Errorf("text: font %s: %w", path, err)
	}
	offsets := []int64{0}
	if string(hdr[:4]) == "ttcf" {
		n := int64(binary.BigEndian.Uint32(hdr[8:]))
		if n == 0 || n > maxScanFaces {
			return nil, fmt.Errorf("text: font %s: bad collection size %d", path, n)
		}
		tbl, err := r.read(12, 4*n)
		if err != nil {
			return nil, fmt.Errorf("text: font %s: %w", path, err)
		}
		offsets = make([]int64, n)
		for i := range offsets {
			offsets[i] = int64(binary.BigEndian.Uint32(tbl[4*i:]))
		}
	}
	var faces []faceInfo
	for i, off := range offsets {
		fi, err := r.face(off)
		if err != nil {
			continue
		}
		fi.path, fi.index = path, i
		faces = append(faces, fi)
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("text: font %s: no usable face", path)
	}
	return faces, nil
}

// fontReader reads byte ranges of a font file, refusing ranges past its end.
type fontReader struct {
	r    io.ReaderAt
	size int64
}

func (r *fontReader) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off+n > r.size {
		return nil, fmt.Errorf("range %d+%d is outside the file", off, n)
	}
	b := make([]byte, n)
	if _, err := r.r.ReadAt(b, off); err != nil {
		return nil, err
	}
	return b, nil
}

// face reads the names of the face whose table directory starts at off. A
// face is accepted only if it has the tables every sfnt font needs and a
// cmap subtable sfnt can read; it may still fail to load later.
func (r *fontReader) face(off int64) (faceInfo, error) {
	hdr, err := r.read(off, 12)
	if err != nil {
		return faceInfo{}, err
	}
	switch binary.BigEndian.Uint32(hdr) {
	case 0x00010000, 0x4f54544f, 0x74727565: // TrueType, "OTTO", "true"
	default:
		return faceInfo{}, fmt.Errorf("not an sfnt face")
	}
	n := int64(binary.BigEndian.Uint16(hdr[4:]))
	if n == 0 || n > maxScanTables {
		return faceInfo{}, fmt.Errorf("bad table count %d", n)
	}
	dir, err := r.read(off+12, 16*n)
	if err != nil {
		return faceInfo{}, err
	}
	type span struct{ off, len int64 }
	tables := make(map[string]span, n)
	for i := int64(0); i < n; i++ {
		rec := dir[16*i:]
		s := span{int64(binary.BigEndian.Uint32(rec[8:])), int64(binary.BigEndian.Uint32(rec[12:]))}
		if s.off+s.len > r.size {
			return faceInfo{}, fmt.Errorf("table %q is outside the file", rec[:4])
		}
		tables[string(rec[:4])] = s
	}
	// No outline table is required: a bitmap font such as Noto Color
	// Emoji (CBDT) has neither glyf nor CFF yet loads. Anything else sfnt
	// rejects is caught when the face is first loaded (loadSlot).
	for _, t := range []string{"cmap", "head", "hhea", "hmtx", "maxp", "name"} {
		if _, ok := tables[t]; !ok {
			return faceInfo{}, fmt.Errorf("no %s table", t)
		}
	}
	if c := tables["cmap"]; !r.hasSupportedCmap(c.off, c.len) {
		return faceInfo{}, fmt.Errorf("no supported cmap subtable")
	}
	nt := tables["name"]
	if nt.len > maxScanNameTable {
		return faceInfo{}, fmt.Errorf("name table too large")
	}
	name, err := r.read(nt.off, nt.len)
	if err != nil {
		return faceInfo{}, err
	}
	var fi faceInfo
	pick := func(ids ...uint16) string {
		for _, id := range ids {
			if s := nameString(name, id); s != "" {
				return s
			}
		}
		return ""
	}
	fi.family = pick(16, 1)
	fi.subfamily = strings.ToLower(pick(17, 2))
	fi.bold = strings.Contains(fi.subfamily, "bold")
	if os2, ok := tables["OS/2"]; ok && os2.len >= 64 {
		if b, err := r.read(os2.off+63, 1); err == nil {
			fi.bold = fi.bold || b[0]&0x20 != 0 // fsSelection low byte (offset 63); 0x20 is the bold bit
		}
	}
	return fi, nil
}

// hasSupportedCmap reports whether the cmap table at off has a subtable
// whose platform, encoding and format sfnt can read, as sfnt's parseCmap
// requires. Without it the face cannot be loaded, so it must not take a
// family's slot in the index.
func (r *fontReader) hasSupportedCmap(off, length int64) bool {
	if length < 4 || length > 1<<30 {
		return false
	}
	hdr, err := r.read(off, 4)
	if err != nil {
		return false
	}
	n := int64(binary.BigEndian.Uint16(hdr[2:]))
	if length < 4+8*n {
		return false
	}
	recs, err := r.read(off+4, 8*n)
	if err != nil {
		return false
	}
	for i := int64(0); i < n; i++ {
		rec := recs[8*i:]
		pid, psid := binary.BigEndian.Uint16(rec), binary.BigEndian.Uint16(rec[2:])
		width := false
		switch {
		case pid == 0 && (psid == 3 || psid == 4), // Unicode BMP / full repertoire
			pid == 1 && psid == 0,                              // Macintosh Roman
			pid == 3 && (psid == 0 || psid == 1 || psid == 10): // Windows symbol / UCS-2 / UCS-4
			width = true
		}
		if !width {
			continue
		}
		sub := int64(binary.BigEndian.Uint32(rec[4:]))
		if sub > length-4 {
			return false // sfnt rejects the whole table
		}
		b, err := r.read(off+sub, 2)
		if err != nil {
			return false
		}
		switch binary.BigEndian.Uint16(b) {
		case 0:
			if pid == 1 && psid == 0 {
				return true
			}
		case 4, 6, 12:
			return true
		}
	}
	return false
}

// nameString returns the name with the given NameID from a name table, or
// "". Like sfnt.Font.Name it takes the first record for that NameID that
// is Macintosh Roman or Windows Unicode BMP, whatever its language.
func nameString(tbl []byte, id uint16) string {
	if len(tbl) < 6 {
		return ""
	}
	count := int(binary.BigEndian.Uint16(tbl[2:]))
	strOff := int(binary.BigEndian.Uint16(tbl[4:]))
	if len(tbl) < 6+12*count {
		return ""
	}
	for i := 0; i < count; i++ {
		rec := tbl[6+12*i:]
		if binary.BigEndian.Uint16(rec[6:]) != id {
			continue
		}
		platform := binary.BigEndian.Uint32(rec) // platform ID << 16 | encoding ID
		if platform != 1<<16|0 && platform != 3<<16|1 {
			continue
		}
		l := int(binary.BigEndian.Uint16(rec[8:]))
		o := strOff + int(binary.BigEndian.Uint16(rec[10:]))
		if o+l > len(tbl) {
			return ""
		}
		b := tbl[o : o+l]
		if platform == 1<<16|0 {
			return macRoman(b)
		}
		if len(b)&1 != 0 {
			return ""
		}
		// One rune per UCS-2 code unit, as sfnt does (no surrogate pairs).
		rs := make([]rune, len(b)/2)
		for j := range rs {
			rs[j] = rune(binary.BigEndian.Uint16(b[2*j:]))
		}
		return string(rs)
	}
	return ""
}

func macRoman(b []byte) string {
	for _, c := range b {
		if c >= 0x80 {
			s, _ := charmap.Macintosh.NewDecoder().Bytes(b)
			return string(s)
		}
	}
	return string(b)
}
