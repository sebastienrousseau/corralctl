// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/sanitize"
)

// handleCreateWorktree creates an isolated checkout: a linked worktree under
// .git/corral-worktrees/<branch>, or a shared clone under .git/corral-clones.
func (s *Server) handleCreateWorktree(ctx context.Context, _ *mcp.CallToolRequest, in createWorktreeInput) (*mcp.CallToolResult, MutationOutput, error) {
	if in.Repo == "" {
		return nil, MutationOutput{}, fmt.Errorf("repo is required")
	}
	branch, err := cleanBranch(in.Branch)
	if err != nil {
		return nil, MutationOutput{}, err
	}
	isolation, err := git.ParseIsolation(in.Isolation)
	if err != nil {
		return nil, MutationOutput{}, err
	}
	repo, safeRepo, err := s.resolveMutationRepo(in.Repo)
	if err != nil {
		return nil, MutationOutput{}, err
	}
	if isolation == git.IsolationShared {
		return s.sharedMutation("corral_create_worktree", "created", repo, git.SharedClonePath(safeRepo, branch),
			map[string]any{"repo": in.Repo, "branch": branch, "isolation": in.Isolation},
			func() error {
				_, err := gitCreateShared(ctx, safeRepo, branch)
				return err
			})
	}
	return s.createLinkedWorktree(ctx, repo, safeRepo, branch, in)
}

// createLinkedWorktree is corral_create_worktree with the default isolation.
func (s *Server) createLinkedWorktree(ctx context.Context, repo *RepoEntry, safeRepo, branch string, in createWorktreeInput) (*mcp.CallToolResult, MutationOutput, error) {
	worktreeDir := filepath.Join(safeRepo, ".git", "corral-worktrees", filepath.FromSlash(filepath.Clean(branch)))
	if _, err := statMutation(worktreeDir); err == nil {
		return nil, MutationOutput{}, fmt.Errorf("worktree already exists at %s", worktreeDir)
	}

	rec := AuditRecord{
		Tool:   "corral_create_worktree",
		Target: worktreeDir,
		Args:   map[string]any{"repo": in.Repo, "branch": branch},
	}
	rec, err := s.beginMutation(rec)
	if err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit intent failed: %w", err)
	}

	if err := mkdirMutation(filepath.Dir(worktreeDir), 0o750); err != nil {
		return nil, MutationOutput{}, s.failMutation(rec, "create worktree parent: ", err)
	}
	if createErr := gitCreateWorktree(ctx, safeRepo, worktreeDir, branch); createErr != nil {
		return nil, MutationOutput{}, s.failMutation(rec, "", createErr)
	}

	if err := s.completeMutation(rec, "ok", ""); err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit completion failed: %w", err)
	}
	out := MutationOutput{
		Tool:   "corral_create_worktree",
		Repo:   repo.RelPath,
		Target: worktreeDir,
		Result: "created",
	}
	return jsonResult(out), out, nil
}

// sharedMutation audits and runs one operation on the shared clone at
// target.
func (s *Server) sharedMutation(tool, done string, repo *RepoEntry, target string, args map[string]any, run func() error) (*mcp.CallToolResult, MutationOutput, error) {
	rec, err := s.beginMutation(AuditRecord{Tool: tool, Target: target, Args: args})
	if err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit intent failed: %w", err)
	}
	if err := run(); err != nil {
		return nil, MutationOutput{}, s.failMutation(rec, "", err)
	}
	if err := s.completeMutation(rec, "ok", ""); err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit completion failed: %w", err)
	}
	out := MutationOutput{Tool: tool, Repo: repo.RelPath, Target: target, Result: done}
	return jsonResult(out), out, nil
}

// sharedReleaseTarget returns the shared clone a release request names, if
// it names one. A branch that has both is the worktree, which is what the
// request meant before shared clones existed; the clone's path selects it.
func sharedReleaseTarget(safeRepo string, in releaseWorktreeInput) (string, bool) {
	path := in.Path
	if in.Branch != "" {
		branch, err := cleanBranch(in.Branch)
		if err != nil {
			return "", false
		}
		worktree := filepath.Join(safeRepo, ".git", "corral-worktrees", filepath.FromSlash(filepath.Clean(branch)))
		if _, err := statMutation(worktree); err == nil {
			return "", false
		}
		path = git.SharedClonePath(safeRepo, branch)
	}
	return path, git.IsSharedClone(safeRepo, path)
}

// cleanBranch trims a requested branch name and refuses one that is empty,
// could be read as a git option, or could climb out of the worktree
// directory.
func cleanBranch(raw string) (string, error) {
	branch := strings.TrimSpace(raw)
	if branch == "" || strings.HasPrefix(branch, "-") || strings.Contains(branch, "..") {
		return "", fmt.Errorf("invalid branch name %q", raw)
	}
	return branch, nil
}

