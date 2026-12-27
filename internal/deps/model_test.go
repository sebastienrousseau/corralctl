// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package deps

import (
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Updates.lean: a major move never reaches the fast tier.
func TestDecideMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "tiers", 9) {
		pr := PR{Branch: "dependabot/npm_and_yarn/x", CI: CI(r.Cols[6]), Mergeable: "clean"}
		if r.Bool(5) {
			pr.Branch = "dependabot/github_actions/x"
		}
		if r.Bool(7) {
			pr.Mergeable = "dirty"
		}
		switch {
		case !r.Bool(0):
			pr.Title = "change " + r.Cols[2]
		case r.Cols[4] != "":
			pr.Title = "Bump the " + r.Cols[4] + " group with 3 updates"
		default:
			pr.Title = "Bump pkg from " + r.Cols[2] + " to " + r.Cols[3]
		}
		overrides := map[string][]Override{
			"bad":   {{Package: "pkg", Skip: r.Cols[3]}},
			"fixed": {{Package: "pkg", Skip: r.Cols[3], Use: "9.9.9"}},
		}[r.Cols[1]]
		if d := Decide(pr, overrides); int(d.Tier) != r.Int(8) {
			t.Errorf("%q: tier %d (%s)", r.Cols, d.Tier, d.Reason)
		}
	}
}

// proofs/Corralctl/Updates.lean: every release is newer than the last.
func TestNextVersionMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "next", 2) {
		if got, err := NextVersion(r.Cols[0]); err != nil || got != r.Cols[1] {
			t.Errorf("NextVersion(%q) = %q, %v; model says %q", r.Cols[0], got, err, r.Cols[1])
		}
	}
}

// proofs/Corralctl/Updates.lean: one commit nobody accounts for stops the
// merge.
func TestMergeReadyMatchesModel(t *testing.T) {
	commits := map[rune]Commit{
		'r': {Subject: "chore(release): prepare v0.0.1"},
		'd': {Subject: "Bump a from 1 to 2", Author: "dependabot[bot]"},
		'f': {Subject: "Merge #1 into feat/v0.0.1", Parents: 2},
		'u': {Subject: "Merge branch 'main' into feat/v0.0.1", Parents: 2},
		'x': {Subject: "Merge #1 into feat/v0.0.1", Parents: 1},
	}
	for _, r := range leanvec.Rows(t, "merge", 2) {
		list := make([]Commit, 0, len(r.Cols[0]))
		for _, c := range r.Cols[0] {
			list = append(list, commits[c])
		}
		if got, reason := MergeReady(list); got != r.Bool(1) {
			t.Errorf("%q: MergeReady = %t, %s", r.Cols[0], got, reason)
		}
	}
}
