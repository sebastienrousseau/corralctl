// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/git"
	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
	"github.com/spf13/cobra"
)

var (
	worktreeRepoFilter    string
	worktreePathFlag      string
	worktreeIsolation     string
	worktreeForce         bool
	worktreeOutput        string
	worktreeJSON          bool
	worktreePruneDryRun   bool
	worktreePruneTempOnly bool

	worktreeScan           = corralmcp.Scan
	worktreeCreateOp       = git.CreateWorktree
	worktreeRemoveOp       = git.RemoveWorktree
	worktreePruneOp        = git.PruneWorktrees
	worktreeListOp         = git.ListWorktrees
	worktreeMkdirAll       = os.MkdirAll
	worktreeStat           = os.Stat
	worktreeCurrentTimeSec = func() int64 { return time.Now().Unix() }
)

// WorktreeEntry describes one worktree in a repository for listing.
type WorktreeEntry struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
	Bare   bool   `json:"bare,omitempty"`
	// Isolation is "shared" for a shared clone and absent for a worktree.
	Isolation string `json:"isolation,omitempty"`
}

// WorktreeCreateResult describes the result of creating a worktree.
type WorktreeCreateResult struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch,omitempty"`
	Path   string `json:"path"`
	Result string `json:"result"`
	// Isolation is "worktree" or "shared".
	Isolation string `json:"isolation"`
}

// WorktreeRemoveResult describes the result of removing a worktree.
type WorktreeRemoveResult struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Result string `json:"result"`
}

// WorktreePruneEntry describes one pruned or candidate worktree.
type WorktreePruneEntry struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	Reason string `json:"reason"`
	Pruned bool   `json:"pruned"`
	// Error is git's reason when it refused to remove or prune the
	// worktree; the worktree is still there.
	Error string `json:"error,omitempty"`
}

// WorktreePruneResult summarizes worktrees cleaned up across repositories.
type WorktreePruneResult struct {
	TotalChecked int                  `json:"total_checked"`
	TotalPruned  int                  `json:"total_pruned"`
	TotalRefused int                  `json:"total_refused"`
	DryRun       bool                 `json:"dry_run"`
	Worktrees    []WorktreePruneEntry `json:"worktrees"`
}

var worktreeCmd = &cobra.Command{
	Use:   "worktree",
	Short: "Manage linked Git worktrees across workspace repositories",
	Long:  "Create, list, and remove isolated Git worktrees for workspace repositories.",
}

var worktreeListCmd = &cobra.Command{
	Use:   "list [base_dir]",
	Short: "List linked Git worktrees across workspace repositories",
	Args:  cobra.MaximumNArgs(1),
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if worktreeOutput != "" && worktreeOutput != "text" && worktreeOutput != "json" {
			return errors.New("--output must be text or json")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		root := resolvedBaseDir(args)
		return runWorktreeList(cmdContext(cmd), root)
	},
}

func runWorktreeList(ctx context.Context, root string) error {
	targets, err := worktreeTargets(root)
	if err != nil {
		return err
	}

	allEntries := collectWorktreeEntries(ctx, targets)

	if worktreeJSON || worktreeOutput == "json" {
		if allEntries == nil {
			allEntries = []WorktreeEntry{}
		}
		return writeJSON(os.Stdout, allEntries)
	}

	if len(targets) == 0 {
		fmt.Println("No repositories found.")
		return nil
	}

	if len(allEntries) == 0 {
		fmt.Println("No worktrees found.")
		return nil
	}

	for _, entry := range allEntries {
		printWorktreeEntry(entry)
	}
	return nil
}

// worktreeTargets scans root and narrows it to --repo when given.
func worktreeTargets(root string) ([]corralmcp.RepoEntry, error) {
	idx, err := worktreeScan(root)
	if err != nil {
		return nil, err
	}
	if worktreeRepoFilter == "" {
		return idx.Repos, nil
	}
	match, findErr := idx.Find(worktreeRepoFilter)
	if findErr != nil {
		return nil, fmt.Errorf("repository %q: %w", worktreeRepoFilter, findErr)
	}
	return []corralmcp.RepoEntry{*match}, nil
}

