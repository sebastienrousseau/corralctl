// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
	"github.com/spf13/cobra"
)

func resetWorktreeFlags() {
	worktreeRepoFilter = ""
	worktreePathFlag = ""
	worktreeForce = false
	worktreeOutput = "text"
	worktreeJSON = false
	worktreePruneDryRun = false
	worktreePruneTempOnly = false
}

func TestWorktreeCommandsPreRunE(t *testing.T) {
	origOutput := worktreeOutput
	t.Cleanup(func() { worktreeOutput = origOutput })

	commands := []*cobra.Command{worktreeListCmd, worktreeCreateCmd, worktreeRemoveCmd, worktreePruneCmd}
	for _, cmd := range commands {
		worktreeOutput = "text"
		if err := cmd.PreRunE(cmd, nil); err != nil {
			t.Fatalf("%s: unexpected error for text: %v", cmd.Name(), err)
		}
		worktreeOutput = "json"
		if err := cmd.PreRunE(cmd, nil); err != nil {
			t.Fatalf("%s: unexpected error for json: %v", cmd.Name(), err)
		}
		worktreeOutput = ""
		if err := cmd.PreRunE(cmd, nil); err != nil {
			t.Fatalf("%s: unexpected error for empty: %v", cmd.Name(), err)
		}
		worktreeOutput = "yaml"
		if err := cmd.PreRunE(cmd, nil); err == nil {
			t.Fatalf("%s: expected error for yaml, got nil", cmd.Name())
		}
	}
}

