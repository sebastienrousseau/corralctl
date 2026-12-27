// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package forge

import (
	"testing"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Names.lean: a repository is one directory, and a push
// address has a user, a host and a path.
func TestRepoNamesMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "names", 5) {
		if err := ValidateRepoName(r.Text(0)); (err == nil) != r.Bool(1) {
			t.Errorf("ValidateRepoName(%q) = %v", r.Text(0), err)
		}
	}
	for _, r := range leanvec.Rows(t, "scp", 2) {
		if err := validateSCPPushURL(r.Text(0)); (err == nil) != r.Bool(1) {
			t.Errorf("validateSCPPushURL(%q) = %v", r.Text(0), err)
		}
	}
}

// proofs/Corralctl/States.lean: what a forge calls private is private, and a
// listing of public repositories holds no other.
func TestListingMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "private", 3) {
		if got := NormalizeVisibility(r.Bool(0), r.Text(1)); (got == "Private") != r.Bool(2) || (got == "Public") == r.Bool(2) {
			t.Errorf("%q: NormalizeVisibility = %s", r.Cols, got)
		}
	}
	for _, r := range leanvec.Rows(t, "keep", 7) {
		repo := Repo{Fork: r.Bool(0), Archived: r.Bool(1), Visibility: NormalizeVisibility(r.Bool(2), "")}
		opts := Options{IncludeForks: r.Bool(3), IncludeArchived: r.Bool(4), Visibility: r.Cols[5]}
		if got := keepRepo(repo, opts); got != r.Bool(6) {
			t.Errorf("%q: keepRepo = %t", r.Cols, got)
		}
	}
}

// proofs/Corralctl/Limits.lean: a retry waits between one second and eight.
func TestBackoffMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "backoff", 2) {
		if got := backoff(r.Int(0)); got != time.Duration(r.Int(1))*time.Second {
			t.Errorf("backoff(%d) = %v", r.Int(0), got)
		}
	}
}