// collectWorktreeEntries lists every worktree of each target, skipping
// repositories whose worktrees cannot be listed.
func collectWorktreeEntries(ctx context.Context, targets []corralmcp.RepoEntry) []WorktreeEntry {
	var allEntries []WorktreeEntry
	for _, repo := range targets {
		wts, listErr := worktreeListOp(ctx, repo.Path)
		if listErr != nil {
			continue
		}
		for _, wt := range wts {
			allEntries = append(allEntries, WorktreeEntry{
				Repo:   repo.Name,
				Path:   wt.Path,
				Branch: wt.Branch,
				Commit: wt.Commit,
				Bare:   wt.Bare,
			})
		}
		allEntries = append(allEntries, sharedCloneEntries(ctx, repo)...)
	}
	return allEntries
}

// printWorktreeEntry prints one worktree as a text row.
func printWorktreeEntry(entry WorktreeEntry) {
	branchDisplay := entry.Branch
	if branchDisplay == "" {
		if entry.Bare {
			branchDisplay = "(bare)"
		} else {
			branchDisplay = "(detached)"
		}
	}
	commitDisplay := entry.Commit
	if len(commitDisplay) > 8 {
		commitDisplay = commitDisplay[:8]
	}
	fmt.Printf("%-20s %-20s %-10s %s\n", entry.Repo, branchDisplay, commitDisplay, entry.Path)
}

var worktreeCreateCmd = &cobra.Command{
	Use:   "create <repo> [branch] [base_dir]",
	Short: "Create an isolated checkout of a repository",
	Long: `Create a separate checkout of a repository, for an agent or a second task.

--isolation worktree, the default, is a linked Git worktree. It is the
fastest, and shares the repository's branches, hooks, configuration and stash.

--isolation shared is a clone that borrows the repository's objects. Hooks,
configuration, branches and stashes made in it stay in it, and it pushes to
the repository's own origin. It lives in .git/corral-clones, and the
repository cannot be pruned or deleted while it exists.`,
	Args: cobra.RangeArgs(1, 3),
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if worktreeOutput != "" && worktreeOutput != "text" && worktreeOutput != "json" {
			return errors.New("--output must be text or json")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		repoName := args[0]
		branch := ""
		if len(args) > 1 {
			branch = args[1]
		}
		rootArgs := []string{}
		if len(args) > 2 {
			rootArgs = []string{args[2]}
		}
		root := resolvedBaseDir(rootArgs)
		return runWorktreeCreate(cmdContext(cmd), root, repoName, branch)
	},
}

func runWorktreeCreate(ctx context.Context, root, repoName, branch string) error {
	idx, err := worktreeScan(root)
	if err != nil {
		return err
	}
	repo, err := idx.Find(repoName)
	if err != nil {
		return fmt.Errorf("repository %q: %w", repoName, err)
	}

	isolation, err := git.ParseIsolation(worktreeIsolation)
	if err != nil {
		return err
	}
	if isolation == git.IsolationShared {
		return createSharedClone(ctx, repo, branch)
	}

	targetPath := worktreePathFlag
	if targetPath == "" {
		branchSuffix := branch
		if branchSuffix == "" {
			branchSuffix = "worktree"
		}
		safeBranch := strings.ReplaceAll(branchSuffix, "/", "-")
		base := filepath.Join(repo.Path, ".git", "corral-worktrees")
		if err := worktreeMkdirAll(base, 0o700); err != nil {
			return fmt.Errorf("create worktree directory: %w", err)
		}
		targetPath = filepath.Join(base, fmt.Sprintf("%s-%d", safeBranch, worktreeCurrentTimeSec()))
	}

	if err := worktreeCreateOp(ctx, repo.Path, targetPath, branch); err != nil {
		return fmt.Errorf("create worktree failed: %w", err)
	}

	return reportWorktreeCreated(WorktreeCreateResult{
		Repo: repo.Name, Branch: branch, Path: targetPath,
		Result: "created", Isolation: string(isolation),
	})
}

