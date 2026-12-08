// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package search

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"unsafe"
)

// The index on disk.
//
// Held in memory, a complete trigram index over this workspace is several
// hundred megabytes — measured, 181MB for 233 repositories once common
// trigrams were dropped, and the dropping is what limits how well it narrows.
// That is the wrong shape for a background server: the data is read-only,
// rebuilt from the workspace whenever it is lost, and touched in small pieces
// by any one query. It is exactly what a file the kernel can page should hold.
//
// So the index is written once and mapped. Resident memory becomes whatever
// the queries actually touch, and the kernel reclaims the rest under pressure
// without the process noticing. That is the difference between an index whose
// size is a budget to police and one whose size is a file.
//
// # Layout
//
// Fixed-width, little-endian, and laid out so the mapped bytes ARE the index:
// the posting lists and trigram table are read in place, with no decode step
// and no second copy. A decode would put the whole index back in the heap and
// undo the point of mapping it.
//
//	magic     8   "corralix"
//	version   4   formatVersion
//	files     4   number of files
//	trigrams  4   number of distinct trigrams
//	postings  4   number of posting entries
//	foldRisk  4   number of fold-risk file ids
//	flags     4   bit 0: a bound was hit (answers are partial)
//	              bit 1: the file list is incomplete (narrowing unsafe)
//	fpFiles   8   fingerprint: file count at build time
//	fpBytes   8   fingerprint: total bytes
//	fpModNano 8   fingerprint: newest modification time
//	pathLen   4   bytes of the path block
//	common    4   commonTrigramFraction x 10000 at build time
//	trigrams  4 × trigrams
//	offs      4 × (trigrams+1)
//	posts     4 × postings
//	foldRisk  4 × foldRisk
//	paths     NUL-separated, pathLen bytes
//
// Alignment matters: the uint32 arrays are read as uint32 slices over the
// mapped bytes, which requires their offsets to be multiples of four. The
// header is sized to guarantee that.

const (
	indexMagic = "corralix"
	// formatVersion is bumped whenever the layout or its meaning changes. A file written by
	// a different version is discarded and rebuilt rather than misread —
	// there is no migration, because the index is derived data and rebuilding
	// costs less than being wrong about what the bytes mean.
	formatVersion = 3
	headerSize    = 8 + 4*6 + 8*3 + 4 + 4
)

var errWrongFormat = errors.New("search: index file is not a usable corral index")

// Filesystem seams.
//
// Writing an index is a sequence of operations that can each fail for reasons
// a test cannot arrange on a real disk — a full device, a revoked permission
// mid-write, a rename across a boundary. The failure paths matter more than
// most: a half-written index that still maps is the one outcome this format
// is built to prevent, so they are exercised rather than assumed.
var (
	osMkdirAll   = os.MkdirAll
	osCreateTemp = os.CreateTemp
	osRename     = os.Rename
	osOpen       = os.Open
	osLstat      = os.Lstat
	mapFileFn    = mapFile
	// closeFile is seamed because a Close that fails after a successful write
	// is the case that decides whether a truncated file gets renamed into
	// place, and no portable filesystem arrangement produces it on demand.
	closeFile = (*os.File).Close
)

// maxIndexDimension is the largest count the format can hold. A variable so a
// test can lower it: an index with four billion entries cannot be allocated to
// prove the guard works.
var maxIndexDimension int64 = math.MaxUint32

// DiskFingerprint identifies the state of a repository an index was built from.
//
// The same three facts the symbol cache uses, and for the same reason: a walk
// can compute them without reading a byte of content, so validating an index
// costs a walk rather than a rebuild.
type DiskFingerprint struct {
	Files       int64
	Bytes       int64
	ModUnixNano int64
}

// WriteIndex serialises an index to path, atomically.
//
// Written to a temporary file and renamed, so a reader either sees the whole
// index or the previous one. A half-written index that mapped cleanly and
// described the wrong files would be the worst outcome available: a search
// that silently looks in the wrong places.
func WriteIndex(path string, ix *Index, fp DiskFingerprint) error {
	if ix == nil {
		return errors.New("search: no index to write")
	}
	if err := osMkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	buf, err := encodeIndex(ix, fp)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, buf)
}

