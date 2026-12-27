// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/github"
)

func ownerRun(base, owner string) RunOptions {
	opts := layoutRun(base, "")
	opts.Owner, opts.DoSync = owner, false
	return opts
}

// TestEachOwnerGetsADirectory is the whole path a user with an account and
// an organisation takes: refused, migrated, both cloned, and no later run
// without a --layout moves anything back.
func TestEachOwnerGetsADirectory(t *testing.T) {
	base := t.TempDir()
	ctx := context.Background()
	// The case older releases used, which clone would write as Public/Go.
	makeClone(t, base, "public/go/tool", "git@github.com:acme/tool.git")
	other := forgeRepo("github.com", "beta/tool")

	listing(t, other)
	err := RunE(ctx, ownerRun(base, "beta"))
	if err == nil || !strings.Contains(err.Error(), "migrate --layout by-owner") || !strings.Contains(err.Error(), "acme") {
		t.Fatalf("a second owner should be refused with the way out, got %v", err)
	}
	if entries, _ := os.ReadDir(base); len(entries) != 1 {
		t.Fatalf("the refused run changed the workspace: %v", entries)
	}

	if _, err := MigrateLayout(ctx, base, ByOwnerLayout, false); err != nil {
		t.Fatal(err)
	}
	if err := RunE(ctx, ownerRun(base, "beta")); err != nil {
		t.Fatal(err)
	}
	listing(t, forgeRepo("github.com", "acme/tool"))
	if err := RunE(ctx, ownerRun(base, "acme")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"acme/Public/Go/tool", "beta/Public/Go/tool"} {
		if !isClone(base, rel) {
			t.Errorf("no clone at %s", rel)
		}
	}
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 2 {
		t.Errorf("the workspace should hold the two owners and nothing else: %v, %v", entries, err)
	}
}

func TestResolveLayoutFollowsTheWorkspace(t *testing.T) {
	const hub = "https://github.com/"
	for name, tc := range map[string]struct {
		clones map[string]string
		edit   func(*RunOptions)
		want   string
		refuse string
	}{
		"an empty workspace":              {},
		"an empty workspace, many owners": {edit: func(o *RunOptions) { o.ManyOwners = true }, want: ByOwnerLayout},
		"the owner's own, classic":        {clones: map[string]string{"Public/Go/a": hub + "acme/a"}},
		"classic, many owners":            {clones: map[string]string{"Public/Go/a": hub + "acme/a"}, edit: func(o *RunOptions) { o.ManyOwners = true }},
		"owners already mixed":            {clones: map[string]string{"Public/Go/a": hub + "acme/a", "Forks/Go/b": hub + "beta/b"}},
		"only another owner":              {clones: map[string]string{"Private/Go/b": hub + "beta/b"}, refuse: "beta"},
		"another owner, asked for":        {clones: map[string]string{"Public/Go/b": hub + "beta/b"}, edit: func(o *RunOptions) { o.Layout = defaultLayout }, want: defaultLayout},
		"another owner's adopted work":    {clones: map[string]string{"Work/Go/b": hub + "beta/b"}},
		"a group of the owner":            {clones: map[string]string{"Public/Go/a": hub + "acme/team/a"}},
		"by owner":                        {clones: map[string]string{"beta/Public/Go/b": hub + "beta/b"}, want: ByOwnerLayout},
		"by owner, without languages":     {clones: map[string]string{"acme/public/a": hub + "acme/a"}, want: ByOwnerLayout},
		"by owner, one adopted": {
			clones: map[string]string{"acme/Public/Go/a": hub + "acme/a", "acme/Public/Go/b": hub + "acme/b", "Private/Go/c": hub + "acme/c"},
			want:   ByOwnerLayout,
		},
		"classic, with search results": {
			clones: map[string]string{"Public/Go/a": hub + "acme/a", "beta/Public/Go/b": hub + "beta/b", "beta/Public/Go/c": hub + "beta/c"},
		},
		"as many each way":                  {clones: map[string]string{"Public/Go/a": hub + "acme/a", "acme/Public/Go/b": hub + "acme/b"}},
		"a directory that is not the owner": {clones: map[string]string{"clients/Public/Go/b": hub + "beta/b"}},
		"no owner in the origin":            {clones: map[string]string{"Public/Go/b": "/srv/git/b.git"}},
		"another forge":                     {clones: map[string]string{"Public/Go/b": "https://gitlab.com/beta/b"}, refuse: "gitlab.com"},
		"a search":                          {clones: map[string]string{"Public/Go/b": hub + "beta/b"}, edit: func(o *RunOptions) { o.Owner = "topic:cli" }},
	} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			for rel, origin := range tc.clones {
				makeClone(t, base, rel, origin)
			}
			opts := ownerRun(base, "Acme")
			if tc.edit != nil {
				tc.edit(&opts)
			}
			got, err := resolveLayout(opts, []github.Repo{forgeRepo("github.com", "acme/new")})
			if tc.refuse != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refuse) {
					t.Fatalf("err = %v, want a refusal naming %s", err, tc.refuse)
				}
				return
			}
			if err != nil || got.Layout != tc.want {
				t.Errorf("layout = %q, %v; want %q", got.Layout, err, tc.want)
			}
		})
	}
}

