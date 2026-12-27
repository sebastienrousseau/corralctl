// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// agentWorktree adds a worktree where corral keeps them.
func agentWorktree(t *testing.T, clone, name string) string {
	t.Helper()
	wt := filepath.Join(clone, ".git", agentWorktreeDir, filepath.FromSlash(name))
	mustGit(t, clone, "worktree", "add", "-q", "--detach", wt)
	return wt
}

func mustRename(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// TestMovedCloneStillAnswersForItsWorktrees: git records absolute paths, and
// a deletion renames the clone before it looks for the last time.
func TestMovedCloneStillAnswersForItsWorktrees(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	agentWorktree(t, clone, "feat/agent")
	// git records the real path, and macOS puts temporary files behind a link.
	elsewhere, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(elsewhere, "outside")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", outside)
	moved := clone + ".moved"
	mustRename(t, clone, moved)
	inside := filepath.Join(moved, ".git", agentWorktreeDir, "feat", "agent")

	if held, detail := HasUnpublishedWork(ctx, moved); held {
		t.Fatalf("clean worktrees hold no work: %s", detail)
	}
	for _, wt := range []string{inside, outside} {
		notes := filepath.Join(wt, "notes")
		writeFile(t, notes, "only copy")
		if held, detail := HasUnpublishedWork(ctx, moved); !held || !strings.Contains(detail, wt) {
			t.Errorf("work in %s: held=%t %q", wt, held, detail)
		}
		if err := os.Remove(notes); err != nil {
			t.Fatal(err)
		}
	}

	// `git worktree prune` after the move drops the record, not the files.
	mustGit(t, moved, "worktree", "prune")
	for name, guard := range map[string]func(context.Context, string) (bool, string){
		"work": HasUnpublishedWork, "ignored": HasIgnoredContent,
	} {
		if held, detail := guard(ctx, moved); !held || !strings.Contains(detail, "no record of") {
			t.Errorf("%s: held=%t %q", name, held, detail)
		}
	}
}

func TestIgnoredFilesInWorktrees(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	writeFile(t, filepath.Join(clone, ".git", "info", "exclude"), ".env\n")
	inside := agentWorktree(t, clone, "agent")
	outside := filepath.Join(t.TempDir(), "outside")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", outside)

	writeFile(t, filepath.Join(outside, ".env"), "x")
	if held, detail := HasIgnoredContent(ctx, clone); held {
		t.Errorf("a worktree elsewhere outlives the clone: %s", detail)
	}
	writeFile(t, filepath.Join(inside, ".env"), "x")
	if held, detail := HasIgnoredContent(ctx, clone); !held || !strings.Contains(detail, ".env") {
		t.Errorf("held=%t %q", held, detail)
	}

	old := runGitOutput
	t.Cleanup(func() { runGitOutput = old })
	runGitOutput = func(ctx context.Context, dir string, args ...string) (string, error) {
		if dir != clone {
			return "", errors.New("no")
		}
		return old(ctx, dir, args...)
	}
	if held, detail := HasIgnoredContent(ctx, clone); !held || !strings.Contains(detail, "cannot inspect") {
		t.Errorf("held=%t %q", held, detail)
	}
}

func TestLinkedCheckoutsWithDamagedRecords(t *testing.T) {
	clone := publishedClone(t)
	outside := filepath.Join(t.TempDir(), "wt")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", outside)
	admins := filepath.Join(clone, ".git", "worktrees")
	if err := os.Remove(filepath.Join(admins, "wt", "gitdir")); err != nil {
		t.Fatal(err)
	}
	if got, err := linkedCheckouts(clone); err != nil || len(got) != 0 {
		t.Errorf("a worktree elsewhere with no record: %v, %v", got, err)
	}
	if err := os.RemoveAll(admins); err != nil {
		t.Fatal(err)
	}
	writeFile(t, admins, "")
	if held, _ := worktreesHoldWork(context.Background(), clone); !held {
		t.Error("unreadable records must hold the clone")
	}
	if err := os.Remove(admins); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("root reads anything, and Windows has no such mode bits")
	}
	agentWorktree(t, clone, "agent")
	writeFile(t, filepath.Join(clone, ".git", agentWorktreeDir, "a-file"), "")
	if held, detail := worktreesHoldWork(context.Background(), clone); held {
		t.Errorf("a file is not a checkout: %s", detail)
	}
	locked := filepath.Join(clone, ".git", agentWorktreeDir, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) // #nosec G302 -- a directory, so the test can be cleaned up
	if held, _ := worktreesHoldWork(context.Background(), clone); !held {
		t.Error("an unreadable directory of checkouts must hold the clone")
	}
}
