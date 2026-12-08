// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// exactFixture is a clone of an upstream, plus an empty bare destination
// registered as the remote "dest".
func exactFixture(t *testing.T) (workDir, destDir string) {
	t.Helper()
	bareDir, workDir := setupTestRepo(t)
	t.Cleanup(func() { cleanup(t, bareDir); cleanup(t, workDir) })
	destDir = t.TempDir()
	run(t, "git", "-C", destDir, "init", "--bare")
	run(t, "git", "-C", workDir, "remote", "add", "dest", destDir)
	run(t, "git", "-C", workDir, "tag", "-a", "v1", "-m", "v1")
	return workDir, destDir
}

func revParse(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := gitOutput(context.Background(), dir, "rev-parse", rev)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

// TestPushMirrorExactRewindsAndReports: a branch that moved on the
// destination is overwritten, and the overwrite is reported old...new.
func TestPushMirrorExactRewindsAndReports(t *testing.T) {
	ctx := context.Background()
	workDir, destDir := exactFixture(t)
	if forced, err := PushMirrorExact(ctx, workDir, "dest", destDir, nil); err != nil || len(forced) != 0 {
		t.Fatalf("first push: forced=%v err=%v; want nothing forced", forced, err)
	}

	// Someone commits on the destination; the local clone rewrites main.
	other := t.TempDir()
	run(t, "git", "clone", "-q", "-b", "main", destDir, other)
	writeFile(t, filepath.Join(other, "x.txt"), "x")
	run(t, "git", "-C", other, "-c", "user.name=o", "-c", "user.email=o@o", "add", "x.txt")
	run(t, "git", "-C", other, "-c", "user.name=o", "-c", "user.email=o@o", "commit", "-qm", "on dest")
	run(t, "git", "-C", other, "push", "-q", "origin", "main")
	destHead := revParse(t, other, "HEAD")

	forced, err := PushMirrorExact(ctx, workDir, "dest", destDir, nil)
	if err != nil {
		t.Fatalf("PushMirrorExact: %v", err)
	}
	if len(forced) != 1 || !strings.HasPrefix(forced[0], "refs/heads/main "+destHead[:7]) {
		t.Fatalf("forced = %v; want refs/heads/main from %s", forced, destHead[:7])
	}

	local, err := LocalRefs(ctx, workDir)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := RemoteRefs(ctx, workDir, destDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(local, remote) || local["refs/tags/v1"] == "" {
		t.Fatalf("after an exact push local=%v remote=%v; want equal, with the annotated tag", local, remote)
	}
}

// TestPushMirrorWithoutExactRefusesTheRewind is the contrast: the default
// mirror never forces a branch.
func TestPushMirrorWithoutExactRefusesTheRewind(t *testing.T) {
	ctx := context.Background()
	workDir, destDir := exactFixture(t)
	if err := PushMirror(ctx, workDir, "dest", destDir, nil); err != nil {
		t.Fatal(err)
	}
	run(t, "git", "-C", workDir, "commit", "-q", "--amend", "-m", "rewritten")
	if err := PushMirror(ctx, workDir, "dest", destDir, nil); err == nil {
		t.Fatal("PushMirror forced a rewritten branch")
	}
}

func TestStaleBranches(t *testing.T) {
	ctx := context.Background()
	workDir, _ := exactFixture(t)
	if stale, err := StaleBranches(ctx, workDir); err != nil || len(stale) != 0 {
		t.Fatalf("fresh clone: stale=%v err=%v", stale, err)
	}
	run(t, "git", "-C", workDir, "commit", "-q", "--amend", "-m", "rewritten")
	if stale, err := StaleBranches(ctx, workDir); err != nil || !reflect.DeepEqual(stale, []string{"main"}) {
		t.Fatalf("diverged clone: stale=%v err=%v; want [main]", stale, err)
	}
}

func TestForcedUpdates(t *testing.T) {
	out := "To /d\n" +
		"+\trefs/heads/main:refs/heads/main\tabc1234...def5678 (forced update)\n" +
		" \trefs/heads/dev:refs/heads/dev\t111..222\n" +
		"*\trefs/tags/v2:refs/tags/v2\t[new tag]\n" +
		"+\tbroken\n" +
		"+\t:\tx\n" +
		"+\trefs/heads/a:refs/heads/a\t \n" +
		"+\t: \t0\n" +
		"+\tx:a b\t1...2\n" +
		"Done\n"
	got := forcedUpdates(out)
	if !reflect.DeepEqual(got, []string{"refs/heads/main abc1234...def5678"}) {
		t.Fatalf("forcedUpdates = %v", got)
	}
}

func TestExactErrors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	bad := &PushCredential{Username: "u", Secret: "s"}
	if _, err := PushMirrorExact(ctx, dir, "-x", "https://h/r.git", nil); err == nil {
		t.Error("PushMirrorExact accepted an option as a remote name")
	}
	if _, err := PushMirrorExact(ctx, dir, "dest", "https://", bad); err == nil {
		t.Error("PushMirrorExact scoped a credential to a URL with no host")
	}
	if _, err := PushMirrorExact(ctx, dir, "dest", "https://h/r.git", nil); err == nil {
		t.Error("PushMirrorExact succeeded outside a repository")
	}
	if _, err := RemoteRefs(ctx, dir, "https://", bad); err == nil {
		t.Error("RemoteRefs scoped a credential to a URL with no host")
	}
	missing := filepath.Join(dir, "absent")
	if _, err := RemoteRefs(ctx, dir, missing, nil); err == nil {
		t.Error("RemoteRefs listed a destination that does not exist")
	}
	if _, err := LocalRefs(ctx, missing); err == nil {
		t.Error("LocalRefs succeeded outside a repository")
	}
	if _, err := StaleBranches(ctx, missing); err == nil {
		t.Error("StaleBranches succeeded outside a repository")
	}
}
