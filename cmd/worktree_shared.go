// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"errors"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/git"
	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
)

var (
	sharedCloneCreateOp = git.CreateSharedClone
	sharedCloneRemoveOp = git.RemoveSharedClone
	sharedCloneListOp   = git.ListSharedClones
)

// sharedCloneEntries lists the shared clones of one repository.
func sharedCloneEntries(ctx context.Context, repo corralmcp.RepoEntry) []WorktreeEntry {
	paths, err := sharedCloneListOp(repo.Path)
	if err != nil {
		diag.Warnf("cannot list the shared clones of %s: %v", repo.Name, err)
		return nil
	}
	entries := make([]WorktreeEntry, 0, len(paths))
	for _, path := range paths {
		// Empty for a detached HEAD, as for a worktree.
		branch, _ := git.CurrentBranch(ctx, path)
		entries = append(entries, WorktreeEntry{
			Repo: repo.Name, Path: path, Branch: branch, Isolation: string(git.IsolationShared),
		})
	}
	return entries
}

// createSharedClone makes a shared clone of repo on a new branch.
func createSharedClone(ctx context.Context, repo *corralmcp.RepoEntry, branch string) error {
	if branch == "" {
		return errors.New("--isolation shared needs a branch name")
	}
	if worktreePathFlag != "" {
		return errors.New("--path cannot be used with --isolation shared: the clone borrows the " +
			"repository's objects, so it is kept inside the repository")
	}
	path, err := sharedCloneCreateOp(ctx, repo.Path, branch)
	if err != nil {
		return err
	}
	return reportWorktreeCreated(WorktreeCreateResult{
		Repo: repo.Name, Branch: branch, Path: path,
		Result: "created", Isolation: string(git.IsolationShared),
	})
}
