// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package deps

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Rollout.lean: only the canary takes a gated update first,
// and every other repository waits for it.
func TestStageMatchesModel(t *testing.T) {
	split := func(s string) []string { return strings.FieldsFunc(s, func(r rune) bool { return r == ',' }) }
	numbers := func(ds []Decision) string {
		out := make([]string, 0, len(ds))
		for _, d := range ds {
			out = append(out, d.Bump.Package)
		}
		return strings.Join(out, ",")
	}
	for _, r := range leanvec.Rows(t, "rollout", 5) {
		specs := strings.Split(r.Cols[0], ";")
		folds := make([]RepoFold, 0, len(specs))
		for i, s := range specs {
			branch, merges, _ := strings.Cut(s, " ")
			f := RepoFold{Repo: string(rune('0' + i)), CreateBranch: branch == "new"}
			for _, k := range split(merges) {
				f.Merge = append(f.Merge, Decision{PR: PR{Repo: f.Repo}, Bump: Bump{Package: k, To: "2"}})
			}
			folds = append(folds, f)
		}
		fleets := make([]Fleet, 0, 2)
		for _, k := range r.List(1) {
			fleets = append(fleets, Fleet{Package: k, To: "2"})
		}

		kept, picks, waiting := []string{"", "", ""}, []string{"none", "none"}, []string{"", ""}
		first, gates := Stage(folds, fleets)
		for _, f := range first {
			kept[f.Repo[0]-'0'] = numbers(f.Merge)
		}
		canary, order := canaries(folds, fleets)
		if len(order) != len(gates) {
			t.Errorf("%q: %d canaries for %d gates", r.Cols, len(order), len(gates))
		}
		for _, g := range gates {
			k := g.Fleet.Package[0] - '0'
			picks[k] = g.Canary
			var repos []string
			for _, s := range g.Siblings {
				if numbers(s.Merge) != g.Fleet.Package {
					t.Errorf("%q: %s waits with %s", r.Cols, s.Repo, numbers(s.Merge))
				}
				repos = append(repos, s.Repo)
			}
			waiting[k] = strings.Join(repos, ",")
			members := slices.DeleteFunc(slices.Clone(folds), func(f RepoFold) bool { return !merges(f, fleetKey(g.Fleet.Package, "2")) })
			if c := canary[fleetKey(g.Fleet.Package, "2")]; c != g.Canary || pickCanary(members) != c {
				t.Errorf("%q: canary %s, gate %s", r.Cols, c, g.Canary)
			}
		}
		got := []string{strings.Join(kept, ";"), strings.Join(picks, ";"), strings.Join(waiting, ";")}
		if !slices.Equal(got, r.Cols[2:]) {
			t.Errorf("%q: got %q", r.Cols, got)
		}
	}
}

func TestReleaseTargetMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "release", 5) {
		s := RepoState{LatestTag: "nightly"} // not a release tag
		if r.Bool(0) {
			s.DefaultBranch = "main"
		}
		if r.Bool(1) {
			s.LatestTag = "v1.2.3"
		}
		if r.Bool(2) {
			s.OtherReleasePR = 7
		}
		// Merged but without a changelog entry is not a release, so the
		// field alone must not refuse.
		s.MergedReleasePR, s.MergedPrepared = 8, r.Bool(3)
		if err := (&RepoFold{}).target(s); (err == nil) != r.Bool(4) {
			t.Errorf("%q: target = %v", r.Cols, err)
		}
	}
}
