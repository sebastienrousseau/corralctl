// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

// listing makes the next RunE see repos, and clones by writing a config.
func listing(t *testing.T, repos ...github.Repo) {
	t.Helper()
	oldFetch, oldClone, oldTTY := fetchRepos, gitClone, isTerminal
	t.Cleanup(func() { fetchRepos, gitClone, isTerminal = oldFetch, oldClone, oldTTY })
	isTerminal = func(uintptr) bool { return false }
	fetchRepos = func(context.Context, string, github.FetchOptions, string, string) ([]github.Repo, error) {
		return repos, nil
	}
	gitClone = func(_ context.Context, url, dir string, _ git.CloneOptions) error {
		makeClone(t, dir, "", url)
		return nil
	}
}

func forgeRepo(host, path string) github.Repo {
	owner, name, _ := cutLast(path, "/")
	return github.Repo{
		Name: name, Owner: owner, FullName: path, Language: "Go", Visibility: "Public",
		DefaultBranch: "main", CloneURL: "https://" + host + "/" + path + ".git",
	}
}

func layoutRun(base, layout string) RunOptions {
	return RunOptions{Owner: "acme", BaseDir: base, Concurrency: 1, Protocol: "https", Layout: layout, Output: OutputNDJSON}
}

func isClone(base, rel string) bool { return git.IsRepository(filepath.Join(base, rel)) }

// TestTwoForgesShareAWorkspaceAfterMigration is the whole path a user with
// two forges takes: refused, migrated, both forges cloned, nested groups
// apart, and the orphan of one group found although another group still has
// a repository of that name.
func TestTwoForgesShareAWorkspaceAfterMigration(t *testing.T) {
	base := t.TempDir()
	ctx := context.Background()
	makeClone(t, base, "Public/Go/tool", "https://github.com/acme/tool.git")

	platform, web := forgeRepo("gitlab.com", "acme/platform/tool"), forgeRepo("gitlab.com", "acme/web/tool")
	listing(t, platform, web)

	err := RunE(ctx, layoutRun(base, ""))
	if err == nil || !strings.Contains(err.Error(), "corralctl migrate") {
		t.Fatalf("a second forge on the default layout should be refused with the way out, got %v", err)
	}
	if isClone(base, "Public/Go/gitlab.com/acme/web/tool") || !isClone(base, "Public/Go/tool") {
		t.Fatal("the refused run changed the workspace")
	}

	if _, err := MigrateLayout(ctx, base, ByForgeLayout, false); err != nil {
		t.Fatal(err)
	}
	if err := RunE(ctx, layoutRun(base, ByForgeLayout)); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"github.com/acme/tool", "gitlab.com/acme/platform/tool", "gitlab.com/acme/web/tool"} {
		if !isClone(base, "Public/Go/"+rel) {
			t.Errorf("no clone at Public/Go/%s", rel)
		}
	}

	orphans := findOrphansOn("acme", base, []github.Repo{web, forgeRepo("gitlab.com", "acme/platform/api")}, "gitlab", "")
	if len(orphans) != 1 || !strings.HasSuffix(filepath.ToSlash(orphans[0]), "acme/platform/tool") {
		t.Errorf("orphans = %v, want only acme/platform/tool", orphans)
	}

	// Migrating again finds nothing to do.
	moves, err := MigrateLayout(ctx, base, ByForgeLayout, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range moves {
		if m.Action != "KEEP" {
			t.Errorf("a second migration would %s %s", m.Action, m.From)
		}
	}
}

