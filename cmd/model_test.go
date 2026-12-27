// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"errors"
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

// proofs/Corralctl/Rollout.lean: a worktree is pruned or says why not.
func TestSettleMissingMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "settle", 5) {
		var pruneErr error
		if r.Bool(0) {
			pruneErr = errors.New("git refused")
		}
		entries := []WorktreePruneEntry{{Pruned: r.Bool(1)}}
		if r.Bool(2) {
			entries[0].Error = "earlier"
		}
		settleMissing(entries, pruneErr)
		if e := entries[0]; e.Pruned != r.Bool(3) || (e.Error != "") != r.Bool(4) {
			t.Errorf("%q: %+v", r.Cols, e)
		}
	}
}
