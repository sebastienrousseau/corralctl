// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/syncguard"
)

// processRepo brings one repository to its desired state: relocating an
// identity-matched clone that sits at an older layout path, then syncing an
// existing clone or making a new one. Every outcome is a RepoResult; no
// error escapes to the caller.
func processRepo(ctx context.Context, owner, protocol string, doSync, dryRun bool, cloneOpts git.CloneOptions, syncOpts SyncOptions, job Job) RepoResult {
	repo := job.Repo
	targetDir := job.Target
	result := RepoResult{
		RepoName:   repo.Name,
		Target:     targetDir,
		Visibility: repo.Visibility,
		Language:   normalizeLanguage(repo.Language),
		DryRun:     dryRun,
		Protocol:   protocol,
	}
	if err := ctx.Err(); err != nil {
		result.Action = "ERROR"
		result.Message = "operation canceled"
		return result
	}

	targetDir, terminal := relocateIdentityMatch(&result, job, targetDir, dryRun)
	if terminal != nil {
		return *terminal
	}

	if !dryRun {
		if err := os.MkdirAll(filepath.Dir(targetDir), 0o750); err != nil {
			result.Action = "ERROR"
			result.Message = fmt.Sprintf("failed creating target directory: %v", err)
			return result
		}
	}

	if git.IsRepository(targetDir) {
		return processExistingClone(ctx, result, repo, targetDir, doSync, dryRun, cloneOpts, syncOpts)
	}
	if info, err := os.Stat(targetDir); err == nil && info.IsDir() {
		result.Action = "SKIP"
		result.Message = "exists but is not a git repo"
		return result
	}
	return cloneRepository(ctx, result, repo, owner, protocol, targetDir, dryRun, cloneOpts)
}

// relocateIdentityMatch moves a clone found at a previous layout path to the
// path the current layout asks for. It returns the directory subsequent
// steps should operate on, plus a terminal RepoResult when the run for this
// repository is already decided (a dry-run preview, or a failure).
func relocateIdentityMatch(result *RepoResult, job Job, targetDir string, dryRun bool) (string, *RepoResult) {
	if job.Existing == "" || filepath.Clean(job.Existing) == filepath.Clean(targetDir) {
		return targetDir, nil
	}

	targetInfo, err := statPath(targetDir)
	if err == nil {
		return resolveTargetCollision(result, job, targetDir, targetInfo)
	}
	if !errors.Is(err, os.ErrNotExist) {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("failed checking target collision: %v", err)
		return targetDir, result
	}
	if dryRun {
		result.Action = "DRY-RUN"
		result.Message = fmt.Sprintf("move %s to %s", job.Existing, targetDir)
		result.Moved = true
		return targetDir, result
	}
	if err := mkdirAll(filepath.Dir(targetDir), 0o750); err != nil {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("failed creating relocation target: %v", err)
		return targetDir, result
	}
	if err := renamePath(job.Existing, targetDir); err != nil {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("failed moving identity-matched clone from %s: %v", job.Existing, err)
		return targetDir, result
	}
	result.Moved = true
	relinkWorktrees(job.Existing, targetDir)
	return targetDir, nil
}

// relinkWorktrees points the linked worktrees of a clone that has just been
// moved from oldDir to newDir at its new location, including any that were
// inside oldDir and moved with it. A failure leaves the move in place and is
// reported, since `git worktree repair` can be run again by hand.
func relinkWorktrees(oldDir, newDir string) {
	if err := repairWorktrees(context.Background(), newDir, oldDir, newDir); err != nil {
		diag.Warnf("moved %s, but could not repair its linked worktrees: %v (run `git -C %s worktree repair`)", newDir, err, newDir)
	}
}

// relinkTree repairs every worktree link a directory rename from oldRoot to
// newRoot broke: each clone under newRoot is told where its worktrees are
// now, and each linked worktree under newRoot whose clone lives elsewhere
// tells that clone where it went.
func relinkTree(oldRoot, newRoot string) {
	var worktrees []string
	_ = walkDir(newRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || !git.IsRepository(path) {
			return nil //nolint:nilerr // best effort: an unreadable entry has nothing to repair
		}
		if git.IsLinkedWorktree(path) {
			worktrees = append(worktrees, path)
		} else if err := repairWorktrees(context.Background(), path, oldRoot, newRoot); err != nil {
			diag.Warnf("could not repair the linked worktrees of %s: %v (run `git -C %s worktree repair`)", path, err, path)
		}
		return filepath.SkipDir
	})
	for _, wt := range worktrees {
		if err := repairFromTree(context.Background(), wt); err != nil {
			diag.Warnf("could not repair linked worktree %s: %v (run `git -C %s worktree repair`)", wt, err, wt)
		}
	}
}

