// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func mustShare(t *testing.T, repo, branch string) string {
	t.Helper()
	path, err := CreateSharedClone(context.Background(), repo, branch)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSharedCloneIsIsolated is the difference between the two isolations:
// a hook, a setting, a stash or a branch made in a shared clone stays there,
// and in a linked worktree it does not.
func TestSharedCloneIsIsolated(t *testing.T) {
	clone := publishedClone(t)
	writeFile(t, filepath.Join(clone, "f"), "1")
	mustGit(t, clone, "add", "f")
	mustGit(t, clone, "commit", "-q", "-m", "f")
	shared := mustShare(t, clone, "agent/shared")
	linked := filepath.Join(t.TempDir(), "wt")
	mustGit(t, clone, "worktree", "add", "-q", "-b", "agent/linked", linked)

	touch := func(dir string) {
		t.Helper()
		mustGit(t, dir, "config", "corral.probe", "set")
		hooks := mustGit(t, dir, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
		if err := os.MkdirAll(hooks, 0o750); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(hooks, "post-commit"), "#!/bin/sh\n")
		writeFile(t, filepath.Join(dir, "f"), "2")
		mustGit(t, dir, "stash")
	}
	leaked := func() []string {
		var out []string
		if strings.Contains(mustGit(t, clone, "config", "--list"), "corral.probe") {
			out = append(out, "config")
		}
		if _, err := os.Stat(filepath.Join(clone, ".git", "hooks", "post-commit")); err == nil {
			out = append(out, "hooks")
		}
		if mustGit(t, clone, "stash", "list") != "" {
			out = append(out, "stash")
		}
		if strings.Contains(mustGit(t, clone, "branch", "--list", "agent/shared"), "agent") {
			out = append(out, "branch")
		}
		return out
	}

	touch(shared)
	if got := leaked(); len(got) != 0 {
		t.Errorf("a shared clone changed its parent's %v", got)
	}
	touch(linked)
	if got := leaked(); !slices.Equal(got, []string{"config", "hooks", "stash"}) {
		t.Errorf("a linked worktree shares config, hooks and stash; the parent has %v", got)
	}
}

func TestSharedCloneRemotes(t *testing.T) {
	clone := publishedClone(t)
	want := mustGit(t, clone, "remote", "get-url", "origin")
	mustGit(t, clone, "branch", "private-idea")

	shared := mustShare(t, clone, "agent/x")
	if got := mustGit(t, shared, "remote", "get-url", "origin"); got != want {
		t.Errorf("origin = %q, want the parent's %q", got, want)
	}
	if refs := mustGit(t, shared, "for-each-ref", "refs/remotes/origin"); strings.Contains(refs, "private-idea") {
		t.Error("the parent's own branch is presented as one the forge has")
	}
	mustGit(t, shared, "commit", "-q", "--allow-empty", "-m", "work")
	mustGit(t, shared, "push", "-q", "origin", "agent/x")

	mustGit(t, clone, "remote", "remove", "origin")
	if remotes := mustGit(t, mustShare(t, clone, "local"), "remote"); remotes != "" {
		t.Errorf("a clone of a clone without an origin has remote %q", remotes)
	}
}

// TestSharedCloneSurvivesAMove: the borrowed objects are found relative to
// the clone, so relocating the parent does not corrupt it.
func TestSharedCloneSurvivesAMove(t *testing.T) {
	clone := publishedClone(t)
	mustShare(t, clone, "agent")
	moved := clone + "-moved"
	if err := os.Rename(clone, moved); err != nil {
		t.Fatal(err)
	}
	mustGit(t, filepath.Join(SharedCloneDir(moved), "agent"), "fsck", "--connectivity-only")
}

