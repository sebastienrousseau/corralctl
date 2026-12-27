// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Isolation is how a separate checkout of a clone is kept apart from it.
type Isolation string

const (
	// IsolationWorktree is a linked worktree. It is the fastest to create,
	// and shares the clone's refs, hooks, configuration and stash.
	IsolationWorktree Isolation = "worktree"
	// IsolationShared is a clone of the clone that borrows its objects. It
	// has refs, hooks, configuration and a stash of its own.
	IsolationShared Isolation = "shared"
)

// ParseIsolation reads an isolation name; empty means a worktree.
func ParseIsolation(name string) (Isolation, error) {
	switch i := Isolation(name); i {
	case "":
		return IsolationWorktree, nil
	case IsolationWorktree, IsolationShared:
		return i, nil
	}
	return "", fmt.Errorf("unknown isolation %q: use worktree or shared", name)
}

// sharedCloneAlternates points a shared clone's objects directory at its
// parent's: up through objects, .git, the clone and corral-clones. It is
// relative so that moving the parent does not break the clone.
const sharedCloneAlternates = "../../../../objects\n"

// parentRefs is where a shared clone keeps the parent's branches as they
// were when it was made, so its own commits can be told from the parent's.
const parentRefs = "refs/remotes/corral-parent/"

var (
	writeAlternates = os.WriteFile
	removeClone     = os.RemoveAll
)

// SharedCloneDir is where the shared clones of the clone at repoDir live.
// They are inside it, so that nothing can remove the objects they borrow
// without HasUnpublishedWork being asked first.
func SharedCloneDir(repoDir string) string {
	return filepath.Join(repoDir, ".git", "corral-clones")
}

