// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const lowerOwnerLayout = "{{.Owner}}/{{.Visibility}}/{{.Language}}/{{.Name}}"

// gitIn runs real git, since the links under test are git's own files.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false",
		"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...) // #nosec G204 -- fixed test arguments
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// realClone makes a repository with one commit at base/rel.
func realClone(t *testing.T, base, rel, origin string) string {
	t.Helper()
	dir := filepath.Join(base, rel)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "remote", "add", "origin", origin)
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	return dir
}

// linkedAt reports whether the worktree at base/rel and its clone at
// base/clone each name the other's place.
func linkedAt(t *testing.T, base, rel, clone string) {
	t.Helper()
	wt := filepath.Join(base, rel)
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("no worktree at %s: %v", rel, err)
		return
	}
	gitIn(t, wt, "status")
	resolved, err := filepath.EvalSymlinks(wt)
	if err != nil {
		t.Fatal(err)
	}
	if list := gitIn(t, filepath.Join(base, clone), "worktree", "list"); !strings.Contains(list, filepath.ToSlash(resolved)+" ") {
		t.Errorf("%s does not list %s:\n%s", clone, rel, list)
	}
}

func moveOf(t *testing.T, moves []LayoutMove, from string) LayoutMove {
	t.Helper()
	for _, m := range moves {
		if m.From == from {
			return m
		}
	}
	t.Fatalf("no move for %s in %+v", from, moves)
	return LayoutMove{}
}

// TestMigrateLayoutMovesWorktreesBesideTheirClone covers a worktree next to
// its clone, one in a directory of worktrees, and one filed under another
// language. Left behind, they keep the old tree alive.
func TestMigrateLayoutMovesWorktreesBesideTheirClone(t *testing.T) {
	base := t.TempDir()
	repo := realClone(t, base, "public/rust/tool", "https://github.com/acme/tool.git")
	for _, rel := range []string{"public/rust/tool-fix", "public/rust/.wt/tool-old", "public/python/tool-v2"} {
		gitIn(t, repo, "worktree", "add", "-q", filepath.Join(base, rel))
	}

	if _, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false); err != nil {
		t.Fatal(err)
	}
	clone := "acme/public/rust/tool"
	for _, rel := range []string{"tool-fix", ".wt/tool-old", "tool-v2"} {
		linkedAt(t, base, "acme/public/rust/"+rel, clone)
	}
	if _, err := os.Stat(filepath.Join(base, "public")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old tree should be gone, stat: %v", err)
	}

	again, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range again {
		if m.Action != "KEEP" {
			t.Errorf("a second run should move nothing: %+v", m)
		}
	}
}

// TestMigrateLayoutFinishesWorktreesLeftBehind is the run after one that
// stopped between a clone and its worktree.
func TestMigrateLayoutFinishesWorktreesLeftBehind(t *testing.T) {
	base := t.TempDir()
	repo := realClone(t, base, "acme/public/rust/tool", "https://github.com/acme/tool.git")
	gitIn(t, repo, "worktree", "add", "-q", filepath.Join(base, "public/rust/.wt/tool-fix"))
	if _, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false); err != nil {
		t.Fatal(err)
	}
	linkedAt(t, base, "acme/public/rust/.wt/tool-fix", "acme/public/rust/tool")
}

func TestMigrateLayoutKeepsWorktreesItCannotPlace(t *testing.T) {
	base := t.TempDir()
	elsewhere := realClone(t, t.TempDir(), "other", "https://github.com/acme/other.git")
	gitIn(t, elsewhere, "worktree", "add", "-q", filepath.Join(base, "public/rust/other-fix"))
	local := realClone(t, base, "public/rust/local", "/srv/git/local.git")
	gitIn(t, local, "worktree", "add", "-q", filepath.Join(base, "public/rust/local-fix"))
	repo := realClone(t, base, "public/rust/tool", "https://github.com/acme/tool.git")
	gitIn(t, repo, "worktree", "add", "-q", filepath.Join(base, "scratch"))

	moves, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false)
	if err != nil {
		t.Fatal(err)
	}
	for rel, why := range map[string]string{
		"public/rust/other-fix": "not in this workspace",
		"public/rust/local-fix": "its clone stays",
		"scratch":               "not under a collection",
	} {
		if m := moveOf(t, moves, filepath.Join(base, rel)); m.Action != "KEEP" || !strings.Contains(m.Message, why) {
			t.Errorf("%s: %+v, want kept because %q", rel, m, why)
		}
		gitIn(t, filepath.Join(base, rel), "status")
	}
}

// TestMigrateLayoutKeepsTheWorktreeOfACloneThatFailed: apart from its clone
// a worktree would be harder to find, not easier.
func TestMigrateLayoutKeepsTheWorktreeOfACloneThatFailed(t *testing.T) {
	base := t.TempDir()
	repo := realClone(t, base, "public/rust/tool", "https://github.com/acme/tool.git")
	wt := filepath.Join(base, "public/rust/tool-fix")
	gitIn(t, repo, "worktree", "add", "-q", wt)
	old := renamePath
	t.Cleanup(func() { renamePath = old })
	renamePath = func(string, string) error { return errors.New("busy") }

	moves, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false)
	if err == nil || !strings.Contains(err.Error(), "1 of the clones") {
		t.Errorf("err = %v, want one failure", err)
	}
	if m := moveOf(t, moves, wt); m.Action != "KEEP" || !strings.Contains(m.Message, "could not be moved") {
		t.Errorf("worktree: %+v", m)
	}
}

func TestMigrateLayoutReportsAWorktreeItCannotRelink(t *testing.T) {
	base := t.TempDir()
	repo := realClone(t, base, "public/rust/tool", "https://github.com/acme/tool.git")
	gitIn(t, repo, "worktree", "add", "-q", filepath.Join(base, "public/rust/tool-fix"))
	old := repairFromTree
	t.Cleanup(func() { repairFromTree = old })
	called := false
	repairFromTree = func(context.Context, string) error { called = true; return errors.New("no git") }
	if _, err := MigrateLayout(context.Background(), base, lowerOwnerLayout, false); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("the worktree was not relinked")
	}
}

func TestBesideCloneNeedsPathsItCanCompare(t *testing.T) {
	if rel, ok := besideClone("relative", "/w/public/go/tool", "/w/scratch"); ok {
		t.Errorf("besideClone = %q, true; want false", rel)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if got := realPath(missing); got != missing {
		t.Errorf("realPath(%q) = %q", missing, got)
	}
}
