// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package workspace

import (
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Paths.lean: an owner's folder is read back as the owner.
func TestLocateMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "locate", 4) {
		want := Place{Owner: r.Cols[1], Collection: r.Cols[2], Language: r.Cols[3]}
		if got := Locate(r.Cols[0]); got != want {
			t.Errorf("Locate(%q) = %+v, model says %+v", r.Cols[0], got, want)
		}
	}
}
