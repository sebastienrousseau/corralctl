// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package search

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Limits.lean: an offset table that passes cannot make a
// lookup read out of bounds.
func TestCheckOffsetsMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "offsets", 4) {
		var offs []uint32
		for _, s := range r.List(0) {
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			offs = append(offs, uint32(n))
		}
		if err := checkOffsets(offs, r.Int(1), r.Int(2)); (err == nil) != r.Bool(3) {
			t.Errorf("%q: %v", r.Cols, err)
		}
	}
}

func TestTrimHitTextMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "cut", 3) {
		s := r.Text(0)
		// Filled up so that the limit falls where the row cuts.
		fill := strings.Repeat("x", maxHitTextBytes-r.Int(1))
		if got := trimHitText(fill + s); got != fill+s[:r.Int(2)]+"…" {
			t.Errorf("%q: %q", r.Cols, got[len(fill):])
		}
	}
}