// handleReleaseWorktree removes an agent worktree and prunes worktree metadata.
func (s *Server) handleReleaseWorktree(ctx context.Context, _ *mcp.CallToolRequest, in releaseWorktreeInput) (*mcp.CallToolResult, MutationOutput, error) {
	if in.Repo == "" {
		return nil, MutationOutput{}, fmt.Errorf("repo is required")
	}
	repo, safeRepo, err := s.resolveMutationRepo(in.Repo)
	if err != nil {
		return nil, MutationOutput{}, err
	}
	if shared, ok := sharedReleaseTarget(safeRepo, in); ok {
		return s.sharedMutation("corral_release_worktree", "released", repo, shared,
			map[string]any{"repo": in.Repo, "branch": in.Branch, "force": in.Force},
			func() error { return gitRemoveShared(ctx, safeRepo, shared, in.Force) })
	}
	targetWorktree, err := releaseTarget(safeRepo, in)
	if err != nil {
		return nil, MutationOutput{}, err
	}

	rec := AuditRecord{
		Tool:   "corral_release_worktree",
		Target: targetWorktree,
		Args:   map[string]any{"repo": in.Repo, "branch": in.Branch, "force": in.Force},
	}
	rec, err = s.beginMutation(rec)
	if err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit intent failed: %w", err)
	}

	if !in.Force {
		if err := s.refuseDirtyWorktree(ctx, rec, targetWorktree); err != nil {
			return nil, MutationOutput{}, err
		}
	}

	if removeErr := gitRemoveWorktree(ctx, safeRepo, targetWorktree, in.Force); removeErr != nil {
		return nil, MutationOutput{}, s.failMutation(rec, "", removeErr)
	}
	_ = gitPruneWorktrees(ctx, safeRepo)

	if err := s.completeMutation(rec, "ok", ""); err != nil {
		return nil, MutationOutput{}, fmt.Errorf("audit completion failed: %w", err)
	}
	out := MutationOutput{
		Tool:   "corral_release_worktree",
		Repo:   repo.RelPath,
		Target: targetWorktree,
		Result: "released",
	}
	return jsonResult(out), out, nil
}

// releaseTarget resolves the worktree corral_release_worktree is asked to
// remove, by branch or by path, and refuses one outside the agent
// worktree directory of safeRepo.
func releaseTarget(safeRepo string, in releaseWorktreeInput) (string, error) {
	allowedBase := filepath.Join(safeRepo, ".git", "corral-worktrees")
	targetWorktree, err := requestedWorktree(allowedBase, in)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(allowedBase, targetWorktree)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return "", fmt.Errorf("worktree path %q is not inside %s", targetWorktree, allowedBase)
	}
	return targetWorktree, nil
}

// requestedWorktree returns the worktree path in names: its branch under
// allowedBase when a branch is given, else its cleaned path.
func requestedWorktree(allowedBase string, in releaseWorktreeInput) (string, error) {
	if in.Branch != "" {
		branch, err := cleanBranch(in.Branch)
		if err != nil {
			return "", err
		}
		return filepath.Join(allowedBase, filepath.FromSlash(filepath.Clean(branch))), nil
	}
	if in.Path != "" {
		return filepath.Clean(in.Path), nil
	}
	return "", fmt.Errorf("either branch or path must be specified")
}

// refuseDirtyWorktree audits and returns a refusal when the worktree at
// path has local changes, and returns nil when it is clean.
func (s *Server) refuseDirtyWorktree(ctx context.Context, rec AuditRecord, path string) error {
	hasChanges, reason := hasLocalChanges(ctx, path)
	if !hasChanges {
		return nil
	}
	msg := fmt.Sprintf("refusing to release dirty worktree: %s (pass force=true to override)", reason)
	if auditErr := s.auditRefusal(rec, msg); auditErr != nil {
		return fmt.Errorf("%s; audit refusal failed: %w", msg, auditErr)
	}
	return fmt.Errorf("%s", msg)
}

// pruneWorktreesInput is the argument set for corral_prune_worktrees.
type pruneWorktreesInput struct {
	Repo     string `json:"repo,omitempty" jsonschema:"Filter pruning to a specific repository name or relative path."`
	DryRun   bool   `json:"dry_run,omitempty" jsonschema:"When true, reports which worktrees would be pruned without removing them."`
	TempOnly bool   `json:"temp_only,omitempty" jsonschema:"When true, only prune worktrees located in temporary or scratchpad paths."`
	Force    bool   `json:"force,omitempty" jsonschema:"When true, force remove worktrees even if local modifications exist."`
}

// WorktreePrunedItem describes one worktree cleaned up by corral_prune_worktrees.
type WorktreePrunedItem struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	Reason string `json:"reason"`
	Pruned bool   `json:"pruned"`
}

// PruneWorktreesOutput is the structured content returned by corral_prune_worktrees.
type PruneWorktreesOutput struct {
	// TotalChecked counts linked worktrees examined; each repository's
	// main checkout is not one.
	TotalChecked int                  `json:"total_checked"`
	PrunedCount  int                  `json:"pruned_count"`
	DryRun       bool                 `json:"dry_run"`
	Pruned       []WorktreePrunedItem `json:"pruned"`
}