func TestRemoveSharedCloneRefusesWork(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		work func(t *testing.T, clone, shared string)
		want string
	}{
		"clean": {work: func(*testing.T, string, string) {}},
		"the parent's own work": {work: func(t *testing.T, clone, _ string) {
			mustGit(t, clone, "tag", "later")
		}},
		"uncommitted": {want: "local changes", work: func(t *testing.T, _, shared string) {
			writeFile(t, filepath.Join(shared, "f"), "x")
		}},
		"stash": {want: "stash", work: func(t *testing.T, _, shared string) {
			writeFile(t, filepath.Join(shared, "f"), "x")
			mustGit(t, shared, "stash", "-u")
		}},
		"commit": {want: "1 unpublished", work: func(t *testing.T, _, shared string) {
			mustGit(t, shared, "commit", "-q", "--allow-empty", "-m", "work")
		}},
		"tag": {want: "local-only tag v9", work: func(t *testing.T, _, shared string) {
			mustGit(t, shared, "tag", "v9")
		}},
		"ignored": {want: "gitignored", work: func(t *testing.T, _, shared string) {
			writeFile(t, filepath.Join(shared, ".git", "info", "exclude"), ".env\n")
			writeFile(t, filepath.Join(shared, ".env"), "x")
		}},
		"a worktree's changes": {want: "linked worktree", work: func(t *testing.T, _, shared string) {
			writeFile(t, filepath.Join(agentWorktree(t, shared, "nested"), "f"), "x")
		}},
		"a shared clone of its own": {want: "1 shared clone", work: func(t *testing.T, _, shared string) {
			mustShare(t, shared, "nested")
		}},
		"a branch the parent deleted": {want: "1 unpublished", work: func(t *testing.T, clone, _ string) {
			mustGit(t, clone, "tag", "-d", "parent-tag")
			mustGit(t, clone, "reset", "-q", "--hard", "origin/main")
		}},
		"submodule check": {want: "submodule", work: func(t *testing.T, _, shared string) {
			old := runGitOutput
			t.Cleanup(func() { runGitOutput = old })
			runGitOutput = failOn(old, "submodule")
			writeFile(t, filepath.Join(shared, ".git", "info", "exclude"), ".gitmodules\n")
			writeFile(t, filepath.Join(shared, ".gitmodules"), "")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			clone := publishedClone(t)
			// Unpublished in the parent, and so no reason to keep the clone.
			mustGit(t, clone, "commit", "-q", "--allow-empty", "-m", "parent")
			mustGit(t, clone, "tag", "parent-tag")
			shared := mustShare(t, clone, "agent")
			tc.work(t, clone, shared)
			err := RemoveSharedClone(ctx, clone, shared, false)
			if tc.want == "" {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if !IsSharedClone(clone, shared) {
				t.Fatal("refused, and removed anyway")
			}
			if err := RemoveSharedClone(ctx, clone, shared, true); err != nil || IsSharedClone(clone, shared) {
				t.Errorf("force: %v", err)
			}
		})
	}
}

func TestRemoveSharedCloneOnlyRemovesOne(t *testing.T) {
	clone := publishedClone(t)
	shared := mustShare(t, clone, "agent")
	link := filepath.Join(SharedCloneDir(clone), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip("no symlinks here")
	}
	for _, path := range []string{clone, SharedCloneDir(clone), filepath.Join(shared, ".git"), link, filepath.Join(shared, "..", "..", "hooks"), "", t.TempDir()} {
		if err := RemoveSharedClone(context.Background(), clone, path, true); err == nil {
			t.Errorf("removed %q", path)
		}
	}
}