// encodeIndex lays ix and fp out in the on-disk format.
func encodeIndex(ix *Index, fp DiskFingerprint) ([]byte, error) {
	// Every count below is written as a uint32 and every fingerprint field as
	// a uint64, so refuse anything that would not survive the round trip.
	// These limits cannot be reached by a real repository — four billion files
	// or postings — but an index that silently wrapped would describe the
	// wrong files, which is the failure this format exists to make impossible.
	if err := fitsUint32(len(ix.files), len(ix.trigrams), len(ix.posts), len(ix.foldRisk)); err != nil {
		return nil, err
	}
	if fp.Files < 0 || fp.Bytes < 0 || fp.ModUnixNano < 0 {
		return nil, fmt.Errorf("search: negative fingerprint field: %+v", fp)
	}

	pathBlock := joinPaths(ix.files)
	buf := make([]byte, headerSize, headerSize+
		4*(len(ix.trigrams)+len(ix.offs)+len(ix.posts)+len(ix.foldRisk))+len(pathBlock))

	if err := fitsUint32(len(pathBlock)); err != nil {
		return nil, err
	}
	putHeader(buf, ix, fp, len(pathBlock))

	buf = appendUint32s(buf, ix.trigrams)
	buf = appendUint32s(buf, ix.offs)
	buf = appendUint32s(buf, ix.posts)
	buf = appendUint32s(buf, ix.foldRisk)
	return append(buf, pathBlock...), nil
}

// joinPaths is the path block: every path followed by a NUL.
func joinPaths(files []string) []byte {
	pathBlock := make([]byte, 0, len(files)*24)
	for _, f := range files {
		pathBlock = append(pathBlock, f...)
		pathBlock = append(pathBlock, 0)
	}
	return pathBlock
}

// putHeader writes the fixed-size header into buf[:headerSize]. The caller
// has already checked every count with fitsUint32 and every fingerprint
// field for sign.
func putHeader(buf []byte, ix *Index, fp DiskFingerprint, pathLen int) {
	copy(buf[0:], indexMagic)
	le := binary.LittleEndian
	// Each conversion is guarded by the caller's fitsUint32 calls; the
	// suppressions are per-line because that is the only form the linter
	// honours, not because each was judged separately.
	le.PutUint32(buf[8:], formatVersion)
	le.PutUint32(buf[12:], uint32(len(ix.files)))    //nolint:gosec // bounds-checked by the caller
	le.PutUint32(buf[16:], uint32(len(ix.trigrams))) //nolint:gosec // bounds-checked by the caller
	le.PutUint32(buf[20:], uint32(len(ix.posts)))    //nolint:gosec // bounds-checked by the caller
	le.PutUint32(buf[24:], uint32(len(ix.foldRisk))) //nolint:gosec // bounds-checked by the caller
	le.PutUint32(buf[28:], indexFlags(ix))
	le.PutUint64(buf[32:], uint64(fp.Files))       //nolint:gosec // non-negative, checked by the caller
	le.PutUint64(buf[40:], uint64(fp.Bytes))       //nolint:gosec // non-negative, checked by the caller
	le.PutUint64(buf[48:], uint64(fp.ModUnixNano)) //nolint:gosec // non-negative, checked by the caller
	le.PutUint32(buf[56:], uint32(pathLen))        //nolint:gosec // bounds-checked by the caller
	// The pruning threshold is part of what the file MEANS, not just how it
	// was made: an index built at 0.05 keeps a quarter of the postings one
	// built at 0.5 does, and answers the same query by reading four times as
	// many files. Without this, changing the setting leaves every existing
	// index in place and silently ignored — which is exactly what happened,
	// and cost a profiling run that measured the old shape.
	le.PutUint32(buf[60:], uint32(commonTrigramFraction*10000)) //nolint:gosec // a fraction in (0,1]
}

