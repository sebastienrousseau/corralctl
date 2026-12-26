// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// pinned pins dir, whose parent stands in for the workspace root.
func pinned(t *testing.T, dir string) *pinnedClone {
	t.Helper()
	canon, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := pinClone(filepath.Dir(canon), canon)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pin.close)
	return pin
}

// swapFixture is a workspace with a clone to delete and a sibling
// collection holding one of the same name, which must survive.
func swapFixture(t *testing.T) (base, parent, sibling string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("an open directory cannot be renamed on Windows")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	makeFakeRepo(t, base, "Public", "go", "alpha", "", "")
	makeFakeRepo(t, base, "Private", "go", "alpha", "", "")
	safeGuards(t)
	return base, filepath.Join(base, "Public", "go"), filepath.Join(base, "Private", "go")
}

// swapForLink moves dir aside and leaves a symbolic link to target.
func swapForLink(t *testing.T, dir, target string) {
	t.Helper()
	if err := os.Rename(dir, dir+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
}

func mustExist(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s must survive: %v", path, err)
	}
}

// TestDeleteIsNotRedirectedByASwappedParent is SEC-5's last step. The
// directory above the clone becomes a link to another collection after the
// checks pass; looked up by path again, the rename and the removal would
// land on that collection's clone of the same name.
func TestDeleteIsNotRedirectedByASwappedParent(t *testing.T) {
	base, parent, sibling := swapFixture(t)
	h, _ := mutationHarness(t, base, true)
	calls := 0
	// The last guard of the first pass: the swap lands before staging.
	stubSeam(t, &hasIgnoredContent, func(context.Context, string) (bool, string) {
		if calls++; calls == 1 {
			swapForLink(t, parent, sibling)
		}
		return false, ""
	})

	out, isErr := h.callTool("corral_delete_repo", map[string]any{"query": "Public/go/alpha"})
	if !isErr {
		t.Fatalf("a redirected deletion must refuse: %s", out)
	}
	mustExist(t, filepath.Join(sibling, "alpha", ".git"))
	mustExist(t, filepath.Join(parent+".moved", "alpha", ".git"))
}

// A swap made while the second pass of the guards runs is refused too: git
// may have been looking at another clone.
func TestDeleteRefusesASwapDuringTheSecondChecks(t *testing.T) {
	base, parent, sibling := swapFixture(t)
	h, _ := mutationHarness(t, base, true)
	calls := 0
	stubSeam(t, &hasIgnoredContent, func(context.Context, string) (bool, string) {
		if calls++; calls == 2 {
			swapForLink(t, parent, sibling)
		}
		return false, ""
	})

	out, isErr := h.callTool("corral_delete_repo", map[string]any{"query": "Public/go/alpha"})
	if !isErr {
		t.Fatalf("a swap during the checks must refuse: %s", out)
	}
	if !strings.Contains(out, "after staging") {
		t.Errorf("the refusal should say when it was detected: %s", out)
	}
	mustExist(t, filepath.Join(sibling, "alpha", ".git"))
	mustExist(t, filepath.Join(parent+".moved", "alpha", ".git"))
}

// The clone itself replaced by a link to a sibling: neither is deleted.
func TestDeleteRefusesACloneSwappedForALink(t *testing.T) {
	base, parent, sibling := swapFixture(t)
	h, _ := mutationHarness(t, base, true)
	calls := 0
	stubSeam(t, &hasIgnoredContent, func(context.Context, string) (bool, string) {
		if calls++; calls == 1 {
			swapForLink(t, filepath.Join(parent, "alpha"), filepath.Join(sibling, "alpha"))
		}
		return false, ""
	})

	out, isErr := h.callTool("corral_delete_repo", map[string]any{"query": "Public/go/alpha"})
	if !isErr || !strings.Contains(out, errCloneMoved.Error()) {
		t.Fatalf("a swapped clone must refuse and say so: %s", out)
	}
	mustExist(t, filepath.Join(sibling, "alpha", ".git"))
	mustExist(t, filepath.Join(parent, "alpha.moved", ".git"))
}

func TestPinCloneReportsFailures(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pinClone(base, filepath.Join(base, "absent")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing clone: %v", err)
	}
	if _, err := pinClone(base, filepath.Join(base, "absent", "clone")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing parent: %v", err)
	}
	stubSeam(t, &relSafePath, func(string, string) (string, error) { return "", errors.New("no relation") })
	if _, err := pinClone(base, filepath.Join(base, "x")); err == nil {
		t.Error("an unrelated path was pinned")
	}
}

func TestVerifyReportsAMissingName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "clone")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	pin := pinned(t, dir)
	if err := pin.verify("absent"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
	pin.dir = filepath.Join(pin.dir, "elsewhere")
	if err := pin.verify("clone"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
}

// A clone that vanishes between the lookup and the pin is refused, and the
// refusal is audited.
func TestDeleteRefusesACloneItCannotPin(t *testing.T) {
	base := t.TempDir()
	repo := makeFakeRepo(t, base, "Public", "go", "alpha", "", "")
	h, audit := mutationHarness(t, base, true)
	if _, isErr := h.callTool("corral_find_repo", map[string]any{"query": "alpha"}); isErr {
		t.Fatal("fixture should be findable")
	}
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	if out, isErr := h.callTool("corral_delete_repo", map[string]any{"query": "alpha"}); !isErr {
		t.Fatalf("a missing clone was deleted: %s", out)
	}
	recs := auditRecords(t, audit)
	if len(recs) == 0 || recs[len(recs)-1].Result != "refused" {
		t.Errorf("refusal should be audited, got %+v", recs)
	}
}

// An agent writes in its worktree after the first checks, as it may while a
// person is asked. Staging renames the clone, which breaks the paths git
// recorded for the worktree; the second checks must find it all the same.
func TestDeleteSeesWorktreeWorkAfterStaging(t *testing.T) {
	base, parent, _ := swapFixture(t)
	clone := filepath.Join(parent, "alpha")
	wt := filepath.Join(clone, ".git", "corral-worktrees", "agent")
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "one"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
		{"worktree", "add", "-q", "--detach", wt},
	} {
		if out, err := exec.Command("git", append([]string{"-C", clone}, args...)...).CombinedOutput(); err != nil { // #nosec G204 -- fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	h, _ := mutationHarness(t, base, true)
	calls := 0
	stubSeam(t, &hasIgnoredContent, func(context.Context, string) (bool, string) {
		if calls++; calls == 1 {
			if err := os.WriteFile(filepath.Join(wt, "notes"), []byte("only copy"), 0o600); err != nil {
				t.Error(err)
			}
		}
		return false, ""
	})
	stubSeam(t, &hasUnpushedCommits, git.HasUnpublishedWork)

	out, isErr := h.callTool("corral_delete_repo", map[string]any{"query": "Public/go/alpha"})
	if !isErr || !strings.Contains(out, "linked worktree") {
		t.Errorf("want a refusal naming the worktree: %s", out)
	}
	mustExist(t, filepath.Join(wt, "notes"))
}
