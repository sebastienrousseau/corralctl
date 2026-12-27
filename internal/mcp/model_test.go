// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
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