// indexFlags is the header's flags word for ix.
func indexFlags(ix *Index) uint32 {
	var flags uint32
	if ix.truncated {
		flags |= 1
	}
	if ix.incomplete {
		flags |= 2
	}
	return flags
}

// writeFileAtomic writes buf to a temporary file beside path and renames it
// into place, removing the temporary file if any step fails.
func writeFileAtomic(path string, buf []byte) (err error) {
	tmp, err := osCreateTemp(filepath.Dir(path), ".idx-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(buf); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = closeFile(tmp); err != nil {
		return err
	}
	return osRename(tmpName, path)
}

func appendUint32s(dst []byte, v []uint32) []byte {
	var scratch [4]byte
	for _, x := range v {
		binary.LittleEndian.PutUint32(scratch[:], x)
		dst = append(dst, scratch[:]...)
	}
	return dst
}

// MappedIndex is an index backed by a mapped file.
//
// Close releases the mapping. Using the Index after Close is a use-after-free:
// its slices point into the mapped region, which is the whole point and the
// whole hazard. The cache that owns these keeps them alive for as long as any
// query can reach them.
type MappedIndex struct {
	*Index
	data []byte
	file *os.File
}

// Close unmaps the file.
func (m *MappedIndex) Close() error {
	if m == nil {
		return nil
	}
	err := unmapFile(m.data)
	m.data = nil
	if m.file != nil {
		if cerr := m.file.Close(); err == nil {
			err = cerr
		}
		m.file = nil
	}
	return err
}

// OpenIndex maps an index file and checks it describes the given fingerprint.
//
// A mismatch is reported as an error rather than served: an index built from a
// different state of the repository would send a search to the wrong files,
// and the caller's fallback — rebuild, or search exhaustively — is always
// correct where this would not be.
func OpenIndex(path string, want DiskFingerprint) (mi *MappedIndex, err error) {
	f, err := osOpen(path) // #nosec G304 -- path is derived from the cache dir and a repository hash
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
		}
	}()

	data, err := mapFileFn(f)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = unmapFile(data)
		}
	}()

	ix, err := decodeIndex(data, want)
	if err != nil {
		return nil, err
	}
	return &MappedIndex{Index: ix, data: data, file: f}, nil
}

// indexHeader is the decoded fixed-size header of an index file.
type indexHeader struct {
	nFiles, nTri, nPosts, nFold, pathLen int
	flags                                uint32
	builtCommon                          uint32
	fp                                   DiskFingerprint
}

// parseHeader decodes and range-checks the header of data.
func parseHeader(data []byte) (indexHeader, error) {
	if len(data) < headerSize || string(data[:8]) != indexMagic {
		return indexHeader{}, errWrongFormat
	}
	le := binary.LittleEndian
	if le.Uint32(data[8:]) != formatVersion {
		return indexHeader{}, fmt.Errorf("%w: version %d", errWrongFormat, le.Uint32(data[8:]))
	}
	// The writer refuses negative fingerprint fields, so anything above the
	// signed range came from a corrupt or foreign file rather than from us.
	fpFiles, fpBytes, fpMod := le.Uint64(data[32:]), le.Uint64(data[40:]), le.Uint64(data[48:])
	if fpFiles > math.MaxInt64 || fpBytes > math.MaxInt64 || fpMod > math.MaxInt64 {
		return indexHeader{}, fmt.Errorf("%w: fingerprint out of range", errWrongFormat)
	}
	return indexHeader{
		nFiles:      int(le.Uint32(data[12:])),
		nTri:        int(le.Uint32(data[16:])),
		nPosts:      int(le.Uint32(data[20:])),
		nFold:       int(le.Uint32(data[24:])),
		flags:       le.Uint32(data[28:]),
		fp:          DiskFingerprint{Files: int64(fpFiles), Bytes: int64(fpBytes), ModUnixNano: int64(fpMod)},
		pathLen:     int(le.Uint32(data[56:])),
		builtCommon: le.Uint32(data[60:]),
	}, nil
}

