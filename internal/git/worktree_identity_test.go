// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"os"
	"path/filepath"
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
	if !strings.Contains(string(data), filepath.Join(moved, ".git")) {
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
	if !strings.HasPrefix(string(gitdir), newWorktree) {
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
	if !strings.HasPrefix(string(gitdir), moved) {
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
