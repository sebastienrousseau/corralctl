// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// agentWorktreeDir is where corral keeps agents' linked worktrees, inside
// the clone, so that deleting the clone deletes them.
const agentWorktreeDir = "corral-worktrees"

// linkedCheckout is a linked worktree whose files are on disk.
type linkedCheckout struct {
	admin  string // its directory under .git/worktrees
	path   string // where its files are now
	inside bool   // under the clone's own agentWorktreeDir
}

// status runs `git status` on the checkout. It names both directories
// itself: git records absolute paths in each, and both are stale once the
// clone has been renamed.
func (c linkedCheckout) status(ctx context.Context, args ...string) (string, error) {
	return runGitOutput(ctx, c.admin, append([]string{
		"--git-dir=" + c.admin, "--work-tree=" + c.path, "status", "--porcelain",
	}, args...)...)
}

// readDirIfAny lists dir, and nothing when there is no such directory.
// Whether there is one is asked first: Windows gives "not found" for a file
// that stands where the directory belongs, which must not pass for empty.
func readDirIfAny(dir string) ([]fs.DirEntry, error) {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return os.ReadDir(dir)
}

// linkedCheckouts finds the linked worktrees of the clone at targetDir. One
// that lived inside the clone is looked for inside it, wherever git recorded
// it, so a clone that was moved, or renamed aside to be deleted, still
// answers for the work in it. A checkout inside that git has no record of is
// an error: nothing can say what it holds.
func linkedCheckouts(targetDir string) ([]linkedCheckout, error) {
	targetDir = cleanAbs(targetDir)
	if !isMainClone(targetDir) {
		return nil, nil
	}
	admins := filepath.Join(targetDir, ".git", "worktrees")
	entries, err := readDirIfAny(admins)
	if err != nil {
		return nil, err
	}
	var found []linkedCheckout
	known := map[string]bool{}
	for _, e := range entries {
		c := linkedCheckout{admin: filepath.Join(admins, e.Name())}
		// Without its record, a checkout inside is reported below, and one
		// outside is not at stake.
		data, err := os.ReadFile(filepath.Join(c.admin, "gitdir")) // #nosec G304 -- inside the clone's own .git
		if err != nil {
			continue
		}
		recorded := filepath.Dir(resolveFrom(c.admin, filepath.FromSlash(strings.TrimSpace(string(data)))))
		c.path, c.inside = locateCheckout(targetDir, recorded)
		if _, err := os.Stat(c.path); err != nil { // #nosec G703 -- read-only stat of a recorded worktree path
			continue
		}
		known[c.path] = true
		found = append(found, c)
	}
	return found, unrecordedCheckout(filepath.Join(targetDir, ".git", agentWorktreeDir), known)
}

// locateCheckout is where a worktree recorded at path is now: inside
// targetDir if it was made in a clone's agentWorktreeDir, else at path.
func locateCheckout(targetDir, path string) (now string, inside bool) {
	marker := string(filepath.Separator) + filepath.Join(".git", agentWorktreeDir) + string(filepath.Separator)
	if i := strings.LastIndex(path, marker); i >= 0 {
		here := filepath.Join(targetDir, path[i:])
		if _, err := os.Stat(here); err == nil { // #nosec G703 -- read-only stat inside the clone
			return here, true
		}
	}
	return path, false
}

// unrecordedCheckout returns an error naming a checkout under dir that is
// not in known.
func unrecordedCheckout(dir string, known map[string]bool) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if _, err := os.Lstat(filepath.Join(path, ".git")); err != nil && !known[path] {
			return nil // a directory above checkouts, not one of them
		}
		if !known[path] {
			return fmt.Errorf("%s is a checkout the repository has no record of", path)
		}
		return filepath.SkipDir
	})
}

// worktreesHoldWork reports a linked worktree of the clone at targetDir with
// uncommitted changes. `git status` in the clone does not look at them.
// Their commits need no check here: `rev-list --all` counts the HEAD of
// every worktree. It fails closed.
func worktreesHoldWork(ctx context.Context, targetDir string) (bool, string) {
	checkouts, err := linkedCheckouts(targetDir)
	if err != nil {
		return true, "unable to inspect linked worktrees: " + err.Error()
	}
	for _, c := range checkouts {
		out, err := c.status(ctx)
		if err != nil {
			return true, fmt.Sprintf("linked worktree %s: cannot inspect working tree: %v", c.path, err)
		}
		if strings.TrimSpace(out) != "" {
			return true, "linked worktree " + c.path + ": working tree has local changes"
		}
	}
	return false, ""
}

// worktreesHoldIgnored reports gitignored files in the linked worktrees
// that would be deleted with the clone at targetDir. It fails closed.
func worktreesHoldIgnored(ctx context.Context, targetDir string) (bool, string) {
	checkouts, err := linkedCheckouts(targetDir)
	if err != nil {
		return true, "unable to inspect linked worktrees: " + err.Error()
	}
	for _, c := range checkouts {
		if !c.inside {
			continue
		}
		out, err := c.status(ctx, "--ignored=matching")
		if err != nil {
			return true, fmt.Sprintf("linked worktree %s: cannot inspect ignored files: %v", c.path, err)
		}
		if detail := describeIgnored(out); detail != "" {
			return true, "linked worktree " + c.path + ": " + detail
		}
	}
	return false, ""
}