// A workspace reached through a link holds the same shared clones, and one
// clone's are not another's.
func TestSharedCloneThroughALink(t *testing.T) {
	clone := publishedClone(t)
	shared, err := CreateSharedClone(context.Background(), clone, "agent")
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(clone, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if !IsSharedClone(link, shared) || !IsSharedClone(clone, SharedClonePath(link, "agent")) {
		t.Error("not recognised through a link")
	}
	if IsSharedClone(publishedClone(t), shared) || IsSharedClone(clone, filepath.Join(shared, "no", "such")) {
		t.Error("recognised where it is not")
	}
}

// TestParentWithSharedCloneIsNotDeletable: the shared clone is inside its
// parent and unreadable without it.
func TestParentWithSharedCloneIsNotDeletable(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	shared := mustShare(t, clone, "agent")
	if held, detail := HasUnpublishedWork(ctx, clone); !held || !strings.Contains(detail, "1 shared clone") {
		t.Errorf("held=%t %q", held, detail)
	}
	if err := RemoveSharedClone(ctx, clone, shared, false); err != nil {
		t.Fatal(err)
	}
	if held, detail := HasUnpublishedWork(ctx, clone); held {
		t.Errorf("still held: %s", detail)
	}
}

func TestCreateSharedCloneRefusals(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	mustShare(t, clone, "a/b")
	linked := filepath.Join(t.TempDir(), "wt")
	mustGit(t, clone, "worktree", "add", "-q", linked)
	for name, tc := range map[string]struct{ repo, branch, want string }{
		"no branch":     {clone, " ", "invalid branch"},
		"an option":     {clone, "--upload-pack=x", "invalid branch"},
		"a climb":       {clone, "../x", "invalid branch"},
		"taken":         {clone, "a-b", "already exists"},
		"a worktree":    {linked, "x", "not a main clone"},
		"a bad refname": {clone, "a b", "create shared clone"},
	} {
		if _, err := CreateSharedClone(ctx, tc.repo, tc.branch); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
	if clones, err := ListSharedClones(clone); err != nil || len(clones) != 1 {
		t.Errorf("a failed creation left something behind: %v, %v", clones, err)
	}
	if clones, err := ListSharedClones(linked); err != nil || clones != nil {
		t.Errorf("a linked worktree has no shared clones: %v, %v", clones, err)
	}
}

// TestConcurrentCreatesKeepTheWinner: the loser cleans up, and must not
// clean up the clone somebody else made and is working in.
func TestConcurrentCreatesKeepTheWinner(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	old := runGitOutput
	t.Cleanup(func() { runGitOutput = old })
	var work string
	runGitOutput = func(ctx context.Context, dir string, args ...string) (string, error) {
		if args[0] == "clone" && work == "" {
			work = "racing"
			if _, err := CreateSharedClone(ctx, clone, "agent"); err == nil {
				t.Error("two calls made the same clone")
			}
		}
		return old(ctx, dir, args...)
	}
	path, err := CreateSharedClone(ctx, clone, "agent")
	if err != nil || !IsSharedClone(clone, path) {
		t.Fatalf("the first call lost its clone: %v", err)
	}
	mustGit(t, path, "log", "-1")
}

// TestSharedCloneOutlivesParentHistory: the parent deletes the branch the
// clone was made from and collects its garbage.
func TestSharedCloneOutlivesParentHistory(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	mustGit(t, clone, "checkout", "-q", "-b", "feat")
	writeFile(t, filepath.Join(clone, "f"), "1")
	mustGit(t, clone, "add", "f")
	mustGit(t, clone, "commit", "-q", "-m", "only here")
	mustGit(t, clone, "remote", "set-head", "origin", "main")
	shared := mustShare(t, clone, "agent")
	if got := mustGit(t, shared, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/main" {
		t.Errorf("the default branch is %s", got)
	}
	collect := func() {
		mustGit(t, clone, "reflog", "expire", "--expire=now", "--all")
		mustGit(t, clone, "gc", "-q", "--prune=now")
	}
	mustGit(t, clone, "checkout", "-q", "main")
	mustGit(t, clone, "branch", "-q", "-D", "feat")
	collect()
	mustGit(t, shared, "fsck", "--connectivity-only")

	if err := RemoveSharedClone(ctx, clone, shared, true); err != nil {
		t.Fatal(err)
	}
	if refs := mustGit(t, clone, "for-each-ref", "refs/corral-clones"); refs != "" {
		t.Errorf("refs left in the parent: %s", refs)
	}
}

// TestSharedCloneOfABloblessClone reads a file neither of them has.
func TestSharedCloneOfABloblessClone(t *testing.T) {
	full := publishedClone(t)
	origin := filepath.Join(filepath.Dir(full), "origin.git")
	for _, body := range []string{"old", "new"} {
		writeFile(t, filepath.Join(full, "f"), body)
		mustGit(t, full, "add", "f")
		mustGit(t, full, "commit", "-q", "-m", body)
	}
	mustGit(t, full, "push", "-q")
	mustGit(t, origin, "config", "uploadpack.allowFilter", "true")
	mustGit(t, origin, "config", "uploadpack.allowAnySHA1InWant", "true")
	blobless := filepath.Join(filepath.Dir(full), "blobless")
	mustGit(t, full, "clone", "-q", "--filter=blob:none", "file://"+filepath.ToSlash(origin), blobless)
	shared := mustShare(t, blobless, "agent")
	if got := mustGit(t, shared, "show", "HEAD~1:f"); got != "old" {
		t.Errorf("got %q", got)
	}
}

func failOn(next func(context.Context, string, ...string) (string, error), command string) func(context.Context, string, ...string) (string, error) {
	return func(ctx context.Context, dir string, args ...string) (string, error) {
		if args[0] == command {
			return "", errors.New("no")
		}
		return next(ctx, dir, args...)
	}
}

func TestSharedCloneFailures(t *testing.T) {
	ctx := context.Background()
	clone := publishedClone(t)
	mustGit(t, clone, "tag", "v1")
	shared := mustShare(t, clone, "agent")
	oldGit, oldWrite := runGitOutput, writeAlternates
	t.Cleanup(func() { runGitOutput, writeAlternates = oldGit, oldWrite })

	runGitOutput = failOn(oldGit, "clone")
	if _, err := CreateSharedClone(ctx, clone, "x"); err == nil {
		t.Error("a failed clone was reported as made")
	}
	runGitOutput = oldGit
	writeAlternates = func(string, []byte, os.FileMode) error { return errors.New("no") }
	if _, err := CreateSharedClone(ctx, clone, "x"); err == nil {
		t.Error("a clone without its objects was reported as made")
	}
	writeAlternates = oldWrite

	for _, command := range []string{"fetch", "show-ref"} {
		runGitOutput = failOn(oldGit, command)
		if held, _ := sharedCloneHoldsCommits(ctx, clone, shared); held != (command == "show-ref") {
			t.Errorf("%s: held=%t", command, held)
		}
	}
	for _, command := range []string{"fetch", "checkout"} {
		runGitOutput = failOn(oldGit, command)
		if _, err := CreateSharedClone(ctx, clone, "x"); err == nil {
			t.Errorf("made a clone although git %s failed", command)
		}
	}
	runGitOutput = failOn(oldGit, "for-each-ref")
	other := mustShare(t, clone, "other")
	if err := RemoveSharedClone(ctx, clone, other, false); err == nil || !strings.Contains(err.Error(), "was removed") {
		t.Errorf("err = %v", err)
	}
	oldRemove := removeClone
	t.Cleanup(func() { removeClone = oldRemove })
	removeClone = func(string) error { return errors.New("no") }
	if err := RemoveSharedClone(ctx, clone, shared, true); err == nil {
		t.Error("a failed removal was reported as done")
	}
	removeClone = oldRemove

	runGitOutput = failOn(oldGit, "rev-list")
	if held, _ := sharedCloneHoldsWork(ctx, clone, shared); !held {
		t.Error("unverifiable commits must hold the clone")
	}
	for _, dir := range []string{clone, shared} {
		runGitOutput = func(ctx context.Context, d string, args ...string) (string, error) {
			if d == dir && args[0] == "show-ref" && args[1] == "--tags" {
				return "", errors.New("no")
			}
			return oldGit(ctx, d, args...)
		}
		if held, _ := sharedCloneHoldsWork(ctx, clone, shared); !held {
			t.Errorf("unverifiable tags in %s must hold the clone", dir)
		}
	}
	runGitOutput = oldGit

	if os.Getuid() != 0 && runtime.GOOS != "windows" { // which has no such mode bits
		closed := publishedClone(t)
		if err := os.Mkdir(SharedCloneDir(closed), 0o500); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateSharedClone(ctx, closed, "x"); err == nil || strings.Contains(err.Error(), "already exists") {
			t.Errorf("err = %v", err)
		}
	}

	// A file where a directory belongs.
	blocked := publishedClone(t)
	writeFile(t, SharedCloneDir(blocked), "")
	if _, err := CreateSharedClone(ctx, blocked, "x"); err == nil {
		t.Error("created a clone under a file")
	}
	if held, detail := HasUnpublishedWork(ctx, blocked); !held || !strings.Contains(detail, "unable to list") {
		t.Errorf("held=%t %q", held, detail)
	}
}

func TestParseIsolation(t *testing.T) {
	for in, want := range map[string]Isolation{"": IsolationWorktree, "worktree": IsolationWorktree, "shared": IsolationShared, "vm": ""} {
		if got, err := ParseIsolation(in); got != want || (err != nil) != (want == "") {
			t.Errorf("ParseIsolation(%q) = %q, %v", in, got, err)
		}
	}
}