func TestWorktreeListCommand(t *testing.T) {
	root := t.TempDir()
	origScan, origList := worktreeScan, worktreeListOp
	t.Cleanup(func() {
		worktreeScan, worktreeListOp = origScan, origList
		resetWorktreeFlags()
	})

	// 1. Scan error
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return nil, errors.New("simulated scan error")
	}
	if err := worktreeListCmd.RunE(worktreeListCmd, []string{root}); err == nil {
		t.Fatal("expected scan error, got nil")
	}

	// 2. Empty workspace
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{}}, nil
	}
	var runErr error
	out := captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "No repositories found.") {
		t.Fatalf("expected No repositories found, got: %s", out)
	}

	// Empty workspace in JSON mode
	worktreeJSON = true
	out = captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	var entries []WorktreeEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty entries array, got: %v (%s)", err, out)
	}

	// 3. Workspace with repos but list error / no worktrees
	resetWorktreeFlags()
	repoADir := filepath.Join(root, "repo-a")
	idx := &corralmcp.Index{
		Root: root,
		Repos: []corralmcp.RepoEntry{
			{Name: "repo-a", RelPath: "repo-a", Path: repoADir},
		},
	}
	worktreeScan = func(string) (*corralmcp.Index, error) { return idx, nil }
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return nil, errors.New("git error")
	}
	out = captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "No worktrees found.") {
		t.Fatalf("expected No worktrees found, got: %s", out)
	}

	// 4. Populated worktrees in text and JSON mode
	resetWorktreeFlags()
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{
			{Path: repoADir, Branch: "main", Commit: "1234567890abcdef"},
			{Path: "/path/to/bare", Bare: true},
			{Path: "/path/to/detached", Commit: "abcdef1234567890"},
		}, nil
	}

	out = captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "repo-a") || !strings.Contains(out, "main") || !strings.Contains(out, "(bare)") || !strings.Contains(out, "(detached)") {
		t.Fatalf("unexpected list output:\n%s", out)
	}

	// JSON mode via --output json
	resetWorktreeFlags()
	worktreeOutput = "json"
	out = captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 3 {
		t.Fatalf("failed to decode JSON entries: %v, count: %d\nOutput: %s", err, len(entries), out)
	}

	// 5. Repo filter
	resetWorktreeFlags()
	worktreeRepoFilter = "repo-a"
	out = captureStdout(t, func() {
		runErr = worktreeListCmd.RunE(worktreeListCmd, []string{root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "repo-a") {
		t.Fatalf("expected repo-a in output: %s", out)
	}

	// Non-existent repo filter error
	worktreeRepoFilter = "non-existent"
	if err := worktreeListCmd.RunE(worktreeListCmd, []string{root}); err == nil {
		t.Fatal("expected error for non-existent repo, got nil")
	}
}

func TestWorktreeCreateCommand(t *testing.T) {
	root := t.TempDir()
	origScan, origCreate, origTime := worktreeScan, worktreeCreateOp, worktreeCurrentTimeSec
	t.Cleanup(func() {
		worktreeScan, worktreeCreateOp, worktreeCurrentTimeSec = origScan, origCreate, origTime
		resetWorktreeFlags()
	})

	repoADir := filepath.Join(root, "repo-a")
	idx := &corralmcp.Index{
		Root: root,
		Repos: []corralmcp.RepoEntry{
			{Name: "repo-a", RelPath: "repo-a", Path: repoADir},
		},
	}
	worktreeScan = func(string) (*corralmcp.Index, error) { return idx, nil }
	worktreeCurrentTimeSec = func() int64 { return 1700000000 }

	// 1. Scan error
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return nil, errors.New("simulated scan error")
	}
	if err := worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a"}); err == nil {
		t.Fatal("expected scan error, got nil")
	}
	worktreeScan = func(string) (*corralmcp.Index, error) { return idx, nil }

	// 2. Non-existent repo error
	if err := worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"ghost"}); err == nil {
		t.Fatal("expected error for ghost repo, got nil")
	}

	// 3. Successful create with branch (default path)
	var capturedDir, capturedPath, capturedBranch string
	worktreeCreateOp = func(ctx context.Context, dir, path, branch string) error {
		capturedDir, capturedPath, capturedBranch = dir, path, branch
		return nil
	}

	resetWorktreeFlags()
	var runErr error
	out := captureStdout(t, func() {
		runErr = worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a", "feature/test", root})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "Created worktree for repo-a") || !strings.Contains(out, "feature/test") {
		t.Fatalf("unexpected create output: %s", out)
	}
	if capturedDir != repoADir || capturedBranch != "feature/test" {
		t.Fatalf("unexpected call args: %s, %s, %s", capturedDir, capturedPath, capturedBranch)
	}

	// 4. Successful create with custom path and JSON output
	resetWorktreeFlags()
	customPath := filepath.Join(t.TempDir(), "custom-wt")
	worktreePathFlag = customPath
	worktreeOutput = "json"
	out = captureStdout(t, func() {
		runErr = worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a"})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	var createRes WorktreeCreateResult
	if err := json.Unmarshal([]byte(out), &createRes); err != nil {
		t.Fatalf("failed to decode JSON result: %v\nOutput: %s", err, out)
	}
	if createRes.Repo != "repo-a" || createRes.Path != customPath || createRes.Result != "created" {
		t.Fatalf("unexpected result: %+v", createRes)
	}

	// 5. Create error from git
	resetWorktreeFlags()
	worktreeCreateOp = func(ctx context.Context, dir, path, branch string) error {
		return errors.New("git branch already exists")
	}
	if err := worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a", "existing"}); err == nil {
		t.Fatal("expected create error, got nil")
	}

	// 6. Successful create with empty branch (exercises branchSuffix == "")
	worktreeCreateOp = func(ctx context.Context, dir, path, branch string) error {
		capturedDir, capturedPath, capturedBranch = dir, path, branch
		return nil
	}
	resetWorktreeFlags()
	out = captureStdout(t, func() {
		runErr = worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a", ""})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if !strings.Contains(out, "Created worktree") {
		t.Fatalf("expected 'Created worktree' in output, got: %s", out)
	}
	if !strings.Contains(capturedPath, "worktree-") {
		t.Fatalf("expected worktree- prefix in path, got: %s", capturedPath)
	}

	// 7. MkdirAll failure
	origMkdir := worktreeMkdirAll
	defer func() { worktreeMkdirAll = origMkdir }()
	worktreeMkdirAll = func(string, os.FileMode) error {
		return errors.New("permission denied")
	}
	resetWorktreeFlags()
	if err := worktreeCreateCmd.RunE(worktreeCreateCmd, []string{"repo-a"}); err == nil {
		t.Fatal("expected error from mkdir, got nil")
	}
	worktreeMkdirAll = origMkdir

	// 8. Default worktreeCurrentTimeSec execution
	origTimeVal := origTime()
	if origTimeVal <= 0 {
		t.Fatalf("expected positive timestamp from default time func, got %d", origTimeVal)
	}
}

func TestWorktreeRemoveCommand(t *testing.T) {
	root := t.TempDir()
	origScan, origRemove, origPrune := worktreeScan, worktreeRemoveOp, worktreePruneOp
	t.Cleanup(func() {
		worktreeScan, worktreeRemoveOp, worktreePruneOp = origScan, origRemove, origPrune
		resetWorktreeFlags()
	})

	repoADir := filepath.Join(root, "repo-a")
	idx := &corralmcp.Index{
		Root: root,
		Repos: []corralmcp.RepoEntry{
			{Name: "repo-a", RelPath: "repo-a", Path: repoADir},
		},
	}
	worktreeScan = func(string) (*corralmcp.Index, error) { return idx, nil }

	// 1. Scan error
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return nil, errors.New("simulated scan error")
	}
	if err := worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"repo-a", "/some/path"}); err == nil {
		t.Fatal("expected scan error, got nil")
	}
	worktreeScan = func(string) (*corralmcp.Index, error) { return idx, nil }

	// 2. Non-existent repo error
	if err := worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"ghost", "/some/path"}); err == nil {
		t.Fatal("expected ghost repo error, got nil")
	}

	// 3. Remove error (e.g. uncommitted changes without force)
	worktreeRemoveOp = func(ctx context.Context, dir, path string, force bool) error {
		if !force {
			return errors.New("refusing to remove worktree: uncommitted changes")
		}
		return nil
	}
	resetWorktreeFlags()
	if err := worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"repo-a", "/dirty/path"}); err == nil {
		t.Fatal("expected error without force, got nil")
	}

	// 4. Successful remove with force in text mode
	var pruned bool
	worktreePruneOp = func(ctx context.Context, dir string) error {
		pruned = true
		return nil
	}
	worktreeRemoveOp = func(ctx context.Context, dir, path string, force bool) error {
		return nil
	}
	resetWorktreeFlags()
	worktreeForce = true
	var runErr error
	out := captureStdout(t, func() {
		runErr = worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"repo-a", "/clean/path"})
	})
	if runErr != nil {
		t.Fatalf("unexpected remove error: %v", runErr)
	}
	if !strings.Contains(out, "Removed worktree: /clean/path") {
		t.Fatalf("unexpected remove output: %s", out)
	}
	if !pruned {
		t.Fatal("expected worktreePruneOp to be called")
	}

	// 5. Successful remove in JSON mode
	resetWorktreeFlags()
	worktreeJSON = true
	out = captureStdout(t, func() {
		runErr = worktreeRemoveCmd.RunE(worktreeRemoveCmd, []string{"repo-a", "/clean/path"})
	})
	if runErr != nil {
		t.Fatalf("unexpected remove error in json: %v", runErr)
	}
	var removeRes WorktreeRemoveResult
	if err := json.Unmarshal([]byte(out), &removeRes); err != nil {
		t.Fatalf("failed to decode JSON result: %v\nOutput: %s", err, out)
	}
	if removeRes.Repo != "repo-a" || removeRes.Result != "removed" {
		t.Fatalf("unexpected remove result: %+v", removeRes)
	}
}

func TestIsTemporaryPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{filepath.Join(os.TempDir(), "wt-1"), true},
		{"/tmp/scratch/wt", true},
		{"/private/tmp/scratchpad/wt", true},
		{"/Users/seb/code/repo/.git/corral-worktrees/wt-123", true},
		{"/Users/seb/code/repo/scratchpad/branch-wt", true},
		{"/Users/seb/code/repo", false},
		{"/home/user/worktrees/feature", false},
	}
	for _, tc := range cases {
		if got := isTemporaryPath(tc.path); got != tc.want {
			t.Errorf("isTemporaryPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestWorktreePruneCommand(t *testing.T) {
	root := t.TempDir()
	origScan, origList, origStat, origPrune, origRemove := worktreeScan, worktreeListOp, worktreeStat, worktreePruneOp, worktreeRemoveOp
	t.Cleanup(func() {
		worktreeScan = origScan
		worktreeListOp = origList
		worktreeStat = origStat
		worktreePruneOp = origPrune
		worktreeRemoveOp = origRemove
		resetWorktreeFlags()
	})

	// 1. Scan error
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return nil, errors.New("simulated scan error")
	}
	if err := worktreePruneCmd.RunE(worktreePruneCmd, []string{root}); err == nil {
		t.Fatal("expected scan error, got nil")
	}

	// 2. Repo filter error and success
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{{Name: "alpha", Path: "/path/alpha"}}}, nil
	}
	worktreeRepoFilter = "nonexistent"
	if err := worktreePruneCmd.RunE(worktreePruneCmd, []string{root}); err == nil {
		t.Fatal("expected repo filter error, got nil")
	}

	// 3. Empty workspace text and JSON
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{}}, nil
	}
	out := captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	if !strings.Contains(out, "No repositories found.") {
		t.Fatalf("expected 'No repositories found.', got: %s", out)
	}

	worktreeJSON = true
	out = captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	var pruneRes WorktreePruneResult
	if err := json.Unmarshal([]byte(out), &pruneRes); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}

	// 4. Repositories with no stale or temporary worktrees
	resetWorktreeFlags()
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{
			{Name: "alpha", Path: "/path/alpha"},
		}}, nil
	}
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{
			{Path: "/path/alpha", Bare: false}, // main worktree, skipped
			{Path: "/path/alpha-wt", Bare: false},
		}, nil
	}
	worktreeStat = func(name string) (os.FileInfo, error) {
		return fakeFileInfo{name: "alpha-wt", isDir: true}, nil
	}
	worktreePruneTempOnly = true // /path/alpha-wt is not temp
	out = captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	if !strings.Contains(out, "No stale or temporary worktrees found.") {
		t.Fatalf("expected 'No stale or temporary worktrees found.', got: %s", out)
	}

	// 5. Repositories with list error
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return nil, errors.New("list error")
	}
	out = captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	if !strings.Contains(out, "No stale or temporary worktrees found.") {
		t.Fatalf("expected 'No stale or temporary worktrees found.', got: %s", out)
	}

	// 6. Stale (missing) and Temporary worktree in Dry-Run mode
	resetWorktreeFlags()
	worktreePruneDryRun = true
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{
			{Name: "alpha", Path: "/path/alpha"},
		}}, nil
	}
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{
			{Path: "/path/missing-wt", Branch: "feat/missing"},
			{Path: "/tmp/scratchpad/temp-wt", Branch: "feat/temp"},
		}, nil
	}
	worktreeStat = func(name string) (os.FileInfo, error) {
		if strings.Contains(name, "missing") {
			return nil, os.ErrNotExist
		}
		return fakeFileInfo{name: "temp-wt", isDir: true}, nil
	}
	out = captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	if !strings.Contains(out, "Would prune") {
		t.Fatalf("expected 'Would prune' in dry-run, got: %s", out)
	}

	// 7. Non-dry-run mode: execution of remove and prune
	resetWorktreeFlags()
	var removedPaths []string
	var prunedRepos []string
	worktreeRemoveOp = func(ctx context.Context, dir, path string, force bool) error {
		removedPaths = append(removedPaths, path)
		return nil
	}
	worktreePruneOp = func(ctx context.Context, dir string) error {
		prunedRepos = append(prunedRepos, dir)
		return nil
	}
	worktreeListOp = func(ctx context.Context, dir string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{
			{Path: "/path/missing-wt", Branch: "feat/missing"},
			{Path: "/tmp/scratchpad/temp-wt", Branch: "feat/temp"},
			{Path: "/path/normal-wt", Branch: "feat/normal"},
		}, nil
	}
	worktreeStat = func(name string) (os.FileInfo, error) {
		if strings.Contains(name, "missing") {
			return nil, os.ErrNotExist
		}
		return fakeFileInfo{name: "wt", isDir: true}, nil
	}
	worktreeRepoFilter = "alpha"
	out = captureStdout(t, func() {
		_ = worktreePruneCmd.RunE(worktreePruneCmd, []string{root})
	})
	if !strings.Contains(out, "Pruned") || !strings.Contains(out, "Summary:") {
		t.Fatalf("expected Pruned summary, got: %s", out)
	}
	if len(removedPaths) != 1 || !strings.Contains(removedPaths[0], "temp-wt") {
		t.Fatalf("expected temp-wt to be removed, got: %v", removedPaths)
	}
	if len(prunedRepos) != 1 || prunedRepos[0] != "/path/alpha" {
		t.Fatalf("expected alpha to be pruned, got: %v", prunedRepos)
	}
}