// SharedClonePath is where CreateSharedClone puts the clone for branch.
func SharedClonePath(repoDir, branch string) string {
	return filepath.Join(SharedCloneDir(repoDir), strings.NewReplacer("/", "-", `\`, "-").Replace(strings.TrimSpace(branch)))
}

// CreateSharedClone makes a shared clone of the clone at repoDir, on a new
// branch from the commit repoDir has checked out, and returns its path. Its
// origin is repoDir's origin, so a push goes to the forge and never into
// repoDir. With no origin to copy it has no remote.
func CreateSharedClone(ctx context.Context, repoDir, branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" || strings.HasPrefix(branch, "-") || strings.Contains(branch, "..") {
		return "", fmt.Errorf("invalid branch name %q", branch)
	}
	if !isMainClone(repoDir) {
		return "", fmt.Errorf("%s is not a main clone, so it has no place for a shared clone", repoDir)
	}
	path := SharedClonePath(repoDir, branch)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create shared clone directory: %w", err)
	}
	// Mkdir fails if the directory exists, so of two calls for one branch
	// only one gets past here, and the removal below is only of its own.
	if err := os.Mkdir(path, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("a shared clone already exists at %s", path)
		}
		return "", fmt.Errorf("create shared clone directory: %w", err)
	}
	if err := buildSharedClone(ctx, repoDir, path, branch); err != nil {
		_ = removeClone(path)
		_ = unpinObjects(ctx, repoDir, path)
		return "", fmt.Errorf("create shared clone: %w", err)
	}
	return path, nil
}

// buildSharedClone runs the steps of CreateSharedClone that can fail half
// way.
func buildSharedClone(ctx context.Context, repoDir, path, branch string) error {
	if err := pinObjects(ctx, repoDir, path); err != nil {
		return err
	}
	if _, err := runGitOutput(ctx, repoDir, "clone", "--quiet", "--shared", "--no-checkout", "--", repoDir, path); err != nil {
		return err
	}
	alternates := filepath.Join(path, ".git", "objects", "info", "alternates")
	if err := writeAlternates(alternates, []byte(sharedCloneAlternates), 0o600); err != nil {
		return err
	}
	// The clone's origin/* are repoDir's own branches. Replace them with
	// what repoDir knows of the forge, and keep its branches under a name
	// of their own.
	// origin/HEAD names the branch repoDir has checked out; what it should
	// name is the forge's default. It is absent when that HEAD is detached.
	const originHead = "refs/remotes/origin/HEAD"
	_, _ = runGitOutput(ctx, path, "symbolic-ref", "--delete", originHead)
	steps := [][]string{
		{"fetch", "--quiet", "--prune", "origin", "+refs/remotes/origin/*:refs/remotes/origin/*", "^" + originHead, "+refs/heads/*:" + parentRefs + "*"},
		{"checkout", "--quiet", "--no-track", "-b", branch},
	}
	if branch, err := runGitOutput(ctx, repoDir, "symbolic-ref", "--quiet", originHead); err == nil {
		steps = append(steps, []string{"symbolic-ref", originHead, strings.TrimSpace(branch)})
	}
	if url, err := RemoteOriginFromConfig(repoDir); err == nil && url != "" {
		steps = append(steps, []string{"remote", "set-url", "origin", url})
		steps = append(steps, promisorSteps(ctx, repoDir)...)
	} else {
		steps = append(steps, []string{"remote", "remove", "origin"})
	}
	for _, step := range steps {
		if _, err := runGitOutput(ctx, path, step...); err != nil {
			return fmt.Errorf("git %s: %w", step[0], err)
		}
	}
	return nil
}

// promisorSteps are the settings that let a clone of a blobless repository
// fetch the file contents its parent does not have either.
func promisorSteps(ctx context.Context, repoDir string) [][]string {
	var steps [][]string
	for _, key := range []string{"remote.origin.promisor", "remote.origin.partialclonefilter"} {
		// An error means the key is unset: the repository is complete.
		if value, err := runGitOutput(ctx, repoDir, "config", "--get", key); err == nil {
			steps = append(steps, []string{"config", key, strings.TrimSpace(value)})
		}
	}
	return steps
}

// pinPrefix is where the parent keeps refs to what the shared clone at path
// borrows. Without them `git gc` in the parent could remove an object once
// the parent's own branch for it is gone.
func pinPrefix(path string) string {
	return "refs/corral-clones/" + filepath.Base(path) + "/"
}

// pinObjects records the parent's current refs for the shared clone at path.
func pinObjects(ctx context.Context, repoDir, path string) error {
	pin := pinPrefix(path)
	if _, err := runGitOutput(ctx, repoDir, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-auto-gc", ".",
		"+HEAD:"+pin+"HEAD", "+refs/heads/*:"+pin+"heads/*",
		"+refs/tags/*:"+pin+"tags/*", "+refs/remotes/*:"+pin+"remotes/*"); err != nil {
		return fmt.Errorf("keep the objects it borrows: %w", err)
	}
	return nil
}

// unpinObjects removes the refs pinObjects made.
func unpinObjects(ctx context.Context, repoDir, path string) error {
	refs, err := runGitOutput(ctx, repoDir, "for-each-ref", "--format=%(refname)", pinPrefix(path))
	for _, ref := range strings.Fields(refs) {
		_, readErr := runGitOutput(ctx, repoDir, "update-ref", "--no-deref", "-d", ref)
		err = errors.Join(err, readErr)
	}
	return err
}

// ListSharedClones returns the paths of the shared clones of repoDir.
func ListSharedClones(repoDir string) ([]string, error) {
	entries, err := os.ReadDir(SharedCloneDir(repoDir))
	if err != nil {
		// A linked worktree's .git is a file; it has no shared clones.
		if errors.Is(err, os.ErrNotExist) || !isMainClone(repoDir) {
			return nil, nil
		}
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, filepath.Join(SharedCloneDir(repoDir), e.Name()))
	}
	return paths, nil
}

func isMainClone(repoDir string) bool {
	info, err := os.Stat(filepath.Join(repoDir, ".git"))
	return err == nil && info.IsDir()
}

// IsSharedClone reports whether path names a shared clone of repoDir: an
// entry directly inside its shared clone directory, and not a link. The
// directories are compared, not their names: either path may lead through a
// link above the clone, as every temporary directory on macOS does.
func IsSharedClone(repoDir, path string) bool {
	path = filepath.Clean(path)
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return false
	}
	shared, err := os.Stat(SharedCloneDir(repoDir))
	if err != nil || !os.SameFile(parent, shared) {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

// RemoveSharedClone deletes a shared clone of repoDir. Unless force is set
// it refuses one that holds uncommitted changes, a stash, or a commit or
// tag that neither the forge nor repoDir has.
func RemoveSharedClone(ctx context.Context, repoDir, path string, force bool) error {
	if !IsSharedClone(repoDir, path) {
		return fmt.Errorf("%s is not a shared clone of %s", path, repoDir)
	}
	if !force {
		if held, detail := sharedCloneHoldsWork(ctx, repoDir, path); held {
			return fmt.Errorf("refusing to remove shared clone: %s", detail)
		}
	}
	if err := removeClone(path); err != nil {
		return err
	}
	if err := unpinObjects(ctx, repoDir, path); err != nil {
		return fmt.Errorf("the shared clone was removed, but not every ref under %s: %w", pinPrefix(path), err)
	}
	return nil
}

// sharedCloneHoldsWork reports work that exists only in the shared clone at
// path, failing closed.
func sharedCloneHoldsWork(ctx context.Context, repoDir, path string) (bool, string) {
	if dirty, detail := HasLocalChanges(ctx, path); dirty {
		return true, detail
	}
	if stashed, detail := stashPresent(ctx, path); stashed {
		return true, detail
	}
	if held, detail := submodulesHaveUnpublishedWork(ctx, path); held {
		return true, detail
	}
	if held, detail := HasIgnoredContent(ctx, path); held {
		return true, detail
	}
	if held, detail := worktreesHoldWork(ctx, path); held {
		return true, detail
	}
	if held, detail := sharedClonesPresent(path); held {
		return true, detail
	}
	if held, detail := sharedCloneHoldsCommits(ctx, repoDir, path); held {
		return true, detail
	}
	return sharedCloneHoldsTags(ctx, repoDir, path)
}

// sharedCloneHoldsCommits reports commits of the shared clone at path that
// neither a remote nor a branch its parent has now can reach. The parent's
// branches as they were when the clone was made do not count: one may have
// been deleted since.
func sharedCloneHoldsCommits(ctx context.Context, repoDir, path string) (bool, string) {
	parent, err := refMap(ctx, repoDir, "show-ref", "--head", "--heads")
	if err != nil {
		return true, "unable to inspect the parent's branches: " + err.Error()
	}
	args := []string{"rev-list", "--count", "--all", "--not", "--exclude=" + strings.TrimPrefix(parentRefs, "refs/remotes/") + "*", "--remotes"}
	for _, commit := range parent {
		args = append(args, commit)
	}
	count, err := runGitOutput(ctx, path, args...)
	if err != nil {
		return true, "unable to verify its commits: " + err.Error()
	}
	if n := strings.TrimSpace(count); n != "0" {
		return true, n + " unpublished commits"
	}
	return false, ""
}

// sharedCloneHoldsTags reports a tag of the shared clone at path that its
// parent lacks or holds at a different object.
func sharedCloneHoldsTags(ctx context.Context, repoDir, path string) (bool, string) {
	tags, err := refMap(ctx, path, "show-ref", "--tags")
	if err != nil {
		return true, "unable to inspect its tags: " + err.Error()
	}
	if len(tags) == 0 {
		return false, ""
	}
	parentTags, err := refMap(ctx, repoDir, "show-ref", "--tags")
	if err != nil {
		return true, "unable to inspect the parent's tags: " + err.Error()
	}
	for ref, hash := range tags {
		if parentTags[ref] != hash {
			return true, "local-only tag " + strings.TrimPrefix(ref, "refs/tags/")
		}
	}
	return false, ""
}

// sharedClonesPresent refuses the deletion of a clone while any shared
// clone borrows its objects, whatever state that clone is in.
func sharedClonesPresent(repoDir string) (bool, string) {
	clones, err := ListSharedClones(repoDir)
	if err != nil {
		return true, "unable to list shared clones: " + err.Error()
	}
	if len(clones) > 0 {
		return true, fmt.Sprintf("%d shared clone(s) inside it, e.g. %s; remove them with `corralctl worktree remove`",
			len(clones), clones[0])
	}
	return false, ""
}