// decodeIndex builds an Index over the mapped bytes of an index file,
// checking that it describes want and that every offset lies inside data.
func decodeIndex(data []byte, want DiskFingerprint) (*Index, error) {
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if h.builtCommon != uint32(commonTrigramFraction*10000) {
		return nil, fmt.Errorf("search: index was built with a different pruning threshold")
	}
	if h.fp != want {
		return nil, fmt.Errorf("search: index is stale")
	}

	// Every offset is checked against the file's actual length before any
	// slice is built over it. A truncated or corrupt file must fail here, not
	// by reading past the mapping.
	need := headerSize + 4*(h.nTri+(h.nTri+1)+h.nPosts+h.nFold) + h.pathLen
	if need != len(data) {
		return nil, fmt.Errorf("%w: says %d bytes, file is %d", errWrongFormat, need, len(data))
	}

	off := headerSize
	trigrams, off := uint32sAt(data, off, h.nTri)
	offs, off := uint32sAt(data, off, h.nTri+1)
	posts, off := uint32sAt(data, off, h.nPosts)
	foldRisk, off := uint32sAt(data, off, h.nFold)

	files, err := splitPaths(data[off:off+h.pathLen], h.nFiles)
	if err != nil {
		return nil, err
	}
	if err := checkOffsets(offs, h.nTri, h.nPosts); err != nil {
		return nil, err
	}

	ix := &Index{
		files:      files,
		trigrams:   trigrams,
		offs:       offs,
		posts:      posts,
		foldRisk:   foldRisk,
		truncated:  h.flags&1 != 0,
		incomplete: h.flags&2 != 0,
	}
	// The mapped arrays are not on the heap, so they do not count toward the
	// in-memory budget. What the process holds is the path list.
	ix.bytes = 0
	for _, p := range files {
		ix.bytes += len(p) + 16
	}
	return ix, nil
}

// splitPaths splits the NUL-terminated path block, which must hold exactly
// nFiles paths. nFiles comes from the file, so it only sizes the slice up
// to what the block can hold: every path ends in a NUL, so a block of n
// bytes holds at most n paths, and a corrupt count fails the length check
// below instead of reserving gigabytes first.
func splitPaths(block []byte, nFiles int) ([]string, error) {
	files := make([]string, 0, min(nFiles, len(block)))
	start := 0
	for i, b := range block {
		if b == 0 {
			files = append(files, string(block[start:i]))
			start = i + 1
		}
	}
	if len(files) != nFiles {
		return nil, fmt.Errorf("%w: %d paths, header says %d", errWrongFormat, len(files), nFiles)
	}
	return files, nil
}

// checkOffsets verifies the offset table: offs must be non-decreasing and
// end at nPosts, or a lookup could slice outside the postings array.
func checkOffsets(offs []uint32, nTri, nPosts int) error {
	if len(offs) != nTri+1 || (nTri > 0 && int(offs[nTri]) != nPosts) {
		return fmt.Errorf("%w: offset table does not close", errWrongFormat)
	}
	for i := 1; i < len(offs); i++ {
		if offs[i] < offs[i-1] || int(offs[i]) > nPosts {
			return fmt.Errorf("%w: offset table is not ordered", errWrongFormat)
		}
	}
	return nil
}

// uint32sAt builds a uint32 slice over the mapped bytes, without copying.
//
// Safe because the caller has already checked that the whole region lies
// inside the mapping, and because the header is sized so every array starts on
// a four-byte boundary.
func uint32sAt(data []byte, off, n int) ([]uint32, int) {
	if n == 0 {
		return nil, off
	}
	//nolint:gosec // bounds are validated by the caller against len(data)
	s := unsafe.Slice((*uint32)(unsafe.Pointer(&data[off])), n)
	return s, off + 4*n
}

// fitsUint32 reports an error if any count cannot be written as a uint32.
func fitsUint32(ns ...int) error {
	for _, n := range ns {
		if n < 0 || int64(n) > maxIndexDimension {
			return fmt.Errorf("search: index dimension %d does not fit the on-disk format", n)
		}
	}
	return nil
}
