// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"path/filepath"
	"strings"

	gitutil "github.com/sebastienrousseau/corralctl/internal/git"
	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
)

// parseExcludePatterns parses a comma-separated list of exclusion patterns,
// returning normalized, non-empty pattern strings.
func parseExcludePatterns(csv string) []string {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	parts := strings.Split(csv, ",")
	var result []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// isRepoExcluded reports whether repo matches any pattern in patterns by name,
// relative path, directory substring, or glob expression.
func isRepoExcluded(repo corralmcp.RepoEntry, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	slashPath := filepath.ToSlash(repo.Path)
	slashRel := filepath.ToSlash(repo.RelPath)
	for _, pattern := range patterns {
		if repoMatchesPattern(repo.Name, slashPath, slashRel, pattern) {
			return true
		}
	}
	return false
}

// repoMatchesPattern reports whether one exclusion pattern matches a repo,
// trying name, relative path, path component, then glob, in that order.
func repoMatchesPattern(name, slashPath, slashRel, pattern string) bool {
	if name == pattern {
		return true
	}
	if relPathMatches(slashRel, pattern) {
		return true
	}
	if strings.Contains(slashPath, "/"+pattern+"/") || strings.HasSuffix(slashPath, "/"+pattern) {
		return true
	}
	matched, err := filepath.Match(pattern, name)
	return err == nil && matched
}

// relPathMatches reports whether a non-empty relative path equals pattern,
// starts with it as a directory, or ends with it as a component.
func relPathMatches(slashRel, pattern string) bool {
	if slashRel == "" {
		return false
	}
	return slashRel == pattern || strings.HasPrefix(slashRel, pattern+"/") || strings.HasSuffix(slashRel, "/"+pattern)
}

// inspectRepoHygiene audits local working-tree changes and unpublished work for repo,
// appending discovered issues to report.
func inspectRepoHygiene(ctx context.Context, repo corralmcp.RepoEntry, report *DoctorReport) {
	dirty, detail := doctorHasLocalChanges(ctx, repo.Path)
	if dirty {
		report.DirtyRepos = append(report.DirtyRepos, DoctorRepoIssue{
			Name:   repo.Name,
			Path:   repo.Path,
			Detail: detail,
		})
	}

	unpushed, unpushedDetail := doctorHasUnpublishedWork(ctx, repo.Path)
	if unpushed && !dirty {
		report.UnpushedRepos = append(report.UnpushedRepos, DoctorRepoIssue{
			Name:   repo.Name,
			Path:   repo.Path,
			Detail: unpushedDetail,
		})
	}
}

// inspectRepoWorktrees inspects linked worktrees for repo, recording active and stale
// worktrees in report, and optionally pruning stale worktrees when prune is true.
func inspectRepoWorktrees(ctx context.Context, repo corralmcp.RepoEntry, report *DoctorReport, prune bool) {
	wtList, err := doctorListWorktrees(ctx, repo.Path)
	if err != nil {
		return
	}
	repoPruned := false
	for _, wt := range wtList {
		if wt.Bare || wt.Path == repo.Path {
			continue
		}
		if inspectLinkedWorktree(ctx, repo, wt, report, prune) {
			repoPruned = true
		}
	}
	if repoPruned && prune {
		_ = doctorPruneOp(ctx, repo.Path)
	}
}

// inspectLinkedWorktree records one linked worktree in report, removing it
// first when it is stale, prune is set, and it still exists in a temporary
// location. It reports whether the worktree counted as pruned.
func inspectLinkedWorktree(ctx context.Context, repo corralmcp.RepoEntry, wt gitutil.WorktreeInfo, report *DoctorReport, prune bool) bool {
	entry := DoctorWorktreeEntry{
		Repo:   repo.Name,
		Path:   wt.Path,
		Branch: wt.Branch,
		Commit: wt.Commit,
	}
	_, statErr := doctorStat(wt.Path)
	isMissing := statErr != nil
	isTemp := isTemporaryPath(wt.Path)
	pruned := false
	if isMissing || isTemp {
		entry.Stale = true
		entry.Reason = staleWorktreeReason(isMissing)
		if prune {
			if isTemp && !isMissing {
				_ = doctorRemoveWorktreeOp(ctx, repo.Path, wt.Path, true)
			}
			pruned = true
			report.PrunedWorktrees++
		}
	}
	report.Worktrees = append(report.Worktrees, entry)
	return pruned
}

// staleWorktreeReason explains why a worktree is stale.
func staleWorktreeReason(isMissing bool) string {
	if isMissing {
		return "path does not exist on disk"
	}
	return "ephemeral scratchpad location"
}