// reportWorktreeCreated prints a creation in the selected output format.
func reportWorktreeCreated(res WorktreeCreateResult) error {
	if worktreeJSON || worktreeOutput == "json" {
		return writeJSON(os.Stdout, res)
	}
	what := "worktree"
	if res.Isolation == string(git.IsolationShared) {
		what = "shared clone"
	}
	fmt.Printf("Created %s for %s:\n", what, res.Repo)
	fmt.Printf("  Branch: %s\n", res.Branch)
	fmt.Printf("  Path:   %s\n", res.Path)
	return nil
}

var worktreeRemoveCmd = &cobra.Command{
	Use:   "remove <repo> <path>",
	Short: "Remove a linked Git worktree or a shared clone",
	Args:  cobra.ExactArgs(2),
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if worktreeOutput != "" && worktreeOutput != "text" && worktreeOutput != "json" {
			return errors.New("--output must be text or json")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		repoName := args[0]
		wtPath := args[1]
		root := resolvedBaseDir(nil)
		return runWorktreeRemove(cmdContext(cmd), root, repoName, wtPath)
	},
}

func runWorktreeRemove(ctx context.Context, root, repoName, wtPath string) error {
	idx, err := worktreeScan(root)
	if err != nil {
		return err
	}
	repo, err := idx.Find(repoName)
	if err != nil {
		return fmt.Errorf("repository %q: %w", repoName, err)
	}

	if git.IsSharedClone(repo.Path, wtPath) {
		if err := sharedCloneRemoveOp(ctx, repo.Path, wtPath, worktreeForce); err != nil {
			return err
		}
	} else {
		if err := worktreeRemoveOp(ctx, repo.Path, wtPath, worktreeForce); err != nil {
			return fmt.Errorf("remove worktree failed: %w", err)
		}
		_ = worktreePruneOp(ctx, repo.Path)
	}

	res := WorktreeRemoveResult{
		Repo:   repo.Name,
		Path:   wtPath,
		Result: "removed",
	}

	if worktreeJSON || worktreeOutput == "json" {
		return writeJSON(os.Stdout, res)
	}

	fmt.Printf("Removed worktree: %s\n", wtPath)
	return nil
}

// isTemporaryPath reports whether a worktree path resides in an ephemeral or scratchpad location.
func isTemporaryPath(p string) bool {
	slashPath := filepath.ToSlash(filepath.Clean(p))
	tmp := filepath.ToSlash(os.TempDir())
	if strings.HasPrefix(slashPath, tmp) || strings.HasPrefix(slashPath, "/tmp/") || strings.HasPrefix(slashPath, "/private/tmp/") {
		return true
	}
	if strings.Contains(slashPath, ".git/corral-worktrees") || strings.Contains(slashPath, "scratchpad") {
		return true
	}
	return false
}

var worktreePruneCmd = &cobra.Command{
	Use:   "prune [base_dir]",
	Short: "Prune stale, orphaned, and temporary linked Git worktrees",
	Long:  "Detect and clean up linked Git worktrees whose paths no longer exist on disk or reside in ephemeral scratchpad locations.",
	Args:  cobra.MaximumNArgs(1),
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if worktreeOutput != "" && worktreeOutput != "text" && worktreeOutput != "json" {
			return errors.New("--output must be text or json")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		root := resolvedBaseDir(args)
		return runWorktreePrune(cmdContext(cmd), root)
	},
}

func runWorktreePrune(ctx context.Context, root string) error {
	targets, err := worktreeTargets(root)
	if err != nil {
		return err
	}

	res := WorktreePruneResult{
		DryRun:    worktreePruneDryRun,
		Worktrees: []WorktreePruneEntry{},
	}

	for _, repo := range targets {
		pruneRepoWorktrees(ctx, repo, &res)
	}

	if worktreeJSON || worktreeOutput == "json" {
		return cmp.Or(writeJSON(os.Stdout, res), pruneRefusals(res))
	}

	if len(targets) == 0 {
		fmt.Println("No repositories found.")
		return nil
	}

	if len(res.Worktrees) == 0 {
		fmt.Println("No stale or temporary worktrees found.")
		return nil
	}

	printWorktreePrune(res, len(targets))
	return pruneRefusals(res)
}

