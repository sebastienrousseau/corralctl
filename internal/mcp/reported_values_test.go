// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// What corral_doctor counts and lists, repository by repository.
func TestDoctorTallyCountsWhatItSees(t *testing.T) {
	stubSeam(t, &doctorHasLocalChanges, func(_ context.Context, path string) (bool, string) { return path == "/w/a", "" })
	stubSeam(t, &doctorHasUnpublishedWork, func(_ context.Context, path string) (bool, string) { return path == "/w/b", "" })
	stubSeam(t, &doctorListWorktrees, func(_ context.Context, path string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{{Path: path}, {Path: path + "-bare", Bare: true}, {Path: path + "-wt"}}, nil
	})
	tally := doctorTally{byVis: map[string]int{}, byLang: map[string]int{}}
	for _, r := range []RepoEntry{
		{Name: "a", Path: "/w/a", Visibility: "Public", Language: "Go"},
		{Name: "b", Path: "/w/b", Visibility: "Public"},
		{Name: "c", Path: "/w/c", Language: "Go"},
	} {
		tally.add(context.Background(), r)
	}
	if !maps.Equal(tally.byVis, map[string]int{"Public": 2}) || !maps.Equal(tally.byLang, map[string]int{"Go": 2}) {
		t.Errorf("counts: %v, %v", tally.byVis, tally.byLang)
	}
	if !slices.Equal(tally.dirty, []string{"a"}) || !slices.Equal(tally.unpushed, []string{"b"}) {
		t.Errorf("dirty %v, unpushed %v", tally.dirty, tally.unpushed)
	}
	if want := []string{"a:/w/a-wt", "b:/w/b-wt", "c:/w/c-wt"}; !slices.Equal(tally.worktrees, want) {
		t.Errorf("worktrees %v, want %v", tally.worktrees, want)
	}
}

// Exported symbols first, then by repository, file and line.
func TestSymbolHitOrder(t *testing.T) {
	inOrder := []SymbolHit{
		{Exported: true, Repo: "a", File: "x", Line: 1},
		{Exported: true, Repo: "a", File: "x", Line: 2},
		{Exported: true, Repo: "a", File: "y", Line: 1},
		{Exported: true, Repo: "b", File: "a", Line: 1},
		{Repo: "a", File: "a", Line: 1},
	}
	for i, a := range inOrder {
		for j, b := range inOrder {
			if got := lessSymbolHit(a, b); got != (i < j) {
				t.Errorf("lessSymbolHit(%+v, %+v) = %t", a, b, got)
			}
		}
	}
}

func TestDescribeRepoNamesWhatIsKnown(t *testing.T) {
	for want, r := range map[string]RepoEntry{
		"x":           {RelPath: "x"},
		"x [public/]": {RelPath: "x", Visibility: "Public"},
		"x [/Go]":     {RelPath: "x", Language: "Go"},
	} {
		if got := describeRepo(r); got != want {
			t.Errorf("describeRepo = %q, want %q", got, want)
		}
	}
}

func TestIsHexChar(t *testing.T) {
	for c := range 256 {
		want := slices.Contains([]byte("0123456789abcdefABCDEF"), byte(c))
		if got := isHexChar(byte(c)); got != want {
			t.Errorf("isHexChar(%#x) = %t", c, got)
		}
	}
}
