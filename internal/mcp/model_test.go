// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Paging.lean: nothing is lost or repeated between pages.
func TestPaginateMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "paging", 6) {
		entries := make([]RepoEntry, r.Int(0))
		for i := range entries {
			entries[i].Name = strconv.Itoa(i)
		}
		page, meta := paginate(entries, r.Int(1), r.Int(2))
		if len(page) != r.Int(3) || (len(page) > 0 && page[0].Name != r.Cols[4]) || meta.NextOffset != r.Int(5) {
			t.Errorf("%q: %d entries, next %d", r.Cols, len(page), meta.NextOffset)
		}
	}
}

// proofs/Corralctl/Policy.lean: nothing in a blocked directory and no
// credential file is served, and only allowed names are.
func TestFilePolicyMatchesModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the model splits paths at slashes only")
	}
	extra := map[string]struct{}{".xyz": {}}
	rows := leanvec.Rows(t, "files", 3)
	seen := make([]string, 0, len(rows))
	for _, r := range rows {
		path := r.Text(0)
		seen = append(seen, path)
		if _, got := blockedRepoFile(path); got != r.Bool(1) {
			t.Errorf("blockedRepoFile(%q) = %t", path, got)
		}
		if _, got := fileAllowed(filepath.Clean("/"+path), extra); path != "" && got != r.Bool(2) {
			t.Errorf("fileAllowed(%q) = %t", path, got)
		}
	}
	// The model has its own copy of the tables, so an entry it lacks is an
	// entry these vectors do not try.
	check := func(name string) {
		if !slices.Contains(seen, name) {
			t.Errorf("%q is not in the vectors; add it to the tables in proofs/Vectors.lean", name)
		}
	}
	for name := range blockedRepoFileNames {
		check(name)
	}
	for name := range deniedAllowedExtNames {
		check(name)
	}
	for suffix := range blockedRepoFileSuffixes {
		check("a" + suffix)
	}
	for _, dir := range credentialDirs {
		check(dir)
	}
}

// proofs/Corralctl/Policy.lean: no clone URL runs a command or names another
// scheme.
func TestValidateCloneURLMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "urls", 2) {
		if err := validateCloneURL(r.Text(0)); (err == nil) != r.Bool(1) {
			t.Errorf("validateCloneURL(%s) = %v; model allows: %s", r.Cols[0], err, r.Cols[1])
		}
	}
}

// proofs/Corralctl/Identity.lean: a Host header is accepted only when it
// names the host of an allowed origin.
func TestHostMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "hosts", 4) {
		if got := hostMatches(r.Text(0), r.Text(1), r.Cols[2]); got != r.Bool(3) {
			t.Errorf("%q: hostMatches = %t", r.Cols, got)
		}
	}
}

// proofs/Corralctl/Guards.lean: a worktree at an ordinary path is kept.
func TestPruneReasonMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "prune", 4) {
		if _, got := pruneReason(r.Bool(0), r.Bool(1), r.Bool(2)); got != r.Bool(3) {
			t.Errorf("%q: pruneReason = %t", r.Cols, got)
		}
	}
}

// deleteSteps makes the steps of a deletion go as a row of delete.tsv says.
// The check that finds something varies with the row, so that each of the
// three stands for "the checks" in turn.
type deleteSteps struct {
	row    leanvec.Row
	index  int
	checks int
}

func (d *deleteSteps) check(which int) func(context.Context, string) (bool, string) {
	return func(context.Context, string) (bool, string) {
		if which == 0 {
			d.checks++
		}
		clean := d.row.Bool(0)
		if d.checks > 1 {
			clean = d.row.Bool(5)
		}
		return !clean && d.index%3 == which, "work"
	}
}

// failWhen wraps a step so that it fails on the rows where column i is false.
func failWhen[A, B any](d *deleteSteps, i int, step func(A, B) error) func(A, B) error {
	return func(a A, b B) error {
		if !d.row.Bool(i) {
			return errors.New("step failed")
		}
		return step(a, b)
	}
}

// proofs/Corralctl/Delete.lean: nothing is deleted unless every step agreed,
// and a refusal leaves the clone where it was.
func TestDeleteMatchesModel(t *testing.T) {
	c := &stubConfirmer{}
	h, repo := confirmHarness(t, true, c)
	d := &deleteSteps{}
	stubSeam(t, &hasDirtyWorkingTree, d.check(0))
	stubSeam(t, &hasUnpushedCommits, d.check(1))
	stubSeam(t, &hasIgnoredContent, d.check(2))
	stubSeam(t, &removeStagedClone, failWhen(d, 6, removeStagedClone))
	stubSeam(t, &unstageRemoval, failWhen(d, 7, unstageRemoval))
	stage, openAudit := stageForRemoval, openAuditFile
	stubSeam(t, &stageForRemoval, func(p *pinnedClone) (string, error) {
		if !d.row.Bool(4) {
			return "", errors.New("read-only file system")
		}
		return stage(p)
	})
	stubSeam(t, &openAuditFile, func(name string, flag int, perm os.FileMode) (auditFile, error) {
		if !d.row.Bool(3) {
			return nil, errors.New("disk full")
		}
		return openAudit(name, flag, perm)
	})
	answers := map[string]confirmDecision{
		"approved": confirmApproved, "denied": confirmDenied, "asked": confirmAsk, "unavailable": confirmUnavailable,
	}
	for i, r := range leanvec.Rows(t, "delete", 9) {
		*d = deleteSteps{row: r, index: i}
		h.server.confirmDeletes, c.decision = r.Bool(1), answers[r.Cols[2]]
		if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
		h.server.invalidateScanCache()
		_, out, err := h.server.handleDeleteRepo(context.Background(), nil, queryInput{Query: "doomed"})
		if got := whereIsIt(t, repo); got != r.Cols[8] || (out.Result == "deleted") != (got == "deleted" && err == nil) {
			t.Errorf("%q: the clone is %s, result %q, error %v", r.Cols, got, out.Result, err)
		}
	}
}

// whereIsIt reports what became of the clone, and clears away a copy left
// under its temporary name.
func whereIsIt(t *testing.T, repo string) string {
	t.Helper()
	staged, err := filepath.Glob(filepath.Join(filepath.Dir(repo), stagePrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range staged {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	_, err = os.Stat(repo)
	switch {
	case err == nil:
		return "in place"
	case len(staged) > 0:
		return "aside"
	}
	return "deleted"
}