// pruneRefusals fails the command when git refused any removal, so a
// script cannot read a partial prune as a complete one.
func pruneRefusals(res WorktreePruneResult) error {
	if res.TotalRefused > 0 {
		return fmt.Errorf("worktree prune: git refused %d of %d worktree(s)",
			res.TotalRefused, res.TotalRefused+res.TotalPruned)
	}
	return nil
}

// pruneRepoWorktrees checks every linked worktree of repo and records each
// one that is missing or temporary. Unless --dry-run, a temporary one that
// exists is removed, then `git worktree prune` drops the registrations of
// missing ones; each entry reports what git actually did. A repository
// whose worktrees cannot be listed is skipped.
func pruneRepoWorktrees(ctx context.Context, repo corralmcp.RepoEntry, res *WorktreePruneResult) {
	wts, listErr := worktreeListOp(ctx, repo.Path)
	if listErr != nil {
		return
	}
	var entries []WorktreePruneEntry
	for _, wt := range wts {
		if wt.Bare || wt.Path == repo.Path {
			continue
		}
		res.TotalChecked++
		if entry, ok := pruneLinkedWorktree(ctx, repo, wt); ok {
			entries = append(entries, entry)
		}
	}
	if len(entries) > 0 && !worktreePruneDryRun {
		settleMissing(entries, worktreePruneOp(ctx, repo.Path))
	}
	res.record(entries)
}

// record adds one repository's candidate worktrees and their outcomes.
func (r *WorktreePruneResult) record(entries []WorktreePruneEntry) {
	for _, e := range entries {
		r.Worktrees = append(r.Worktrees, e)
		if e.Pruned {
			r.TotalPruned++
		} else if e.Error != "" {
			r.TotalRefused++
		}
	}
}

// pruneLinkedWorktree reports whether wt is a candidate and, unless
// --dry-run, removes it when it is a temporary worktree that still exists.
// A worktree that is neither missing nor temporary is someone's checkout
// and is never a candidate. A missing one is settled by settleMissing.
func pruneLinkedWorktree(ctx context.Context, repo corralmcp.RepoEntry, wt git.WorktreeInfo) (WorktreePruneEntry, bool) {
	_, statErr := worktreeStat(wt.Path)
	isMissing := statErr != nil
	reason, ok := worktreePruneReason(isMissing, isTemporaryPath(wt.Path))
	if !ok {
		return WorktreePruneEntry{}, false
	}
	entry := WorktreePruneEntry{Repo: repo.Name, Path: wt.Path, Branch: wt.Branch, Reason: reason}
	if worktreePruneDryRun || isMissing {
		return entry, true
	}
	if err := worktreeRemoveOp(ctx, repo.Path, wt.Path, worktreeForce); err != nil {
		entry.Error = err.Error()
		return entry, true
	}
	entry.Pruned = true
	return entry, true
}

// settleMissing records the outcome of `git worktree prune` on the
// missing worktrees among entries, which only it removes.
func settleMissing(entries []WorktreePruneEntry, pruneErr error) {
	for i := range entries {
		e := &entries[i]
		if e.Pruned || e.Error != "" {
			continue
		}
		if pruneErr != nil {
			e.Error = pruneErr.Error()
			continue
		}
		e.Pruned = true
	}
}

// worktreePruneReason explains why a worktree is a candidate for pruning:
// its path is gone, or it sits in a temporary location. Anything else, and
// a missing worktree outside a temporary path under --temp-only, is not.
func worktreePruneReason(isMissing, isTemp bool) (string, bool) {
	switch {
	case worktreePruneTempOnly && !isTemp:
		return "", false
	case isMissing:
		return "path does not exist on disk", true
	case isTemp:
		return "ephemeral scratchpad location", true
	default:
		return "", false
	}
}