func TestSecondForgeGuardOnlyCountsEvidence(t *testing.T) {
	hub := []github.Repo{forgeRepo("github.com", "acme/new")}
	for name, tc := range map[string]struct {
		rel, origin string
		opts        func(*RunOptions)
		refuse      bool
	}{
		"another forge":             {rel: "Public/Go/a", origin: "https://gitlab.com/acme/a", refuse: true},
		"the same forge":            {rel: "Public/Go/a", origin: "git@github.com:acme/a.git"},
		"the same forge, port 443":  {rel: "Public/Go/a", origin: "ssh://git@ssh.github.com:443/acme/a.git"},
		"an ssh alias":              {rel: "Public/Go/a", origin: "git@work:acme/a.git"},
		"a remote on disk":          {rel: "Public/Go/a", origin: "/srv/git/a.git"},
		"adopted work":              {rel: "Work/Go/a", origin: "https://gitlab.com/acme/a"},
		"outside the layout":        {rel: "notes/a", origin: "https://gitlab.com/acme/a"},
		"a template, any workspace": {rel: "Public/Go/a", origin: "https://gitlab.com/acme/a", opts: func(o *RunOptions) { o.Layout = "{{.Name}}" }},
	} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			makeClone(t, base, tc.rel, tc.origin)
			opts := layoutRun(base, "")
			if tc.opts != nil {
				tc.opts(&opts)
			}
			if err := refuseSecondForge(opts, hub); (err != nil) != tc.refuse {
				t.Errorf("refuse = %v, want %t", err, tc.refuse)
			}
			if err := refuseSecondForge(opts, nil); err != nil {
				t.Errorf("an empty listing adds nothing, got %v", err)
			}
		})
	}
}

func TestClassicCloneHostWithoutEvidence(t *testing.T) {
	if got := classicCloneHost("relative", "/absolute"); got != "" {
		t.Errorf("unrelated paths: %q", got)
	}
	base := t.TempDir()
	dir := makeClone(t, base, "Public/Go/a", "https://gitlab.com/acme/a")
	if err := os.Remove(filepath.Join(dir, ".git", "config")); err != nil {
		t.Fatal(err)
	}
	if got := classicCloneHost(base, dir); got != "" {
		t.Errorf("no origin: %q", got)
	}
}

func TestLayoutRemoteFields(t *testing.T) {
	repo := forgeRepo("gitlab.com", "Acme/Sub/.github")
	got, err := evaluateLayout("{{.Host}}|{{.Namespace}}|{{.Path}}", repo, "acme")
	if err != nil || got != "gitlab.com|Acme/Sub|Acme/Sub/.github" {
		t.Errorf("got %q, %v", got, err)
	}
	// A space is no separator, so a repository may have one in its name.
	repo.CloneURL = "git@gitlab.com:acme/my tool.git"
	if got, err := evaluateLayout("{{.Path}}", repo, "acme"); err != nil || got != "acme/my tool" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, url := range []string{
		"", "/srv/git/tool.git", "https://gitlab.com/tool",
		"https://gitlab.com/acme/../../tool", "https://../acme/tool", "https://gitlab.com/acme//tool",
		"https://gitlab.com/acme/.GIT/tool", `https://gitlab.com/acme/a\b`, "git@gitlab.com:acme/a\x1b[2J",
	} {
		repo.CloneURL = url
		for _, field := range []string{"Host", "Namespace", "Path"} {
			if got, err := evaluateLayout("Public/{{."+field+"}}", repo, "acme"); err == nil {
				t.Errorf("%s of %q rendered %q, want an error", field, url, got)
			}
		}
	}
}

func TestMigrateLayoutDryRunMovesNothing(t *testing.T) {
	base := t.TempDir()
	makeClone(t, base, "Public/Go/tool", "https://github.com/acme/tool.git")
	moves, err := MigrateLayout(context.Background(), base, "{{.Host}}/{{.Owner}}/{{.Name}}/{{.FullName}}", true)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "github.com/acme/tool/acme/tool")
	if len(moves) != 1 || moves[0].Action != "DRY-RUN" || moves[0].To != want {
		t.Errorf("moves = %+v, want one DRY-RUN to %s", moves, want)
	}
	if !isClone(base, "Public/Go/tool") {
		t.Error("a dry run moved the clone")
	}
}