// resolveTargetCollision handles a target path that already exists. It is
// accepted only when it is the identity-matched clone itself (a
// case-insensitive filesystem resolving both spellings to one directory),
// in which case no move is needed; anything else is a collision.
func resolveTargetCollision(result *RepoResult, job Job, targetDir string, targetInfo os.FileInfo) (string, *RepoResult) {
	existingInfo, existingErr := statPath(job.Existing)
	if existingErr != nil {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("failed checking existing clone: %v", existingErr)
		return targetDir, result
	}
	if !sameFile(existingInfo, targetInfo) {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("target collision: %s already exists while matching clone is at %s", targetDir, job.Existing)
		return targetDir, result
	}
	// Case-insensitive filesystems can resolve Public and public to
	// the same directory even though their cleaned strings differ.
	result.Target = job.Existing
	return job.Existing, nil
}

// processExistingClone handles a target that is already a git repository:
// it confirms the clone is the repository we think it is, then either syncs
// it or reports why it was left alone.
func processExistingClone(
	ctx context.Context,
	result RepoResult,
	repo github.Repo,
	targetDir string,
	doSync, dryRun bool,
	cloneOpts git.CloneOptions,
	syncOpts SyncOptions,
) RepoResult {
	if msg, mismatched := originMismatch(repo, targetDir); mismatched {
		result.Action = "ERROR"
		result.Message = msg
		return result
	}
	if !dryRun {
		recordVisibility(targetDir, repo)
	}
	if doSync {
		return syncExistingClone(ctx, result, repo, targetDir, dryRun, cloneOpts, syncOpts)
	}
	result.Action = "SKIP"
	if result.Moved {
		result.Message = "moved to desired layout; sync disabled"
	} else {
		result.Message = "already exists"
	}
	return result
}

// guards is the shared pre-pull checks, reading through this package's
// git seams so a test that stubs them drives the guards too.
func guards() syncguard.Reader {
	return syncguard.Reader{RemoteOrigin: gitRemoteOrigin, IsEmpty: gitIsEmpty, CurrentBranch: gitCurrentBranch}
}

// originMismatch is syncguard's origin check, the one the MCP sync tool
// also refuses on.
func originMismatch(repo github.Repo, targetDir string) (string, bool) {
	return guards().OriginMismatch(repo, targetDir)
}

// syncExistingClone pulls an existing clone, skipping the network round-trip
// whenever the local state already proves the pull would be a no-op.
func syncExistingClone(
	ctx context.Context,
	result RepoResult,
	repo github.Repo,
	targetDir string,
	dryRun bool,
	cloneOpts git.CloneOptions,
	syncOpts SyncOptions,
) RepoResult {
	result.SyncAttempt = true
	if dryRun {
		result.Action = "DRY-RUN"
		result.Message = "git pull"
		return result
	}
	if reason, skip := syncSkipReason(ctx, repo, targetDir, syncOpts); skip {
		result.Action = "SKIP"
		result.Message = reason
		return result
	}
	err := gitPull(ctx, targetDir, git.PullOptions{
		RecurseSubmodules:       cloneOpts.RecurseSubmodules,
		IgnoreSubmoduleFailures: syncOpts.IgnoreSubmoduleFailures,
		Credential:              cloneOpts.Credential,
	})
	if err != nil {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("sync failed: %v", err)
		return result
	}
	stampCloneState(targetDir, repo)
	result.Action = "SYNC"
	result.Message = "synced successfully"
	return result
}

