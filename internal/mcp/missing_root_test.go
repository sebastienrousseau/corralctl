// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The server starts over a root that does not exist yet. The handshake and
// tools/list must not touch the root, and every tool call must name the
// missing directory and how to point the server elsewhere, rather than
// surface whichever stat error the handler happened to reach first.
func TestServerWithMissingRootListsToolsAndRefusesCalls(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	h := newHarness(t, ServerOptions{Root: root})

	tools := h.tools()
	if len(tools) != 11 {
		t.Fatalf("tools/list returned %d tools over a missing root, want 11", len(tools))
	}
	for name := range tools {
		out, isErr := h.callTool(name, nil)
		if !isErr {
			t.Errorf("%s over a missing root did not return a tool error: %s", name, out)
			continue
		}
		// Quoted as the message quotes it: on Windows %q doubles every
		// backslash, so the raw path would not match.
		for _, want := range []string{strconv.Quote(root), "does not exist", "--base-dir"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s error %q does not mention %q", name, out, want)
			}
		}
	}

	// Creating the directory is enough: no restart, no cached refusal.
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if out, isErr := h.callTool("corral_list_repos", nil); isErr {
		t.Fatalf("corral_list_repos after the root was created: %s", out)
	}
}

// A write tool needs the root as much as a read tool does.
func TestMutationToolWithMissingRootIsRefused(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	h := newHarness(t, ServerOptions{Root: root, EnableMutations: true, AuditLogPath: filepath.Join(t.TempDir(), "audit.log")})

	out, isErr := h.callTool("corral_clone_repo", map[string]any{"url": "https://github.com/o/r.git"})
	if !isErr || !strings.Contains(out, strconv.Quote(root)) {
		t.Fatalf("corral_clone_repo over a missing root = %q (isErr %t)", out, isErr)
	}
}

// An unknown tool is still reported as unknown: the root check answers only
// for tools this server has.
func TestUnknownToolWithMissingRootIsStillUnknown(t *testing.T) {
	h := newHarness(t, ServerOptions{Root: filepath.Join(t.TempDir(), "absent")})
	out, isErr := h.callTool("corral_no_such_tool", nil)
	if !isErr || !strings.Contains(out, "unknown tool") {
		t.Fatalf("unknown tool over a missing root = %q (isErr %t)", out, isErr)
	}
}

// rootProblem distinguishes the three ways a root can be unusable, so the
// message says which one the operator has to fix.
func TestRootProblem(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		root string
		want string
	}{
		"directory": {dir, ""},
		"missing":   {filepath.Join(dir, "absent"), "does not exist"},
		"file":      {file, "is not a directory"},
	}
	for name, tc := range cases {
		got := rootProblem(tc.root)
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: rootProblem(%q) = %q, want it to contain %q", name, tc.root, got, tc.want)
		}
	}

	stubSeam(t, &statRoot, func(string) (os.FileInfo, error) { return nil, errors.New("permission denied") })
	if got := rootProblem(dir); !strings.Contains(got, "is not accessible") || !strings.Contains(got, "permission denied") {
		t.Errorf("rootProblem with a stat failure = %q", got)
	}
}

// With the root in place, a scan can still fail (the walk hits an unreadable
// directory, the root is removed between the check and the walk). Each tool
// that scans reports that as its own error rather than acting on a guess.
func TestEveryScanningToolReportsAScanFailure(t *testing.T) {
	stubSeam(t, &scanWorkspace, func(string) (*Index, error) { return nil, errors.New("walk boom") })
	h, _ := mutationHarness(t, t.TempDir(), true)
	for tool, args := range map[string]map[string]any{
		"corral_list_repos":        {},
		"corral_workspace_index":   {},
		"corral_find_repo":         {"query": "alpha"},
		"corral_get_repo_metadata": {"query": "alpha"},
		"corral_status_summary":    {},
		"corral_doctor":            {},
		"corral_discover_repos":    {},
		"corral_sync_repo":         {"query": "alpha"},
		"corral_delete_repo":       {"query": "alpha"},
		"corral_adopt_repo":        {"repo_name": "r", "local_path": "repo1"},
		"corral_create_worktree":   {"repo": "alpha", "branch": "feat"},
		"corral_release_worktree":  {"repo": "alpha", "branch": "feat"},
		"corral_prune_worktrees":   {},
	} {
		out, isErr := h.callTool(tool, args)
		if !isErr || !strings.Contains(out, "scan workspace") || !strings.Contains(out, "walk boom") {
			t.Errorf("%s with a failing scan = %q (isErr %t)", tool, out, isErr)
		}
	}
}
