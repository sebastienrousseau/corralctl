// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// mainWithLinkedWorktree returns a repository with one commit and a linked
// worktree of it, created next to it the way people keep release checkouts.
func mainWithLinkedWorktree(t *testing.T) (mainDir, worktreeDir string) {
	t.Helper()
	root := t.TempDir()
	mainDir = filepath.Join(root, "repo")
	if err := os.Mkdir(mainDir, 0o750); err != nil {
		t.Fatal(err)
	}
	initRepoWithCommit(t, mainDir, "README.md")
	worktreeDir = filepath.Join(root, "repo-v0.0.2")
	runGit(t, mainDir, "worktree", "add", "-b", "release", worktreeDir)
	return mainDir, worktreeDir
}

func TestIsLinkedWorktree(t *testing.T) {
	mainDir, worktreeDir := mainWithLinkedWorktree(t)
	if IsLinkedWorktree(mainDir) {
		t.Errorf("main checkout %s reported as a linked worktree", mainDir)
	}
	if !IsLinkedWorktree(worktreeDir) {
		t.Errorf("linked worktree %s not recognised", worktreeDir)
	}
	if IsLinkedWorktree(t.TempDir()) {
		t.Error("a plain directory reported as a linked worktree")
	}
}

// A submodule's .git is also a file, but it points at the parent's
// .git/modules entry, which has no commondir: it is a repository of its own.
func TestIsLinkedWorktreeSubmoduleIsNot(t *testing.T) {
	_, sub := repoWithSubmodule(t)
	if IsLinkedWorktree(sub) {
		t.Errorf("submodule %s reported as a linked worktree", sub)
	}
}

func TestIsLinkedWorktreeMalformedGitFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("not a gitdir line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if IsLinkedWorktree(dir) {
		t.Error("a .git file without a gitdir line reported as a linked worktree")
	}
}

