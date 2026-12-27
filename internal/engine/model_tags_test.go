// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"slices"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/States.lean: no other state hides unfinished work.
func TestOperationalTagMatchesModel(t *testing.T) {
	for i, r := range leanvec.Rows(t, "state", 11) {
		var res RepoResult
		if r.Bool(0) {
			res.Action = []string{"ERROR", "FAIL", "FAILED"}[i%3]
		}
		st := git.RepoStatus{
			HasConflict: r.Bool(1), IsDiverged: r.Bool(2), IsDirty: r.Bool(3), HasUnpushed: r.Bool(4),
			HasStash: r.Bool(5), HasWorktree: r.Bool(6), IsDormant: r.Bool(9),
		}
		repo := github.Repo{Archived: r.Bool(7)}
		// Each of the three that make a repository an experiment, in turn.
		*[]*bool{&repo.Fork, &repo.IsTemplate, &repo.IsMirror}[i%3] = r.Bool(8)
		if got := determineOperationalTag(st, repo, res); got != r.Text(10) {
			t.Errorf("%q: tag %q", r.Cols, got)
		}
	}
}

// proofs/Corralctl/States.lean: a tag the user gave a folder stays.
func TestMergeFinderTagsMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "folder-tags", 3) {
		if got := mergeFinderTags(r.List(0), r.List(1)); !slices.Equal(got, r.List(2)) {
			t.Errorf("%q: %q", r.Cols, got)
		}
	}
}