// TestWorktreePruneReportsOnlyWhatItDoes pins the report to the actions
// taken. A linked worktree that is neither missing nor temporary is never
// touched, so it must not be listed as pruned; a removal git refuses is
// reported as refused, with git's reason, and fails the command.
func TestWorktreePruneReportsOnlyWhatItDoes(t *testing.T) {
	root := t.TempDir()
	origScan, origList, origStat, origPrune, origRemove := worktreeScan, worktreeListOp, worktreeStat, worktreePruneOp, worktreeRemoveOp
	t.Cleanup(func() {
		worktreeScan, worktreeListOp, worktreeStat, worktreePruneOp, worktreeRemoveOp = origScan, origList, origStat, origPrune, origRemove
		resetWorktreeFlags()
	})
	worktreeScan = func(string) (*corralmcp.Index, error) {
		return &corralmcp.Index{Root: root, Repos: []corralmcp.RepoEntry{{Name: "alpha", Path: "/path/alpha"}}}, nil
	}
	worktreeListOp = func(context.Context, string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{
			{Path: "/path/alpha", Branch: "main"},
			{Path: "/path/missing-wt", Branch: "gone"},
			{Path: "/tmp/scratchpad/clean-wt", Branch: "clean"},
			{Path: "/tmp/scratchpad/dirty-wt", Branch: "dirty"},
			{Path: "/path/checkout-wt", Branch: "work"},
		}, nil
	}
	worktreeStat = func(name string) (os.FileInfo, error) {
		if strings.Contains(name, "missing") {
			return nil, os.ErrNotExist
		}
		return fakeFileInfo{name: "wt", isDir: true}, nil
	}
	var removed []string
	worktreeRemoveOp = func(_ context.Context, _, path string, _ bool) error {
		if strings.Contains(path, "dirty") {
			return errors.New("contains modified or untracked files, use --force to delete it")
		}
		removed = append(removed, path)
		return nil
	}
	pruneErr := error(nil)
	worktreePruneOp = func(context.Context, string) error { return pruneErr }

	run := func() (string, error) {
		var err error
		out := captureStdout(t, func() { err = worktreePruneCmd.RunE(worktreePruneCmd, []string{root}) })
		return out, err
	}

	// Dry run: only the missing and temporary worktrees are candidates.
	resetWorktreeFlags()
	worktreePruneDryRun = true
	out, err := run()
	if err != nil || strings.Contains(out, "checkout-wt") || !strings.Contains(out, "Summary: 4 checked, 3 would prune") {
		t.Fatalf("dry run listed a worktree it would not touch (err %v):\n%s", err, out)
	}

	// Real run: one pruned, one removed, one refused, the checkout untouched.
	resetWorktreeFlags()
	out, err = run()
	if err == nil {
		t.Fatalf("a refused removal did not fail the command:\n%s", out)
	}
	for _, want := range []string{
		"Pruned /path/missing-wt", "Pruned /tmp/scratchpad/clean-wt",
		"Refused /tmp/scratchpad/dirty-wt", "use --force",
		"Summary: 4 checked, 2 pruned, 1 refused",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "checkout-wt") || strings.Contains(out, "Pruned /tmp/scratchpad/dirty-wt") {
		t.Errorf("reported an action not taken:\n%s", out)
	}
	if len(removed) != 1 || removed[0] != "/tmp/scratchpad/clean-wt" {
		t.Errorf("removed %v, want only the clean temporary worktree", removed)
	}

	// JSON carries the same outcome.
	resetWorktreeFlags()
	worktreeJSON = true
	out, err = run()
	var res WorktreePruneResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil || err == nil {
		t.Fatalf("json %v, err %v:\n%s", jerr, err, out)
	}
	if res.TotalChecked != 4 || res.TotalPruned != 2 || res.TotalRefused != 1 || len(res.Worktrees) != 3 {
		t.Errorf("json result %+v", res)
	}
	if err.Error() != "worktree prune: git refused 1 of 3 worktree(s)" {
		t.Errorf("refusal error %q does not count what was attempted", err)
	}

	// A failed `git worktree prune` leaves the missing worktree registered.
	resetWorktreeFlags()
	pruneErr = errors.New("cannot lock")
	out, err = run()
	if err == nil || !strings.Contains(out, "Refused /path/missing-wt") || !strings.Contains(out, "cannot lock") {
		t.Errorf("a failed metadata prune was reported as done (err %v):\n%s", err, out)
	}
	pruneErr = nil

	// --temp-only leaves the missing, non-temporary worktree alone too.
	resetWorktreeFlags()
	worktreePruneTempOnly = true
	worktreePruneDryRun = true
	out, _ = run()
	if strings.Contains(out, "missing-wt") || !strings.Contains(out, "2 would prune") {
		t.Errorf("--temp-only listed a non-temporary worktree:\n%s", out)
	}

	// A repository with no candidate is left alone: git worktree prune is
	// not run on it at all.
	resetWorktreeFlags()
	worktreeListOp = func(context.Context, string) ([]git.WorktreeInfo, error) {
		return []git.WorktreeInfo{{Path: "/path/alpha", Branch: "main"}, {Path: "/path/checkout-wt", Branch: "work"}}, nil
	}
	pruned := 0
	worktreePruneOp = func(context.Context, string) error { pruned++; return nil }
	if out, err = run(); err != nil || pruned != 0 || !strings.Contains(out, "No stale or temporary worktrees found.") {
		t.Errorf("ran git worktree prune %d time(s) with nothing to prune (err %v):\n%s", pruned, err, out)
	}
}
