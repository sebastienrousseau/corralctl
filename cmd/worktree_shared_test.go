// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	gitutil "github.com/sebastienrousseau/corralctl/internal/git"
)

// gitWorkspace is a workspace with one clone, tool, holding one commit. The
// user's own git configuration is out of reach.
func gitWorkspace(t *testing.T) (root, clone string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root = t.TempDir()
	clone = filepath.Join(root, "Public", "Go", "tool")
	if err := os.MkdirAll(clone, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"remote", "add", "origin", "https://github.com/acme/tool.git"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", clone}, args...)...).CombinedOutput(); err != nil { // #nosec G204 -- fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root, clone
}

func TestSharedIsolationFromCreateToRemove(t *testing.T) {
	t.Cleanup(resetWorktreeFlags)
	resetWorktreeFlags()
	root, clone := gitWorkspace(t)
	oldBase := baseDir
	t.Cleanup(func() { baseDir = oldBase })
	baseDir = root

	worktreeIsolation = "shared"
	out := captureStdout(t, func() {
		if err := worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"tool", "agent/x"}); err != nil {
			t.Fatal(err)
		}
	})
	path := gitutil.SharedClonePath(clone, "agent/x")
	if !strings.Contains(out, "Created shared clone for tool") || !strings.Contains(out, path) {
		t.Errorf("output = %q", out)
	}

	worktreeOutput = "json"
	out = captureStdout(t, func() {
		if err := worktreeListCmd.RunE(worktreeListCmd, nil); err != nil {
			t.Fatal(err)
		}
	})
	var entries []WorktreeEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatal(err)
	}
	last := entries[len(entries)-1]
	if len(entries) != 2 || last.Path != path || last.Branch != "agent/x" || last.Isolation != "shared" || entries[0].Isolation != "" {
		t.Errorf("entries = %+v", entries)
	}

	worktreeOutput = "text"
	if err := os.WriteFile(filepath.Join(path, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"tool", path}); err == nil {
		t.Fatal("removed a shared clone with uncommitted work")
	}
	worktreeForce = true
	captureStdout(t, func() {
		if err := worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"tool", path}); err != nil {
			t.Fatal(err)
		}
	})
	if gitutil.IsSharedClone(clone, path) {
		t.Error("still there")
	}
}

func TestSharedIsolationRefusals(t *testing.T) {
	t.Cleanup(resetWorktreeFlags)
	root, clone := gitWorkspace(t)
	if _, err := gitutil.CreateSharedClone(t.Context(), clone, "taken"); err != nil {
		t.Fatal(err)
	}
	for want, set := range map[string]struct{ isolation, branch, path string }{
		"unknown isolation": {"vm", "x", ""},
		"needs a branch":    {"shared", "", ""},
		"--path cannot":     {"shared", "x", "/elsewhere"},
		"already exists":    {"shared", "taken", ""},
	} {
		worktreeIsolation, worktreePathFlag = set.isolation, set.path
		if err := runWorktreeCreate(t.Context(), root, "tool", set.branch); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestListWarnsWhenSharedClonesAreUnreadable(t *testing.T) {
	old := sharedCloneListOp
	t.Cleanup(func() { sharedCloneListOp = old; resetWorktreeFlags() })
	resetWorktreeFlags()
	sharedCloneListOp = func(string) ([]string, error) { return nil, errors.New("no") }
	root, _ := gitWorkspace(t)
	targets, err := worktreeTargets(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := collectWorktreeEntries(t.Context(), targets); len(got) != 1 {
		t.Errorf("the worktrees should still be listed: %+v", got)
	}
}
