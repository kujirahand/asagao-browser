package raster

import (
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"io"
	"math"
)

const (
	pngSignature = "\x89PNG\r\n\x1a\n"
	// pngChunkSize is the IDAT chunk payload size.
	pngChunkSize = 32 * 1024
	pngBPP       = 4
)

// PNGStreamEncoder writes an 8-bit NRGBA PNG one band of rows at a time,
// so the whole image never has to be in memory. Only the previous raw
// row and a small compression buffer are held.
type PNGStreamEncoder struct {
	w             io.Writer
	width, height int
	rows          int
	zw            *zlib.Writer
	idat          idatWriter
	prev, cur     []byte
	filtered      [5][]byte // per-filter output; element 0 of each is the type byte
	lastFilter    int        // winning filter of the previous row, tried first
	err           error
	closed        bool
}

// NewPNGStreamEncoder writes the PNG signature and IHDR and returns an
// encoder for an image of the given size.
func NewPNGStreamEncoder(w io.Writer, width, height int) (*PNGStreamEncoder, error) {
	// PNG dimensions are uint32 in IHDR with the top bit reserved, and
	// one row occupies width*pngBPP bytes of int-addressable memory.
	if width < 1 || height < 1 || width > 1<<31-1 || height > 1<<31-1 ||
		int64(width)*pngBPP > int64(math.MaxInt) {
		return nil, fmt.Errorf("raster: invalid PNG size %dx%d", width, height)
	}
	if err := writeFull(w, []byte(pngSignature)); err != nil {
		return nil, err
	}
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(height))
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // color type: NRGBA
	if err := writePNGChunk(w, "IHDR", ihdr[:]); err != nil {
		return nil, err
	}
	e := &PNGStreamEncoder{w: w, width: width, height: height}
	e.idat = idatWriter{w: w, buf: make([]byte, 0, pngChunkSize)}
	e.zw = zlib.NewWriter(&e.idat)
	n := width * pngBPP
	e.prev = make([]byte, n)
	e.cur = make([]byte, n)
	for i := range e.filtered {
		e.filtered[i] = make([]byte, n+1)
		e.filtered[i][0] = byte(i)
	}
	return e, nil
}

// WriteBand appends the rows of img, which must be as wide as the image.
func (e *PNGStreamEncoder) WriteBand(img *image.NRGBA) error {
	if e.err != nil {
		return e.err
	}
	if e.closed {
		return errors.New("raster: PNG encoder is closed")
	}
	b := img.Bounds()
	if b.Dx() != e.width {
		return e.fail(fmt.Errorf("raster: band width %d does not match PNG width %d", b.Dx(), e.width))
	}
	if e.rows+b.Dy() > e.height {
		return e.fail(fmt.Errorf("raster: band exceeds PNG height %d", e.height))
	}
	n := e.width * pngBPP
	for y := b.Min.Y; y < b.Max.Y; y++ {
		off := img.PixOffset(b.Min.X, y)
		copy(e.cur, img.Pix[off:off+n])
		out := e.filterRow()
		if _, err := e.zw.Write(out); err != nil {
			return e.fail(err)
		}
		e.prev, e.cur = e.cur, e.prev
		e.rows++
	}
	return nil
}

func (e *PNGStreamEncoder) fail(err error) error {
	e.err = err
	return err
}

// filterRow filters e.cur against e.prev and returns the filtered row
// (with its type byte) whose bytes have the smallest sum of absolute
// signed values. The previous row's winner is tried first so the other
// candidates can usually be abandoned partway: a candidate is dropped
// as soon as its running sum reaches the best sum so far.
func (e *PNGStreamEncoder) filterRow() []byte {
	best := -1
	bestSum := 0
	for i := 0; i < 5; i++ {
		ft := e.lastFilter + i
		if ft >= 5 {
			ft -= 5
		}
		if best >= 0 && ft == best {
			continue
		}
		sum, complete := e.filterCandidate(ft, bestSum, best >= 0)
		if complete && (best < 0 || sum < bestSum) {
			best, bestSum = ft, sum
		}
	}
	e.lastFilter = best
	return e.filtered[best]
}