func TestMigrateLayoutKeepsWhatItCannotPlace(t *testing.T) {
	base := t.TempDir()
	makeClone(t, base, "scratch/tool", "https://github.com/acme/tool.git")
	makeClone(t, base, "Public/Go/local", "/srv/git/local.git")
	makeClone(t, base, "Public/node_modules/dep", "https://github.com/acme/dep.git")
	broken := makeClone(t, base, "Public/Go/broken", "")
	if err := os.Remove(filepath.Join(broken, ".git", "config")); err != nil {
		t.Fatal(err)
	}
	moves, err := MigrateLayout(context.Background(), base, ByForgeLayout, false)
	if err != nil || len(moves) != 3 {
		t.Fatalf("moves = %+v, %v; want three kept", moves, err)
	}
	for _, m := range moves {
		if m.Action != "KEEP" || m.Message == "" || !git.IsRepository(m.From) {
			t.Errorf("%+v: want KEEP with a reason and the clone in place", m)
		}
	}
}

func TestMigrateLayoutRefusesBeforeMoving(t *testing.T) {
	for name, tc := range map[string]struct {
		clones map[string]string
		layout string
		want   string
	}{
		"two clones, one target": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool", "Public/Go/b": "https://gitlab.com/acme/Tool"},
			layout: "{{.Collection}}/{{.Name}}", want: "would both be",
		},
		"target taken": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool", "Public/Go/tool": "/srv/git/tool.git"},
			layout: "{{.Collection}}/{{.Bucket}}/{{.Name}}", want: "already exists",
		},
		"target in a clone": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool", "Public/Go/github.com": "/srv/git/x.git"},
			layout: ByForgeLayout, want: "inside the clone",
		},
		"target in another target": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool", "Public/Go/b": "https://github.com/acme/tool/sub"},
			layout: ByForgeLayout, want: "would be inside",
		},
		"a field only a forge knows": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool"},
			layout: "{{.ID}}/{{.Name}}", want: "cannot be applied to clones on disk",
		},
		"escape": {
			clones: map[string]string{"Public/Go/a": "https://github.com/acme/tool"},
			layout: "../{{.Name}}", want: "escapes",
		},
		"bad template": {layout: "{{", want: "invalid layout"},
	} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			for rel, origin := range tc.clones {
				makeClone(t, base, rel, origin)
			}
			_, err := MigrateLayout(context.Background(), base, tc.layout, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
			for rel := range tc.clones {
				if !isClone(base, rel) {
					t.Errorf("%s moved although the migration was refused", rel)
				}
			}
		})
	}
}