// Moving a main checkout leaves its linked worktrees pointing at the old
// path; RepairWorktrees must make them usable again.
func TestRepairWorktreesAfterMove(t *testing.T) {
	mainDir, worktreeDir := mainWithLinkedWorktree(t)
	moved := filepath.Join(filepath.Dir(mainDir), "Public", "repo")
	if err := os.MkdirAll(filepath.Dir(moved), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(mainDir, moved); err != nil {
		t.Fatal(err)
	}
	if err := RepairWorktrees(context.Background(), moved, "", ""); err != nil {
		t.Fatalf("RepairWorktrees: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(worktreeDir, ".git")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(data), filepath.Join(moved, ".git")) {
		t.Errorf("worktree .git still points elsewhere: %q", data)
	}
	runGit(t, worktreeDir, "status", "--short")
}

func TestRepairWorktreesWithoutWorktreesIsNoop(t *testing.T) {
	dir := t.TempDir()
	initRepoWithCommit(t, dir, "README.md")
	if err := RepairWorktrees(context.Background(), dir, "", ""); err != nil {
		t.Fatalf("RepairWorktrees on a repository without worktrees: %v", err)
	}
	if err := RepairWorktrees(context.Background(), t.TempDir(), "", ""); err != nil {
		t.Fatalf("RepairWorktrees on a plain directory: %v", err)
	}
}

// Renaming a folder that holds both the clone and its worktree (public ->
// Public on a case-sensitive filesystem) moves both: the clone has to be
// told where the worktree went.
func TestRepairWorktreesAfterParentRename(t *testing.T) {
	mainDir, worktreeDir := mainWithLinkedWorktree(t)
	oldRoot := filepath.Dir(mainDir)
	newRoot := oldRoot + "-renamed"
	if err := os.Rename(oldRoot, newRoot); err != nil {
		t.Fatal(err)
	}
	newMain := filepath.Join(newRoot, filepath.Base(mainDir))
	newWorktree := filepath.Join(newRoot, filepath.Base(worktreeDir))
	if err := RepairWorktrees(context.Background(), newMain, oldRoot, newRoot); err != nil {
		t.Fatalf("RepairWorktrees: %v", err)
	}
	runGit(t, newWorktree, "status", "--short")
	gitdir, err := os.ReadFile(filepath.Join(newMain, ".git", "worktrees", filepath.Base(worktreeDir), "gitdir")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(gitdir), newWorktree) {
		t.Errorf("clone still records the worktree at %q", gitdir)
	}
}

// A worktree moved on its own is repaired from inside it.
func TestRepairFromWorktreeAfterWorktreeMove(t *testing.T) {
	mainDir, worktreeDir := mainWithLinkedWorktree(t)
	moved := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(worktreeDir, moved); err != nil {
		t.Fatal(err)
	}
	if err := RepairFromWorktree(context.Background(), moved); err != nil {
		t.Fatalf("RepairFromWorktree: %v", err)
	}
	runGit(t, mainDir, "worktree", "list")
	gitdir, err := os.ReadFile(filepath.Join(mainDir, ".git", "worktrees", filepath.Base(worktreeDir), "gitdir")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(gitdir), moved) {
		t.Errorf("clone still records the worktree at %q", gitdir)
	}
}

// A recorded worktree that no longer exists anywhere is left to
// `git worktree prune`; the others are still repaired.
func TestRepairWorktreesSkipsMissingWorktree(t *testing.T) {
	mainDir, worktreeDir := mainWithLinkedWorktree(t)
	if err := os.RemoveAll(worktreeDir); err != nil {
		t.Fatal(err)
	}
	if err := RepairWorktrees(context.Background(), mainDir, "", ""); err != nil {
		t.Fatalf("RepairWorktrees with a missing worktree: %v", err)
	}
	if _, ok := movedWorktreePath(filepath.Join(t.TempDir(), "no-admin-dir"), "", ""); ok {
		t.Error("an unreadable admin dir reported a worktree")
	}
}

// recordsPath reports whether text that git wrote (a .git file or a gitdir
// record) names want. Git resolves symlinks (/var is /private/var on macOS)
// and writes forward slashes (C:/Users/... on Windows), so both sides are
// compared in that form. macOS and Windows ignore case, so git may keep
// the spelling a directory was created with (public for Public).
func recordsPath(got, want string) bool {
	if actual, err := filepath.EvalSymlinks(want); err == nil {
		want = actual
	}
	got, want = filepath.ToSlash(got), filepath.ToSlash(want)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		got, want = strings.ToLower(got), strings.ToLower(want)
	}
	return strings.Contains(got, want)
}

// relUnder matches a recorded (symlink-resolved) path against the root a
// caller names through a symlink, the way /var and /private/var differ on
// macOS, and rejects a path outside the root.
func TestRelUnderMatchesResolvedRoot(t *testing.T) {
	actual, err := filepath.EvalSymlinks(t.TempDir()) // git records resolved paths
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(actual, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	recorded := filepath.Join(actual, "public", "site-v0.0.2")
	rel, ok := relUnder(filepath.Join(link, "public"), recorded)
	if !ok || rel != "site-v0.0.2" {
		t.Fatalf("relUnder through a symlinked root = %q, %v; want site-v0.0.2, true", rel, ok)
	}
	if _, ok := relUnder(filepath.Join(link, "public"), filepath.Join(actual, "private", "x")); ok {
		t.Error("a path outside the root was matched")
	}
	missing := filepath.Join(t.TempDir(), "gone", "deeper", "root")
	if got := resolvedPath(missing); got != missing {
		t.Errorf("resolvedPath with a missing parent = %q, want it unchanged", got)
	}
}

// TestMainCheckout covers both forms git accepts for the shared directory:
// relative to the worktree's own gitdir, and absolute.
func TestMainCheckout(t *testing.T) {
	root := t.TempDir()
	repo, wt := filepath.Join(root, "repo"), filepath.Join(root, "wt")
	admin := filepath.Join(repo, ".git", "worktrees", "wt")
	for _, dir := range []string{admin, wt} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(wt, ".git"), "gitdir: "+admin+"\n")
	for _, common := range []string{"../..", filepath.Join(repo, ".git")} {
		write(filepath.Join(admin, "commondir"), common+"\n")
		if got := MainCheckout(wt); got != repo {
			t.Errorf("commondir %q: MainCheckout = %q, want %q", common, got, repo)
		}
	}
	if got := MainCheckout(repo); got != "" {
		t.Errorf("MainCheckout of a main checkout = %q, want none", got)
	}
}
