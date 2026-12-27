// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Limits.lean: a cut never falls inside a character.
func TestBoundMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "cut", 3) {
		s := r.Text(0)
		if got := bound(s, r.Int(1)); got != s[:r.Int(2)]+"…" {
			t.Errorf("bound(%q, %d) = %q", s, r.Int(1), got)
		}
	}
}
