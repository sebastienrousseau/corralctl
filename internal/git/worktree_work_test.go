// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mustGit runs git in dir as a fixed identity that never signs.
func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false",
		"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...) // #nosec G204 -- fixed test arguments
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// publishedClone is a clone whose one commit is on its remote. The user's
// own git configuration is out of reach for the rest of the test.
func publishedClone(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	origin, clone := filepath.Join(dir, "origin.git"), filepath.Join(dir, "clone")
	mustGit(t, dir, "init", "-q", "--bare", "-b", "main", origin)
	mustGit(t, dir, "clone", "-q", origin, clone)
	mustGit(t, clone, "checkout", "-q", "-B", "main")
	mustGit(t, clone, "commit", "-q", "--allow-empty", "-m", "one")
	mustGit(t, clone, "push", "-q", "-u", "origin", "main")
	return clone
}

// TestUnpublishedWorkSeesLinkedWorktrees: the worktrees agents use live in
// the clone's .git directory, so deleting the clone deletes them.
func TestUnpublishedWorkSeesLinkedWorktrees(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	wt := filepath.Join(clone, ".git", "corral-worktrees", "agent")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", wt)

	if held, detail := HasUnpublishedWork(ctx, clone); held {
		t.Fatalf("a clean, published worktree holds no work: %s", detail)
	}

	writeFile(t, filepath.Join(wt, "notes"), "only copy")
	if held, detail := HasUnpublishedWork(ctx, clone); !held || !strings.Contains(detail, "agent") {
		t.Errorf("uncommitted work in a worktree: held=%t %q", held, detail)
	}

	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if held, detail := HasUnpublishedWork(ctx, clone); held {
		t.Errorf("a worktree that is gone has nothing to lose: %s", detail)
	}

	// Already covered by rev-list --all in the clone, and must stay so.
	detached := filepath.Join(clone, ".git", "corral-worktrees", "detached")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", detached)
	mustGit(t, detached, "commit", "-q", "--allow-empty", "-m", "detached")
	if held, _ := HasUnpublishedWork(ctx, clone); !held {
		t.Error("a detached commit in a worktree went unnoticed")
	}
}

func TestWorktreesHoldWorkFailsClosed(t *testing.T) {
	clone := publishedClone(t)
	wt := filepath.Join(t.TempDir(), "wt")
	mustGit(t, clone, "worktree", "add", "-q", "--detach", wt)
	old := runGitOutput
	t.Cleanup(func() { runGitOutput = old })
	runGitOutput = func(context.Context, string, ...string) (string, error) { return "", errors.New("no") }
	if held, detail := worktreesHoldWork(context.Background(), clone); !held || !strings.Contains(detail, "cannot inspect") {
		t.Errorf("held=%t %q", held, detail)
	}
}
