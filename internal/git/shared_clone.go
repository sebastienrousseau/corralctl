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
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("a shared clone already exists at %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create shared clone directory: %w", err)
	}
	if err := buildSharedClone(ctx, repoDir, path, branch); err != nil {
		// Nobody has worked in it yet: it was made by this call.
		_ = removeClone(path)
		return "", fmt.Errorf("create shared clone: %w", err)
	}
	return path, nil
}

// buildSharedClone runs the steps of CreateSharedClone that can fail half
// way.
func buildSharedClone(ctx context.Context, repoDir, path, branch string) error {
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
	steps := [][]string{
		{"fetch", "--quiet", "--prune", "origin", "+refs/remotes/origin/*:refs/remotes/origin/*", "+refs/heads/*:" + parentRefs + "*"},
		{"checkout", "--quiet", "--no-track", "-b", branch},
	}
	if url, err := RemoteOriginFromConfig(repoDir); err == nil && url != "" {
		steps = append(steps, []string{"remote", "set-url", "origin", url})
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
// entry directly inside its shared clone directory, and not a link.
func IsSharedClone(repoDir, path string) bool {
	path = filepath.Clean(path)
	if filepath.Dir(path) != SharedCloneDir(filepath.Clean(repoDir)) {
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
	return removeClone(path)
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
	count, err := runGitOutput(ctx, path, "rev-list", "--count", "--all", "--not", "--remotes")
	if err != nil {
		return true, "unable to verify its commits: " + err.Error()
	}
	if n := strings.TrimSpace(count); n != "0" {
		return true, n + " unpublished commits"
	}
	return sharedCloneHoldsTags(ctx, repoDir, path)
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
