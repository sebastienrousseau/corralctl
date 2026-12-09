// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"testing"
)

// TestIsEmptyWithADanglingHead: a clone whose HEAD names a branch the
// forge renamed away (master -> main, then pruned) still holds every
// other branch and tag. It is not empty: callers skip an empty repository
// as "no commits yet", so calling it empty silently drops it from a
// mirror and from sync. Both ref storages are covered, because the
// direct reader and git disagree on which one they look at.
func TestIsEmptyWithADanglingHead(t *testing.T) {
	for _, packed := range []bool{false, true} {
		bare, work := setupTestRepo(t)
		if packed {
			run(t, "git", "-C", work, "pack-refs", "--all")
		}
		run(t, "git", "-C", work, "symbolic-ref", "HEAD", "refs/heads/renamed-away")
		if IsEmpty(context.Background(), work) {
			t.Errorf("packed=%t: a repository with branches but a dangling HEAD was called empty", packed)
		}
		cleanup(t, bare)
		cleanup(t, work)
	}
}

// TestIsEmptyWithADanglingHeadAndNoRefs: with no branch or tag at all the
// repository is empty, whatever HEAD names.
func TestIsEmptyWithADanglingHeadAndNoRefs(t *testing.T) {
	bare, work := setupTestRepo(t)
	defer cleanup(t, bare)
	defer cleanup(t, work)
	run(t, "git", "-C", work, "symbolic-ref", "HEAD", "refs/heads/renamed-away")
	run(t, "git", "-C", work, "update-ref", "-d", "refs/heads/main")
	run(t, "git", "-C", work, "pack-refs", "--all")
	if !IsEmpty(context.Background(), work) {
		t.Error("a repository with no branch or tag is empty")
	}
}

// TestIsEmptyAsksGitWhenTheDirectReadCannotDecide: HEAD through a chain
// of symbolic refs is beyond the direct reader, and git resolving it
// means the repository is not empty.
func TestIsEmptyAsksGitWhenTheDirectReadCannotDecide(t *testing.T) {
	bare, work := setupTestRepo(t)
	defer cleanup(t, bare)
	defer cleanup(t, work)
	run(t, "git", "-C", work, "symbolic-ref", "refs/heads/alias", "refs/heads/main")
	run(t, "git", "-C", work, "symbolic-ref", "HEAD", "refs/heads/alias")
	if _, ok := directIsEmpty(work); ok {
		t.Fatal("the direct reader decided a symbolic-ref chain; this test no longer reaches git")
	}
	if IsEmpty(context.Background(), work) {
		t.Error("a repository whose HEAD resolves through a symbolic-ref chain was called empty")
	}
}