func TestFiledUnderWithoutEvidence(t *testing.T) {
	if _, _, ok := filedUnder("relative", "/absolute"); ok {
		t.Error("unrelated paths have no place")
	}
	base := t.TempDir()
	dir := makeClone(t, base, "Public/Go/a", "https://github.com/acme/a")
	if err := os.Remove(filepath.Join(dir, ".git", "config")); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := filedUnder(base, dir); ok {
		t.Error("a clone without an origin has no owner")
	}
}

// TestMigrateToAnOwnersLowerCaseTree is a template with the fields the
// legacy layout has, which have to be read back from the directories.
func TestMigrateToAnOwnersLowerCaseTree(t *testing.T) {
	base := t.TempDir()
	const hub = "https://github.com/acme/"
	makeClone(t, base, "public/go/a", hub+"a")
	makeClone(t, base, "Private/Docker/b", hub+"b")
	makeClone(t, base, "Public/Objective-Cpp/c", hub+"c")
	makeClone(t, base, "Public/Web/site", hub+"site")
	makeClone(t, base, "Forks/Go/unknown", hub+"unknown")
	makeClone(t, base, "acme/public/bare", hub+"bare")
	for name, private := range map[string]string{"open": "public", "closed": "private"} {
		dir := makeClone(t, base, "Forks/Go/"+name, hub+name)
		if err := writeCloneState(dir, cloneState{Visibility: private}); err != nil {
			t.Fatal(err)
		}
	}
	moves, err := MigrateLayout(context.Background(), base, "{{.Owner}}/{{.Visibility}}/{{.Language}}/{{.Name}}", false)
	if err != nil || len(moves) != 8 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	for _, rel := range []string{
		"acme/public/go/a", "acme/private/dockerfile/b", "acme/public/objective-c++/c",
		"acme/public/go/open", "acme/private/go/closed",
		// Not enough on disk to place these.
		"Public/Web/site", "Forks/Go/unknown", "acme/public/bare",
	} {
		if !isClone(base, rel) {
			t.Errorf("no clone at %s", rel)
		}
	}
}

// TestCloneFilesWhatMigrateCannot: migrate keeps a clone no directory gives
// a language, and says the next clone of its owner files it.
func TestCloneFilesWhatMigrateCannot(t *testing.T) {
	base := t.TempDir()
	makeClone(t, base, "acme/public/tool", "https://github.com/acme/tool.git")
	moves, err := MigrateLayout(context.Background(), base, ByOwnerLayout, false)
	if err != nil || len(moves) != 1 || !strings.Contains(moves[0].Message, "next clone of its owner") {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	listing(t, forgeRepo("github.com", "acme/tool"))
	if err := RunE(context.Background(), ownerRun(base, "acme")); err != nil {
		t.Fatal(err)
	}
	if !isClone(base, "acme/Public/Go/tool") || isClone(base, "acme/public/tool") {
		t.Error("the clone was not filed under its language")
	}
}

func TestBucketDirectory(t *testing.T) {
	for dir, want := range map[string]string{
		"go": "Go", "Go": "Go", "dockerfile": "Docker", "objective-c++": "Objective-Cpp",
		"Objective-Cpp": "Objective-Cpp", "Web": "Web", "my-tools": "my-tools",
	} {
		if got := bucketDirectory(dir); got != want {
			t.Errorf("bucketDirectory(%q) = %q, want %q", dir, got, want)
		}
	}
}
