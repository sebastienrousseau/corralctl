// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// sharedHarness serves a workspace with one real clone, tool. The user's
// own git configuration is out of reach.
func sharedHarness(t *testing.T) (h *harness, clone, auditLog string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	clone = filepath.Join(root, "Public", "Go", "tool")
	if err := os.MkdirAll(clone, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", clone}, args...)...).CombinedOutput(); err != nil { // #nosec G204 -- fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	auditLog = filepath.Join(t.TempDir(), "audit.log")
	return newHarness(t, ServerOptions{Root: root, EnableMutations: true, AuditLogPath: auditLog}), clone, auditLog
}

func TestSharedCloneThroughTheTools(t *testing.T) {
	h, clone, auditLog := sharedHarness(t)
	args := map[string]any{"repo": "tool", "branch": "agent/x", "isolation": "shared"}
	var out MutationOutput
	h.callToolJSON("corral_create_worktree", args, &out)
	if !git.IsSharedClone(clone, out.Target) || out.Result != "created" {
		t.Fatalf("out = %+v", out)
	}
	if text, isErr := h.callTool("corral_create_worktree", args); !isErr || !strings.Contains(text, "already exists") {
		t.Errorf("a second one: %t %s", isErr, text)
	}

	release := map[string]any{"repo": "tool", "branch": "agent/x"}
	if err := os.WriteFile(filepath.Join(out.Target, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if text, isErr := h.callTool("corral_release_worktree", release); !isErr || !strings.Contains(text, "refusing") {
		t.Errorf("released uncommitted work: %t %s", isErr, text)
	}

	// The same branch as a worktree: the branch names the worktree, and the
	// path still reaches the shared clone.
	h.callToolJSON("corral_create_worktree", map[string]any{"repo": "tool", "branch": "agent/x"}, &MutationOutput{})
	h.callToolJSON("corral_release_worktree", release, &MutationOutput{})
	if !git.IsSharedClone(clone, out.Target) {
		t.Fatal("the branch released the shared clone, not the worktree")
	}
	h.callToolJSON("corral_release_worktree", map[string]any{"repo": "tool", "path": out.Target, "force": true}, &MutationOutput{})
	if git.IsSharedClone(clone, out.Target) {
		t.Error("the shared clone is still there")
	}

	log, err := os.ReadFile(auditLog) // #nosec G304 -- test path
	if err != nil || strings.Count(string(log), "corral-clones") < 8 {
		t.Errorf("each of four operations should leave an intent and a completion: %v\n%s", err, log)
	}
}

func TestSharedCloneInputs(t *testing.T) {
	h, _, _ := sharedHarness(t)
	for want, call := range map[string]struct {
		tool string
		args map[string]any
	}{
		"unknown isolation": {"corral_create_worktree", map[string]any{"repo": "tool", "branch": "x", "isolation": "vm"}},
		"invalid branch":    {"corral_release_worktree", map[string]any{"repo": "tool", "branch": "-x"}},
	} {
		if text, isErr := h.callTool(call.tool, call.args); !isErr || !strings.Contains(text, want) {
			t.Errorf("want %q, got %t %s", want, isErr, text)
		}
	}
}

func TestSharedMutationAuditFailures(t *testing.T) {
	h, _, auditLog := sharedHarness(t)
	args := map[string]any{"repo": "tool", "branch": "x", "isolation": "shared"}

	// The log becomes unwritable between the intent and the completion.
	old := gitCreateShared
	t.Cleanup(func() { gitCreateShared = old })
	breakLog := func() {
		_ = os.Remove(auditLog)
		if err := os.Mkdir(auditLog, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	gitCreateShared = func(ctx context.Context, repo, branch string) (string, error) {
		breakLog()
		return old(ctx, repo, branch)
	}
	if text, isErr := h.callTool("corral_create_worktree", args); !isErr || !strings.Contains(text, "audit completion failed") {
		t.Errorf("completion: %t %s", isErr, text)
	}
	if text, isErr := h.callTool("corral_create_worktree", args); !isErr || !strings.Contains(text, "audit intent failed") {
		t.Errorf("intent: %t %s", isErr, text)
	}
}
