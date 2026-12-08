// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package search

import (
	"fmt"
	"sync"
)

// candidateScratch holds reusable buffers for posting list intersection and merging.
type candidateScratch struct {
	bufA []uint32
	bufB []uint32
}

var candidateScratchPool = sync.Pool{
	New: func() any {
		return &candidateScratch{
			bufA: make([]uint32, 0, 128),
			bufB: make([]uint32, 0, 128),
		}
	},
}

// Candidates returns the files that could contain a match for m, and whether
// the index was able to narrow at all.
//
// A false second return means "no opinion": the caller must search everything,
// which is what happens for a regex, for a pattern too short to yield a
// trigram, and for a truncated index.
func (ix *Index) Candidates(m *Matcher) ([]string, bool) {
	pattern, ok := ix.prefilterPattern(m)
	if !ok {
		return nil, false
	}

	scratch := candidateScratchPool.Get().(*candidateScratch)
	scratch.bufA = scratch.bufA[:0]
	scratch.bufB = scratch.bufB[:0]
	defer candidateScratchPool.Put(scratch)

	acc, useBufA, narrowed := ix.intersectTrigrams(scratch, pattern)
	if !narrowed {
		return nil, false
	}

	merged := acc
	if m.caseFolded && len(ix.foldRisk) > 0 {
		merged = mergeSorted(scratch.spare(useBufA), acc, ix.foldRisk)
	}

	out := make([]string, 0, len(merged))
	for _, id := range merged {
		out = append(out, ix.files[id])
	}
	return out, true
}

// prefilterPattern returns the literal the index can narrow m by, or false
// when the index has no opinion on m.
func (ix *Index) prefilterPattern(m *Matcher) ([]byte, bool) {
	if ix == nil || ix.incomplete || !m.CanPrefilter() {
		return nil, false
	}
	pattern := m.indexPattern()
	if len(pattern) < 3 {
		return nil, false
	}
	if m.caseFolded && !asciiFoldable(pattern) {
		return nil, false
	}
	return pattern, true
}

// intersectTrigrams intersects the posting lists of every trigram in
// pattern. It reports which scratch buffer is free next and whether any
// trigram narrowed the search at all.
func (ix *Index) intersectTrigrams(scratch *candidateScratch, pattern []byte) ([]uint32, bool, bool) {
	var acc []uint32
	first := true
	useBufA := true
	for j := 0; j+2 < len(pattern); j++ {
		list, known := ix.lookupList(key(lowerASCII(pattern[j]), lowerASCII(pattern[j+1]), lowerASCII(pattern[j+2])))
		if !known {
			return nil, useBufA, true
		}
		switch {
		case len(list) == 0:
			continue
		case first:
			acc, first = list, false
			continue
		}
		acc = scratch.intersectInto(useBufA, acc, list)
		useBufA = !useBufA
		if len(acc) == 0 {
			break
		}
	}
	return acc, useBufA, !first
}

// intersectInto intersects acc with list into bufA or bufB.
func (s *candidateScratch) intersectInto(useBufA bool, acc, list []uint32) []uint32 {
	if useBufA {
		s.bufA = intersect(s.bufA, acc, list)
		return s.bufA
	}
	s.bufB = intersect(s.bufB, acc, list)
	return s.bufB
}

// spare returns the scratch buffer the accumulator is not held in.
func (s *candidateScratch) spare(useBufA bool) []uint32 {
	if useBufA {
		return s.bufA
	}
	return s.bufB
}

// intersect appends ids present in both sorted lists into dst, resetting dst's length.
func intersect(dst, a, b []uint32) []uint32 {
	out := dst[:0]
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

// mergeSorted unions two sorted id lists into dst, resetting dst's length,
// keeping order and dropping duplicates so candidates stay in walk order.
func mergeSorted(dst, a, b []uint32) []uint32 {
	out := dst[:0]
	for len(a) > 0 && len(b) > 0 {
		x, y := a[0], b[0]
		if x <= y {
			a = a[1:]
		}
		if y <= x {
			b = b[1:]
		}
		out = append(out, min(x, y))
	}
	out = append(out, a...)
	return append(out, b...)
}

// FilterCandidates applies the per-query filters the index cannot hold.
func FilterCandidates(paths []string, m *Matcher) []string {
	if m.IncludeTests() && m.pathGlob == "" {
		return paths
	}
	out := paths[:0:0]
	for _, rel := range paths {
		if !m.IncludeTests() && IsTestFile(rel) {
			continue
		}
		if m.pathGlob != "" && !matchGlob(m.pathGlob, rel) {
			continue
		}
		out = append(out, rel)
	}
	return out
}

// DeclineReason explains why Candidates returned no opinion, for diagnostics.
func (ix *Index) DeclineReason(m *Matcher) string {
	if ix == nil {
		return "no index"
	}
	if ix.incomplete {
		return "file list incomplete (hit the per-repository file cap)"
	}
	if !m.CanPrefilter() {
		return "not a literal"
	}
	p := m.indexPattern()
	if len(p) < 3 {
		return "pattern shorter than a trigram"
	}
	known, common, absent := 0, 0, 0
	for j := 0; j+2 < len(p); j++ {
		k := key(lowerASCII(p[j]), lowerASCII(p[j+1]), lowerASCII(p[j+2]))
		list, ok := ix.lookupList(k)
		switch {
		case !ok:
			absent++
		case len(list) == 0:
			common++
		default:
			known++
		}
	}
	return fmt.Sprintf("trigrams: %d usable, %d too-common, %d absent (files=%d)",
		known, common, absent, len(ix.files))
}