func TestMigrateLayoutFailures(t *testing.T) {
	ctx := context.Background()
	if _, err := MigrateLayout(ctx, filepath.Join(t.TempDir(), "none"), ByForgeLayout, false); err == nil {
		t.Error("a missing workspace should be an error, not an empty migration")
	}

	setup := func(t *testing.T) string {
		base := t.TempDir()
		makeClone(t, base, "Public/Go/a", "https://github.com/acme/a")
		return base
	}
	fail := errors.New("no")

	t.Run("walk", func(t *testing.T) {
		old := walkDir
		t.Cleanup(func() { walkDir = old })
		walkDir = func(string, fs.WalkDirFunc) error { return fail }
		if _, err := MigrateLayout(ctx, setup(t), ByForgeLayout, false); !errors.Is(err, fail) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("mkdir", func(t *testing.T) {
		old := mkdirAll
		t.Cleanup(func() { mkdirAll = old })
		mkdirAll = func(string, os.FileMode) error { return fail }
		moves, err := MigrateLayout(ctx, setup(t), ByForgeLayout, false)
		if err == nil || moves[0].Action != "ERROR" {
			t.Errorf("moves = %+v, %v", moves, err)
		}
	})
	t.Run("rename", func(t *testing.T) {
		old := renamePath
		t.Cleanup(func() { renamePath = old })
		renamePath = func(string, string) error { return fail }
		moves, err := MigrateLayout(ctx, setup(t), ByForgeLayout, false)
		if err == nil || moves[0].Action != "ERROR" || moves[0].Message != "no" {
			t.Errorf("moves = %+v, %v", moves, err)
		}
	})
	t.Run("target cannot be checked", func(t *testing.T) {
		base, old := setup(t), statPath
		t.Cleanup(func() { statPath = old })
		statPath = func(p string) (os.FileInfo, error) {
			if p == base {
				return old(p)
			}
			return nil, fail
		}
		if _, err := MigrateLayout(ctx, base, ByForgeLayout, false); err == nil || !strings.Contains(err.Error(), "could not be checked") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("interrupted", func(t *testing.T) {
		base := setup(t)
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		moves, err := MigrateLayout(canceled, base, ByForgeLayout, false)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
		if len(moves) != 1 || moves[0].Action != "KEEP" {
			t.Errorf("a move that was not made is reported as %+v", moves)
		}
		if !isClone(base, "Public/Go/a") {
			t.Error("moved after the interrupt")
		}
	})
	t.Run("unrelated paths", func(t *testing.T) {
		m, err := planLayoutMove("relative", "/absolute", nil)
		if err != nil || m.Action != "KEEP" {
			t.Errorf("%+v, %v", m, err)
		}
	})
}

// Each clone would be, or become, a second copy or a wrong one if moved.
func TestMigrateLayoutLeavesAmbiguousClones(t *testing.T) {
	base := t.TempDir()
	makeClone(t, base, "Public/Go/alias", "git@github-work:acme/alias")
	makeClone(t, base, "Public/Go/.corral-deleting-1-x", "https://github.com/acme/x")
	makeClone(t, base, "Public/Go/port", "ssh://git@ssh.github.com:443/acme/port.git")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(base, link); err != nil {
		t.Skip("no symlinks here")
	}
	moves, err := MigrateLayout(context.Background(), link, ByForgeLayout, false)
	if err != nil || len(moves) != 2 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	if moves[0].Action != "KEEP" || !strings.Contains(moves[0].Message, "ssh alias") {
		t.Errorf("alias: %+v", moves[0])
	}
	for _, rel := range []string{"Public/Go/.corral-deleting-1-x", "Public/Go/github.com/acme/port"} {
		if !isClone(base, rel) {
			t.Errorf("no clone at %s", rel)
		}
	}
}

// TestMigrateLayoutKeepsWorktreesWorking uses real git: a clone's linked
// worktree records absolute paths, which a rename breaks.
func TestMigrateLayoutKeepsWorktreesWorking(t *testing.T) {
	base := t.TempDir()
	repo, linked := filepath.Join(base, "Public/Go/tool"), filepath.Join(t.TempDir(), "wt")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false",
			"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...) // #nosec G204 -- fixed test arguments
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	run(repo, "init", "-q")
	run(repo, "remote", "add", "origin", "https://github.com/acme/tool.git")
	run(repo, "commit", "-q", "--allow-empty", "-m", "one")
	run(repo, "worktree", "add", "-q", linked)

	if _, err := MigrateLayout(context.Background(), base, ByForgeLayout, false); err != nil {
		t.Fatal(err)
	}
	run(linked, "status")
	run(filepath.Join(base, "Public/Go/github.com/acme/tool"), "status")
}

func TestMigrateLayoutRemovesTheDirectoriesItEmptied(t *testing.T) {
	base := t.TempDir()
	makeClone(t, base, "Public/Go/tool", "https://github.com/acme/tool.git")
	makeClone(t, base, "Public/Rust/kept", "/srv/git/kept.git")
	if _, err := MigrateLayout(context.Background(), base, "{{.Host}}/{{.Path}}", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "Public/Go")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Public/Go should be gone, stat: %v", err)
	}
	if !isClone(base, "github.com/acme/tool") || !isClone(base, "Public/Rust/kept") {
		t.Error("a clone went missing")
	}
}
