// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CreateWorktree creates a new linked Git worktree for targetDir at worktreePath.
// If branch is non-empty, a new branch with that name is created.
func CreateWorktree(ctx context.Context, targetDir, worktreePath, branch string) error {
	branch = strings.TrimSpace(branch)
	if strings.HasPrefix(branch, "-") {
		return fmt.Errorf("invalid branch name %q", branch)
	}
	worktreePath = filepath.Clean(worktreePath)
	if strings.HasPrefix(worktreePath, "-") {
		return fmt.Errorf("invalid worktree path %q", worktreePath)
	}
	args := []string{"worktree", "add"}
	if branch != "" {
		args = append(args, "-b", branch)
	}
	args = append(args, "--", worktreePath)
	_, err := runGitOutput(ctx, targetDir, args...)
	return err
}

// RemoveWorktree deletes a linked Git worktree. When force is false, it refuses
// if the worktree contains uncommitted or untracked changes.
func RemoveWorktree(ctx context.Context, targetDir, worktreePath string, force bool) error {
	worktreePath = filepath.Clean(worktreePath)
	if strings.HasPrefix(worktreePath, "-") {
		return fmt.Errorf("invalid worktree path %q", worktreePath)
	}
	if !force {
		if hasChanges, reason := HasLocalChanges(ctx, worktreePath); hasChanges {
			return fmt.Errorf("refusing to remove worktree: %s", reason)
		}
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, "--", worktreePath)
	_, err := runGitOutput(ctx, targetDir, args...)
	return err
}

// PruneWorktrees cleans up stale worktree administrative metadata in targetDir.
func PruneWorktrees(ctx context.Context, targetDir string) error {
	_, err := runGitOutput(ctx, targetDir, "worktree", "prune")
	return err
}

// WorktreeInfo describes one linked or main Git worktree.
type WorktreeInfo struct {
	Path   string `json:"path"`
	Commit string `json:"commit,omitempty"`
	Branch string `json:"branch,omitempty"`
	Bare   bool   `json:"bare,omitempty"`
}

// ListWorktrees lists all active linked and main Git worktrees for targetDir.
func ListWorktrees(ctx context.Context, targetDir string) ([]WorktreeInfo, error) {
	out, err := runGitOutput(ctx, targetDir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return parseWorktreeListPorcelain(out), nil
}

func parseWorktreeListPorcelain(out string) []WorktreeInfo {
	var list []WorktreeInfo
	var current *WorktreeInfo

	lines := strings.Split(out, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if current != nil {
				list = append(list, *current)
				current = nil
			}
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			current = &WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")}
			continue
		}
		switch {
		case strings.HasPrefix(line, "HEAD "):
			current.Commit = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimPrefix(line, "branch ")
			current.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "bare":
			current.Bare = true
		case line == "detached":
			current.Branch = "detached"
		}
	}
	if current != nil {
		list = append(list, *current)
	}
	return list
}

// IsLinkedWorktree reports whether dir is a linked worktree of another
// repository rather than a repository of its own. A linked worktree's .git
// is a file whose gitdir line names a .git/worktrees/<name> directory, and
// that directory holds a commondir file pointing back at the main
// repository. A submodule's .git is a file too, but its gitdir (under the
// parent's .git/modules) has no commondir, so it still counts as a
// repository.
func IsLinkedWorktree(dir string) bool {
	return linkedCommonDir(dir) != ""
}

// MainCheckout is the main checkout of the repository the linked worktree at
// dir belongs to, or "" when dir is not a linked worktree. It is only
// meaningful for a repository that is not bare.
func MainCheckout(dir string) string {
	common := linkedCommonDir(dir)
	if common == "" {
		return ""
	}
	return filepath.Dir(common)
}

// linkedCommonDir is the .git directory the linked worktree at dir shares
// with its main checkout, or "" when dir is not a linked worktree.
func linkedCommonDir(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, ".git")) // #nosec G304 -- dir is a discovered workspace path
	if err != nil {
		return ""
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return ""
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}
	// Only a linked worktree's gitdir has this file; it names the .git
	// directory of the main checkout, usually as "../..".
	data, err = os.ReadFile(filepath.Join(gitdir, "commondir")) // #nosec G304 G703 -- read-only, in the gitdir the worktree names
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(data))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitdir, common)
	}
	return common
}

// RepairWorktrees re-links the linked worktrees of the repository at dir
// after a move. oldRoot and newRoot describe the move: everything that was
// under oldRoot is now at the same place under newRoot. Each worktree the
// repository records is looked for at its recorded path, or, when that path
// was under oldRoot, at its new one, and the ones found are handed to
// `git worktree repair` so both directions of each link are rewritten. A
// repository without linked worktrees, or a directory that is not a
// repository, is left alone. Empty roots mean only dir itself moved.
func RepairWorktrees(ctx context.Context, dir, oldRoot, newRoot string) error {
	entries, err := os.ReadDir(filepath.Join(dir, ".git", "worktrees"))
	if err != nil || len(entries) == 0 {
		return nil //nolint:nilerr // no worktrees directory: nothing to repair
	}
	args := []string{"worktree", "repair"}
	for _, e := range entries {
		if wt, ok := movedWorktreePath(filepath.Join(dir, ".git", "worktrees", e.Name()), oldRoot, newRoot); ok {
			args = append(args, wt)
		}
	}
	_, err = runGitOutput(ctx, dir, args...)
	return err
}

// RepairFromWorktree repairs the link between the linked worktree at dir and
// its main repository after the worktree alone was moved: git, run inside
// the worktree, rewrites the main repository's record of where it is.
func RepairFromWorktree(ctx context.Context, dir string) error {
	_, err := runGitOutput(ctx, dir, "worktree", "repair")
	return err
}

// movedWorktreePath returns where the worktree administered from adminDir
// (a .git/worktrees/<name> directory) is now, and whether it exists there.
func movedWorktreePath(adminDir, oldRoot, newRoot string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(adminDir, "gitdir")) // #nosec G304 -- inside the repository's own .git directory
	if err != nil {
		return "", false
	}
	wt := filepath.Dir(filepath.Clean(filepath.FromSlash(strings.TrimSpace(string(data)))))
	if oldRoot != "" {
		if rel, ok := relUnder(oldRoot, wt); ok {
			wt = filepath.Join(newRoot, rel)
		}
	}
	if _, err := os.Stat(wt); err != nil { // #nosec G703 -- read-only stat of a recorded worktree path
		return "", false
	}
	return wt, true
}

// relUnder returns path relative to root when path lies under root. Git
// records worktree paths with symlinks resolved (/private/var for /var on
// macOS), so the comparison is also made against root's resolved form. root
// itself has already been moved away, so its parent is what gets resolved.
func relUnder(root, path string) (string, bool) {
	for _, r := range []string{root, resolvedPath(root)} {
		rel, err := filepath.Rel(r, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel, true
		}
	}
	return "", false
}

// resolvedPath is path with symlinks in its existing parent resolved.
func resolvedPath(path string) string {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return path
	}
	return filepath.Join(parent, filepath.Base(path))
}
