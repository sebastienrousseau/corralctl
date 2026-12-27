// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package safefs

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Paths.lean: a file an agent names cannot leave the clone.
func TestEscapesRootMatchesModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the model splits paths at slashes only")
	}
	for _, r := range leanvec.Rows(t, "paths", 3) {
		if got := escapesRoot(filepath.Clean(r.Text(0))); got != r.Bool(1) {
			t.Errorf("escapesRoot(%s) = %t", r.Cols[0], got)
		}
	}
}
