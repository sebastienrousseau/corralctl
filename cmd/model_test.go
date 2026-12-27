// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Guards.lean: the command prunes what the MCP tool does.
func TestWorktreePruneReasonMatchesModel(t *testing.T) {
	old := worktreePruneTempOnly
	t.Cleanup(func() { worktreePruneTempOnly = old })
	for _, r := range leanvec.Rows(t, "prune", 4) {
		worktreePruneTempOnly = r.Bool(2)
		if _, got := worktreePruneReason(r.Bool(0), r.Bool(1)); got != r.Bool(3) {
			t.Errorf("%q: worktreePruneReason = %t", r.Cols, got)
		}
	}
}