// syncSkipReason reports why a pull should be skipped, if it should. Each
// case is a state where pulling is either impossible or provably pointless.
func syncSkipReason(ctx context.Context, repo github.Repo, targetDir string, syncOpts SyncOptions) (string, bool) {
	if reason, refuse := guards().BranchRefusal(ctx, targetDir, repo.DefaultBranch); refuse {
		return reason, true
	}
	// Skip the network round-trip when the upstream pushed_at is unchanged
	// since the last successful sync. The cached value lives in
	// <targetDir>/.git/corral-state.json. A read error or a zero state falls
	// through to the original pull-always behaviour, so a missing or corrupt
	// sidecar can never cause a stale working tree.
	if !syncOpts.Force && !repo.PushedAt.IsZero() {
		if st, err := readCloneState(targetDir); err == nil &&
			!st.LastSyncedPushedAt.IsZero() &&
			!repo.PushedAt.After(st.LastSyncedPushedAt) {
			return "up-to-date (pushed_at unchanged)", true
		}
	}
	return "", false
}

// cloneRepository makes a new clone at targetDir over the selected protocol.
func cloneRepository(
	ctx context.Context,
	result RepoResult,
	repo github.Repo,
	owner, protocol, targetDir string,
	dryRun bool,
	cloneOpts git.CloneOptions,
) RepoResult {
	result.ClonedURL = cloneURL(repo, owner, protocol)
	if dryRun {
		result.Action = "DRY-RUN"
		result.Message = "git clone"
		return result
	}
	if err := gitClone(ctx, result.ClonedURL, targetDir, cloneOpts); err != nil {
		result.Action = "ERROR"
		result.Message = fmt.Sprintf("clone failed: %v", err)
		return result
	}
	stampCloneState(targetDir, repo)
	result.Action = "CLONE"
	result.Message = "cloned successfully"
	return result
}

// cloneURL selects the URL to clone from. For ssh it prefers the forge's
// own ssh_url, and derives one from the HTTPS URL when the forge did not
// supply one.
//
// It used to fall back to "git@github.com:owner/name.git". That is
// reachable — a Gitea or Forgejo instance with SSH disabled returns an
// empty ssh_url — and the consequence is not a failure but something
// worse: cloning a *different* repository, from a host the user never
// named, that happens to share an owner and name.
//
// Deriving the host from the HTTPS URL keeps the fallback on the instance
// the repository actually came from. It can still be wrong about the SSH
// port or user for an unusual deployment, but it cannot be wrong about
// which server to talk to.
func cloneURL(repo github.Repo, owner, protocol string) string {
	if protocol != "ssh" {
		return repo.CloneURL
	}
	if repo.SSHURL != "" {
		return repo.SSHURL
	}
	if identity := git.CanonicalRemote(repo.CloneURL); identity != "" {
		if slash := strings.IndexByte(identity, '/'); slash > 0 {
			return fmt.Sprintf("git@%s:%s.git", identity[:slash], identity[slash+1:])
		}
	}
	// Nothing to derive from. The conventional GitHub form is the only
	// remaining guess, and it is at least the one that was correct before
	// other forges existed.
	return fmt.Sprintf("git@github.com:%s/%s.git", owner, repo.Name)
}

// stampCloneState records the upstream pushed_at in the per-clone state
// sidecar so the next run can skip a no-op git pull, along with the
// visibility the forge listed, which `corralctl sync` reads. Best-effort: a write
// failure is logged but does not fail the operation, since the sidecar is
// purely an optimization (a missing or stale file falls through to the
// pre-sidecar behaviour of always pulling).
func stampCloneState(targetDir string, repo github.Repo) {
	if err := writeCloneState(targetDir, cloneState{
		LastSyncedPushedAt: repo.PushedAt,
		LastSyncedAt:       time.Now().UTC(),
		Visibility:         visibilityRecord(repo.Visibility),
	}); err != nil {
		diag.Warnf("failed writing %s in %s: %v", StateFileName, targetDir, err)
	}
}

func applyJobFinderTags(opts RunOptions, job Job, result RepoResult) {
	if !opts.FinderTags || opts.DryRun {
		return
	}
	tagPath := result.Target
	if result.Action == "ERROR" || strings.HasPrefix(result.Action, "FAIL") {
		tagPath = job.Existing
	}
	if tagPath == "" {
		return
	}
	if err := applyTags(tagPath, job.Repo, result); err != nil {
		diag.Warnf("failed applying Finder tags to %s: %v", tagPath, err)
	}
}
