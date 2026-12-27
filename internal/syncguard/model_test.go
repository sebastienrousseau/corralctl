// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package syncguard

import (
	"context"
	"errors"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Guards.lean: a clone of something else is never taken for
// this repository.
func TestOriginMismatchMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "origin", 3) {
		var repo github.Repo
		if r.Cols[0] != "" {
			repo.CloneURL = "https://" + r.Cols[0] + ".git"
		}
		reader := Reader{RemoteOrigin: func(string) (string, error) {
			if r.Cols[1] == "" {
				return "", errors.New("no origin")
			}
			return "https://" + r.Cols[1], nil
		}}
		if reason, got := reader.OriginMismatch(repo, "dir"); got != r.Bool(2) || got != (reason != "") {
			t.Errorf("%q: OriginMismatch = %q, %t", r.Cols, reason, got)
		}
	}
}

func TestBranchRefusalMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "branch", 3) {
		reader := Reader{
			IsEmpty: func(context.Context, string) bool { return r.Bool(0) },
			CurrentBranch: func(context.Context, string) (string, error) {
				if r.Cols[1] == "" {
					return "", errors.New("detached")
				}
				return r.Cols[1], nil
			},
		}
		if reason, got := reader.BranchRefusal(context.Background(), "dir", "main"); got != r.Bool(2) || got != (reason != "") {
			t.Errorf("%q: BranchRefusal = %q, %t", r.Cols, reason, got)
		}
	}
}