// filterCandidate writes filter ft's version of e.cur into e.filtered[ft]
// and returns its absolute signed sum. With abort set, it stops and
// reports complete=false as soon as the running sum reaches limit, in
// which case the buffer holds only a prefix and must not be used.
func (e *PNGStreamEncoder) filterCandidate(ft, limit int, abort bool) (sum int, complete bool) {
	cur, prev := e.cur, e.prev
	n := len(cur)
	out := e.filtered[ft][1:]
	add := func(v uint8) bool {
		d := int(int8(v))
		if d < 0 {
			d = -d
		}
		sum += d
		return !abort || sum < limit
	}
	switch ft {
	case 0:
		for i := 0; i < n; i++ {
			out[i] = cur[i]
			if !add(out[i]) {
				return sum, false
			}
		}
	case 1:
		for i := 0; i < n; i++ {
			var v uint8
			if i < pngBPP {
				v = cur[i]
			} else {
				v = cur[i] - cur[i-pngBPP]
			}
			out[i] = v
			if !add(v) {
				return sum, false
			}
		}
	case 2:
		for i := 0; i < n; i++ {
			out[i] = cur[i] - prev[i]
			if !add(out[i]) {
				return sum, false
			}
		}
	case 3:
		for i := 0; i < n; i++ {
			var left int
			if i >= pngBPP {
				left = int(cur[i-pngBPP])
			}
			out[i] = cur[i] - uint8((left+int(prev[i]))/2)
			if !add(out[i]) {
				return sum, false
			}
		}
	case 4:
		for i := 0; i < n; i++ {
			var a, c uint8
			if i >= pngBPP {
				a, c = cur[i-pngBPP], prev[i-pngBPP]
			}
			out[i] = cur[i] - paeth(a, prev[i], c)
			if !add(out[i]) {
				return sum, false
			}
		}
	}
	return sum, true
}

func paeth(a, b, c uint8) uint8 {
	pc := int(c)
	pa := int(b) - pc
	pb := int(a) - pc
	pc = pa + pb
	if pa < 0 {
		pa = -pa
	}
	if pb < 0 {
		pb = -pb
	}
	if pc < 0 {
		pc = -pc
	}
	if pa <= pb && pa <= pc {
		return a
	} else if pb <= pc {
		return b
	}
	return c
}

// Close checks that exactly height rows were written, finishes the
// compressed stream and writes IEND.
func (e *PNGStreamEncoder) Close() error {
	if e.closed {
		return e.err
	}
	e.closed = true
	if e.err != nil {
		return e.err
	}
	if e.rows != e.height {
		return e.fail(fmt.Errorf("raster: PNG has %d of %d rows", e.rows, e.height))
	}
	if err := e.zw.Close(); err != nil {
		return e.fail(err)
	}
	if err := e.idat.flush(); err != nil {
		return e.fail(err)
	}
	return e.fail(writePNGChunk(e.w, "IEND", nil))
}

// idatWriter buffers compressed bytes and emits them as IDAT chunks.
type idatWriter struct {
	w   io.Writer
	buf []byte
}

func (d *idatWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		k := min(pngChunkSize-len(d.buf), len(p))
		d.buf = append(d.buf, p[:k]...)
		p = p[k:]
		if len(d.buf) == pngChunkSize {
			if err := d.flush(); err != nil {
				return total - len(p) - k, err
			}
		}
	}
	return total, nil
}

func (d *idatWriter) flush() error {
	if len(d.buf) == 0 {
		return nil
	}
	err := writePNGChunk(d.w, "IDAT", d.buf)
	d.buf = d.buf[:0]
	return err
}

func writePNGChunk(w io.Writer, typ string, data []byte) error {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[:4], uint32(len(data)))
	copy(hdr[4:], typ)
	crc := crc32.NewIEEE()
	crc.Write(hdr[4:])
	crc.Write(data)
	var tail [4]byte
	binary.BigEndian.PutUint32(tail[:], crc.Sum32())
	if err := writeFull(w, hdr[:]); err != nil {
		return err
	}
	if len(data) > 0 {
		if err := writeFull(w, data); err != nil {
			return err
		}
	}
	return writeFull(w, tail[:])
}

// writeFull writes all of p, reporting a short write with a nil error
// from the writer as io.ErrShortWrite.
func writeFull(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}
