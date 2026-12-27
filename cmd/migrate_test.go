// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/engine"
	gitutil "github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

func resetMigrate(t *testing.T) {
	t.Helper()
	oldDry, oldYes, oldOut, oldLayout, oldRun := dryRun, assumeYes, migrateOutput, migrateLayout, runLayoutMigration
	t.Cleanup(func() {
		dryRun, assumeYes, migrateOutput, migrateLayout, runLayoutMigration = oldDry, oldYes, oldOut, oldLayout, oldRun
	})
}

func TestMigrateNeedsAnExplicitChoice(t *testing.T) {
	resetMigrate(t)
	for _, tc := range []struct {
		dry, yes bool
		output   string
		ok       bool
	}{
		{output: "text"}, {dry: true, output: "text", ok: true}, {yes: true, output: "json", ok: true}, {dry: true, output: "xml"},
	} {
		dryRun, assumeYes, migrateOutput = tc.dry, tc.yes, tc.output
		if err := migrateCmd.PreRunE(migrateCmd, nil); (err == nil) != tc.ok {
			t.Errorf("%+v: err = %v", tc, err)
		}
	}
}

func TestMigrateMovesAndReports(t *testing.T) {
	resetMigrate(t)
	root := t.TempDir()
	makeLocalRepo(t, root, "Public/Go/tool", "https://github.com/acme/tool.git")
	makeLocalRepo(t, root, "notes/x", "https://github.com/acme/x.git")

	dryRun, migrateOutput = true, "json"
	out := captureStdout(t, func() {
		if err := migrateCmd.RunE(migrateCmd, []string{root}); err != nil {
			t.Fatal(err)
		}
	})
	var moves []engine.LayoutMove
	if err := json.Unmarshal([]byte(out), &moves); err != nil || len(moves) != 2 || moves[0].Action != "DRY-RUN" {
		t.Fatalf("moves = %+v, %v", moves, err)
	}

	dryRun, migrateOutput = false, "text"
	out = captureStdout(t, func() {
		if err := migrateCmd.RunE(migrateCmd, []string{root}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "0 to move, 1 moved, 1 kept, 0 failed") {
		t.Errorf("output = %q", out)
	}
	if !gitutil.IsRepository(filepath.Join(root, "Public/Go/github.com/acme/tool")) {
		t.Error("the clone did not move")
	}
}

func TestMigrateReportsFailures(t *testing.T) {
	resetMigrate(t)
	fail := errors.New("no")
	migrateOutput = "text"
	runLayoutMigration = func(context.Context, string, string, bool) ([]engine.LayoutMove, error) { return nil, fail }
	if out := captureStdout(t, func() {
		if err := migrateCmd.RunE(migrateCmd, nil); !errors.Is(err, fail) {
			t.Errorf("err = %v", err)
		}
	}); out != "" {
		t.Errorf("a refused migration printed %q", out)
	}
	runLayoutMigration = func(context.Context, string, string, bool) ([]engine.LayoutMove, error) {
		return []engine.LayoutMove{{From: "a", To: "b", Action: "ERROR", Message: "busy"}}, fail
	}
	out := captureStdout(t, func() {
		if err := migrateCmd.RunE(migrateCmd, nil); !errors.Is(err, fail) {
			t.Errorf("err = %v", err)
		}
	})
	if !strings.Contains(out, "a -> b: busy") || !strings.Contains(out, "1 failed") {
		t.Errorf("output = %q", out)
	}
}

// TestPruneTellsNestedGroupsApart: prune must find and remove the clone of
// one group's repository and leave its namesake in another group alone.
func TestPruneTellsNestedGroupsApart(t *testing.T) {
	resetMigrate(t)
	root := t.TempDir()
	gone := makeLocalRepo(t, root, "Public/Go/gitlab.com/acme/a/b/c/d/tool", "https://gitlab.com/acme/a/b/c/d/tool.git")
	makeLocalRepo(t, root, "Public/Go/gitlab.com/acme/web/tool", "https://gitlab.com/acme/web/tool.git")
	makeLocalRepo(t, root, "Public/Go/github.com/acme/tool", "https://github.com/acme/tool.git")

	oldBase, oldOutput, oldForge := baseDir, pruneOutput, forgeName
	oldFetch, oldCheck, oldRemove := opsFetchRepos, localStateCheck, removeAll
	t.Cleanup(func() {
		baseDir, pruneOutput, forgeName = oldBase, oldOutput, oldForge
		opsFetchRepos, localStateCheck, removeAll = oldFetch, oldCheck, oldRemove
	})
	baseDir, dryRun, assumeYes, pruneOutput, forgeName = root, false, true, "text", "gitlab"
	opsFetchRepos = func(context.Context, string, github.FetchOptions) ([]github.Repo, error) {
		// api is what shows that acme/a/b/c/d is still this owner's group:
		// prune leaves a group the listing no longer names alone.
		return []github.Repo{
			{Name: "tool", Owner: "acme/web", CloneURL: "https://gitlab.com/acme/web/tool.git"},
			{Name: "api", Owner: "acme/a/b/c/d", CloneURL: "https://gitlab.com/acme/a/b/c/d/api.git"},
		}, nil
	}
	localStateCheck = func(context.Context, string) (bool, string) { return false, "" }
	var removed []string
	removeAll = func(path string) error { removed = append(removed, path); return nil }
	if err := pruneCmd.RunE(pruneCmd, []string{"acme"}); err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != gone {
		t.Errorf("removed %v, want only %s", removed, gone)
	}
}