// printWorktreePrune prints what happened to each candidate worktree, or
// what would in a dry run, and the summary line.
func printWorktreePrune(res WorktreePruneResult, repoCount int) {
	for _, wt := range res.Worktrees {
		fmt.Printf("%s %s (%s) in %s: %s\n", pruneVerb(wt), wt.Path, wt.Branch, wt.Repo, pruneDetail(wt))
	}
	if worktreePruneDryRun {
		fmt.Printf("\nSummary: %d checked, %d would prune across %d repositories.\n",
			res.TotalChecked, len(res.Worktrees), repoCount)
		return
	}
	fmt.Printf("\nSummary: %d checked, %d pruned, %d refused across %d repositories.\n",
		res.TotalChecked, res.TotalPruned, res.TotalRefused, repoCount)
}

// pruneVerb names what happened to one worktree.
func pruneVerb(wt WorktreePruneEntry) string {
	switch {
	case worktreePruneDryRun:
		return "Would prune"
	case wt.Pruned:
		return "Pruned"
	default:
		return "Refused"
	}
}

// pruneDetail is the reason a worktree was a candidate, with git's
// refusal appended when there was one.
func pruneDetail(wt WorktreePruneEntry) string {
	if wt.Error != "" {
		return wt.Reason + "; git refused: " + wt.Error
	}
	return wt.Reason
}

func init() {
	worktreeListCmd.Flags().StringVar(&worktreeRepoFilter, "repo", "", "Filter worktrees to a specific repository")
	worktreeListCmd.Flags().StringVar(&worktreeOutput, "output", "text", "Output format (text, json)")
	worktreeListCmd.Flags().BoolVar(&worktreeJSON, "json", false, "Output as JSON (shorthand for --output json)")

	worktreeCreateCmd.Flags().StringVar(&worktreeIsolation, "isolation", string(git.IsolationWorktree),
		"How the checkout is kept apart: worktree, or shared (own hooks, config, branches and stash)")
	worktreeCreateCmd.Flags().StringVar(&worktreePathFlag, "path", "", "Custom target path for worktree")
	worktreeCreateCmd.Flags().StringVar(&worktreeOutput, "output", "text", "Output format (text, json)")
	worktreeCreateCmd.Flags().BoolVar(&worktreeJSON, "json", false, "Output as JSON (shorthand for --output json)")

	worktreeRemoveCmd.Flags().BoolVarP(&worktreeForce, "force", "f", false, "Force removal even if untracked/uncommitted changes exist")
	worktreeRemoveCmd.Flags().StringVar(&worktreeOutput, "output", "text", "Output format (text, json)")
	worktreeRemoveCmd.Flags().BoolVar(&worktreeJSON, "json", false, "Output as JSON (shorthand for --output json)")

	worktreePruneCmd.Flags().StringVar(&worktreeRepoFilter, "repo", "", "Filter to a specific repository")
	worktreePruneCmd.Flags().BoolVar(&worktreePruneDryRun, "dry-run", false, "Simulate pruning without removing worktrees")
	worktreePruneCmd.Flags().BoolVarP(&worktreeForce, "force", "f", false, "Force removal of temporary worktrees even if modified")
	worktreePruneCmd.Flags().BoolVar(&worktreePruneTempOnly, "temp-only", false, "Only prune worktrees in temporary scratchpad locations, not missing ones elsewhere")
	worktreePruneCmd.Flags().StringVar(&worktreeOutput, "output", "text", "Output format (text, json)")
	worktreePruneCmd.Flags().BoolVar(&worktreeJSON, "json", false, "Output as JSON (shorthand for --output json)")

	worktreeCmd.AddCommand(worktreeListCmd, worktreeCreateCmd, worktreeRemoveCmd, worktreePruneCmd)
	rootCmd.AddCommand(worktreeCmd)
}