func isTempWorktreePath(p string) bool {
	slashPath := filepath.ToSlash(p)
	tmp := filepath.ToSlash(os.TempDir())
	if strings.HasPrefix(slashPath, tmp) || strings.HasPrefix(slashPath, "/tmp/") || strings.HasPrefix(slashPath, "/private/tmp/") {
		return true
	}
	return strings.Contains(slashPath, ".git/corral-worktrees") || strings.Contains(slashPath, "scratchpad")
}

func (s *Server) handlePruneWorktrees(ctx context.Context, _ *mcp.CallToolRequest, in pruneWorktreesInput) (*mcp.CallToolResult, PruneWorktreesOutput, error) {
	idx, err := s.scan()
	if err != nil {
		return nil, PruneWorktreesOutput{}, fmt.Errorf("scan workspace: %w", err)
	}

	targets := idx.Repos
	if in.Repo != "" {
		match, findErr := idx.Find(in.Repo)
		if findErr != nil {
			return nil, PruneWorktreesOutput{}, fmt.Errorf("%w", findErr)
		}
		targets = []RepoEntry{*match}
	}

	rec := AuditRecord{
		Tool:   "corral_prune_worktrees",
		Target: s.opts.Root,
		Args:   map[string]any{"repo": in.Repo, "dry_run": in.DryRun, "temp_only": in.TempOnly, "force": in.Force},
	}
	rec, err = s.beginMutation(rec)
	if err != nil {
		return nil, PruneWorktreesOutput{}, fmt.Errorf("audit intent failed: %w", err)
	}

	output := PruneWorktreesOutput{
		DryRun: in.DryRun,
		Pruned: []WorktreePrunedItem{},
	}
	for _, repo := range targets {
		pruneRepoWorktrees(ctx, idx, repo, in, &output)
	}

	if err := s.completeMutation(rec, "ok", ""); err != nil {
		return nil, PruneWorktreesOutput{}, fmt.Errorf("audit completion failed: %w", err)
	}
	return jsonResult(output), output, nil
}

// pruneRepoWorktrees checks every linked worktree of one repository and
// prunes, or in a dry run reports, each one in scope. A repository that
// cannot be sandboxed or listed is skipped.
func pruneRepoWorktrees(ctx context.Context, idx *Index, repo RepoEntry, in pruneWorktreesInput, out *PruneWorktreesOutput) {
	safeRepo, safeErr := idx.SafeMutationPath(repo.Path)
	if safeErr != nil {
		return
	}
	wts, listErr := gitListWorktrees(ctx, safeRepo)
	if listErr != nil {
		return
	}
	for _, wt := range wts {
		// The main checkout and a bare entry are never candidates, so they
		// are not counted as checked, as `corralctl worktree prune` counts.
		if wt.Bare || wt.Path == safeRepo || wt.Path == repo.Path {
			continue
		}
		out.TotalChecked++
		pruneWorktree(ctx, safeRepo, repo.Name, wt, in, out)
	}
}

// pruneWorktree prunes, or in a dry run reports, one linked worktree of
// the repository at safeRepo, recording the outcome in out. Only a stale
// worktree (its path is gone) or a temporary one is in scope: any other
// linked worktree is a checkout someone uses, ignored files and all, and
// is left alone and unlisted. With in.TempOnly, a stale one outside a
// temporary path is left alone too.
func pruneWorktree(ctx context.Context, safeRepo, repoName string, wt git.WorktreeInfo, in pruneWorktreesInput, out *PruneWorktreesOutput) {
	_, statErr := statPath(wt.Path)
	isMissing := statErr != nil
	reason, ok := pruneReason(isMissing, isTempWorktreePath(wt.Path), in.TempOnly)
	if !ok {
		return
	}

	item := WorktreePrunedItem{
		Repo:   repoName,
		Path:   sanitize.Untrusted(wt.Path, 1024),
		Branch: wt.Branch,
		Reason: reason,
	}
	if in.DryRun {
		out.Pruned = append(out.Pruned, item)
		out.PrunedCount++
		return
	}
	if err := pruneOne(ctx, safeRepo, wt.Path, isMissing, in.Force); err != nil {
		item.Reason = fmt.Sprintf("failed to remove: %v", err)
		out.Pruned = append(out.Pruned, item)
		return
	}
	item.Pruned = true
	out.Pruned = append(out.Pruned, item)
	out.PrunedCount++
}

// pruneOne removes a temporary worktree that still exists, then drops
// stale registrations. A missing worktree is only gone once that prune
// succeeds, so its error is the worktree's.
func pruneOne(ctx context.Context, safeRepo, path string, isMissing, force bool) error {
	if !isMissing {
		if err := gitRemoveWorktree(ctx, safeRepo, path, force); err != nil {
			return err
		}
	}
	err := gitPruneWorktrees(ctx, safeRepo)
	if isMissing {
		return err
	}
	return nil
}

// pruneReason says why a worktree is in scope for pruning, or reports
// false for one that is not: a linked worktree at an ordinary path that
// exists, or with tempOnly any worktree outside a temporary path.
func pruneReason(isMissing, isTemp, tempOnly bool) (string, bool) {
	switch {
	case tempOnly && !isTemp:
		return "", false
	case isMissing:
		return "stale worktree (path missing on disk)", true
	case isTemp:
		return "temporary worktree path", true
	default:
		return "", false
	}
}
