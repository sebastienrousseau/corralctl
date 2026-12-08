// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// RepoStatus captures the local operational and git hygiene posture of a repository clone.
type RepoStatus struct {
	IsDirty       bool          `json:"is_dirty"`
	HasUnpushed   bool          `json:"has_unpushed"`
	UnpushedCount int           `json:"unpushed_count"`
	HasStash      bool          `json:"has_stash"`
	HasWorktree   bool          `json:"has_worktree"`
	IsDiverged    bool          `json:"is_diverged"`
	HasConflict   bool          `json:"has_conflict"`
	LastCommitAge time.Duration `json:"last_commit_age"`
	IsDormant     bool          `json:"is_dormant"`
}

// InspectRepoStatus audits the local repository state at targetDir to determine
// in-flight modifications, divergence, active worktrees, and hygiene posture.
func InspectRepoStatus(ctx context.Context, targetDir string) (RepoStatus, error) {
	var st RepoStatus
	if _, err := Dir(targetDir); err != nil {
		return st, err
	}

	// 1. Uncommitted working-tree changes
	st.IsDirty, _ = HasLocalChanges(ctx, targetDir)

	// 2. Unresolved merge/rebase conflicts
	out, err := runGitOutput(ctx, targetDir, "diff", "--name-only", "--diff-filter=U")
	st.HasConflict = err == nil && strings.TrimSpace(out) != ""

	// 3. Stashes
	_, err = runGitOutput(ctx, targetDir, "rev-parse", "--verify", "--quiet", "refs/stash")
	st.HasStash = err == nil

	// 4. Linked worktrees (more than 1 entry in worktree list)
	wts, err := ListWorktrees(ctx, targetDir)
	st.HasWorktree = err == nil && len(wts) > 1

	// 5. Divergence & unpushed commits relative to tracking branch
	inspectUnpushed(ctx, targetDir, &st)

	// 6. Last commit timestamp
	inspectLastCommit(ctx, targetDir, &st)

	return st, nil
}

// inspectUnpushed records commits ahead of (and diverged from) the tracking
// branch, falling back to local-only commits across all branches when no
// tracking branch is configured.
func inspectUnpushed(ctx context.Context, targetDir string, st *RepoStatus) {
	out, err := runGitOutput(ctx, targetDir, "rev-list", "--left-right", "--count", "@{u}...HEAD")
	if err != nil {
		inspectLocalOnlyCommits(ctx, targetDir, st)
		return
	}
	parts := strings.Fields(out)
	if len(parts) < 2 {
		return
	}
	behind, _ := strconv.Atoi(parts[0])
	ahead, _ := strconv.Atoi(parts[1])
	if ahead > 0 {
		st.HasUnpushed = true
		st.UnpushedCount = ahead
	}
	st.IsDiverged = behind > 0 && ahead > 0
}

// inspectLocalOnlyCommits records commits reachable from no remote ref.
func inspectLocalOnlyCommits(ctx context.Context, targetDir string, st *RepoStatus) {
	out, err := runGitOutput(ctx, targetDir, "rev-list", "--count", "--all", "--not", "--remotes")
	if err != nil {
		return
	}
	if cnt, _ := strconv.Atoi(strings.TrimSpace(out)); cnt > 0 {
		st.HasUnpushed = true
		st.UnpushedCount = cnt
	}
}

// inspectLastCommit records the age of HEAD's commit and whether it is
// past the dormancy threshold.
func inspectLastCommit(ctx context.Context, targetDir string, st *RepoStatus) {
	out, err := runGitOutput(ctx, targetDir, "log", "-1", "--format=%at")
	if err != nil {
		return
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil || sec <= 0 {
		return
	}
	st.LastCommitAge = time.Since(time.Unix(sec, 0))
	st.IsDormant = st.LastCommitAge > 60*24*time.Hour
}
