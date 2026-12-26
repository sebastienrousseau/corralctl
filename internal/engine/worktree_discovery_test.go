// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

const worktreeTestOrigin = "https://github.com/acme/site.git"

// cloneWithSiblingWorktree builds, under base, a real clone at
// public/html/site with origin worktreeTestOrigin and a linked worktree of it
// at public/html/site-v0.0.2, the layout that made corralctl report
// "duplicate clone locations" for every repository with a release checkout.
func cloneWithSiblingWorktree(t *testing.T, base string) (clone, worktree string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	clone = filepath.Join(base, "public", "html", "site")
	worktree = clone + "-v0.0.2"
	if err := os.MkdirAll(clone, 0o750); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...) // #nosec G204 -- args are literals from this test
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run(clone, "init", "--quiet", "-b", "main")
	run(clone, "commit", "--allow-empty", "--quiet", "-m", "init")
	run(clone, "remote", "add", "origin", worktreeTestOrigin)
	run(clone, "worktree", "add", "--quiet", "-b", "release", worktree)
	return clone, worktree
}

func TestDiscoverExistingReposIgnoresLinkedWorktrees(t *testing.T) {
	base := t.TempDir()
	clone, _ := cloneWithSiblingWorktree(t, base)

	found := discoverExistingRepos(base)

	var all []string
	for _, paths := range found {
		all = append(all, paths...)
	}
	if len(all) != 1 || all[0] != clone {
		t.Fatalf("discovered %v, want only the main clone %s", all, clone)
	}
}

// A clone moved into the layout keeps its linked worktrees usable: their
// .git files are rewritten to the new location.
func TestRelocateIdentityMatchRepairsWorktrees(t *testing.T) {
	base := t.TempDir()
	clone, worktree := cloneWithSiblingWorktree(t, base)
	target := filepath.Join(base, "Public", "Web", "site")

	result := RepoResult{RepoName: "site"}
	job := Job{Repo: github.Repo{Name: "site"}, Target: target, Existing: clone}
	dir, terminal := relocateIdentityMatch(&result, job, target, false)
	if terminal != nil {
		t.Fatalf("relocation stopped: %s %s", terminal.Action, terminal.Message)
	}
	if dir != target || !result.Moved {
		t.Fatalf("relocated to %s (moved=%v), want %s", dir, result.Moved, target)
	}
	data, err := os.ReadFile(filepath.Join(worktree, ".git")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(data), filepath.Join(target, ".git")) {
		t.Errorf("worktree still points at the old clone: %q", data)
	}
}

// A repair failure keeps the move and tells the user how to finish it.
func TestRelinkWorktreesReportsRepairFailure(t *testing.T) {
	var buf bytes.Buffer
	diag.SetOutput(&buf)
	t.Cleanup(func() { diag.SetOutput(nil) })
	old := repairWorktrees
	t.Cleanup(func() { repairWorktrees = old })
	repairWorktrees = func(context.Context, string, string, string) error { return errors.New("git too old") }

	relinkWorktrees("/work/public/html/site", "/work/Public/Web/site")

	out := buf.String()
	if !strings.Contains(out, "git too old") || !strings.Contains(out, "git -C /work/Public/Web/site worktree repair") {
		t.Fatalf("warning does not explain the failure and the fix: %q", out)
	}
}

// On a case-sensitive filesystem the layout's case repair renames public to
// Public, which moves every clone and every worktree beneath it at once.
func TestRenameCaseOnlyRepairsWorktreesBeneath(t *testing.T) {
	base := t.TempDir()
	_, _ = cloneWithSiblingWorktree(t, base)

	if !renameCaseOnly(filepath.Join(base, "public"), filepath.Join(base, "Public")) {
		t.Fatal("case-only rename failed")
	}

	worktree := filepath.Join(base, "Public", "html", "site-v0.0.2")
	if status := gitStatus(t, worktree); strings.Contains(status, "fatal") {
		t.Fatalf("worktree unusable after the rename: %s", status)
	}
	data, err := os.ReadFile(filepath.Join(worktree, ".git")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(data), filepath.Join(base, "Public", "html", "site", ".git")) {
		t.Errorf("worktree still points at the old clone: %q", data)
	}
}

// A worktree renamed away from a clone that stayed put repairs the clone's
// record from inside the worktree.
func TestRelinkTreeRepairsWorktreeWhoseCloneStayed(t *testing.T) {
	base := t.TempDir()
	clone, worktree := cloneWithSiblingWorktree(t, base)
	oldRoot := filepath.Dir(worktree)
	newRoot := filepath.Join(base, "Public", "Web", ".worktrees")
	if err := os.MkdirAll(newRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(newRoot, filepath.Base(worktree))
	if err := os.Rename(worktree, moved); err != nil {
		t.Fatal(err)
	}

	relinkTree(oldRoot, newRoot)

	gitdir, err := os.ReadFile(filepath.Join(clone, ".git", "worktrees", filepath.Base(worktree), "gitdir")) // #nosec G304 -- path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !recordsPath(string(gitdir), moved) {
		t.Errorf("clone still records the worktree at %q", gitdir)
	}
}

func TestRelinkTreeReportsRepairFailures(t *testing.T) {
	base := t.TempDir()
	_, _ = cloneWithSiblingWorktree(t, base)
	var buf bytes.Buffer
	diag.SetOutput(&buf)
	t.Cleanup(func() { diag.SetOutput(nil) })
	oldRepair, oldFrom := repairWorktrees, repairFromTree
	t.Cleanup(func() { repairWorktrees, repairFromTree = oldRepair, oldFrom })
	repairWorktrees = func(context.Context, string, string, string) error { return errors.New("clone repair failed") }
	repairFromTree = func(context.Context, string) error { return errors.New("worktree repair failed") }

	relinkTree(base, base)

	out := buf.String()
	if !strings.Contains(out, "clone repair failed") || !strings.Contains(out, "worktree repair failed") {
		t.Fatalf("both failures should be reported: %q", out)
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
