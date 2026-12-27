// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package search

import (
	"slices"
	"strconv"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Search.lean: narrowing by trigram never hides a file that
// contains the pattern.
func TestSortedSetsMatchModel(t *testing.T) {
	ids := func(items []string) []uint32 {
		out := make([]uint32, 0, len(items))
		for _, item := range items {
			n, err := strconv.ParseUint(item, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, uint32(n))
		}
		return out
	}
	for _, r := range leanvec.Rows(t, "sets", 4) {
		a, b := ids(r.List(0)), ids(r.List(1))
		if got := intersect(nil, a, b); !slices.Equal(got, ids(r.List(2))) {
			t.Errorf("intersect(%v, %v) = %v", a, b, got)
		}
		if got := mergeSorted(nil, a, b); !slices.Equal(got, ids(r.List(3))) {
			t.Errorf("mergeSorted(%v, %v) = %v", a, b, got)
		}
	}
}
