// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) // #nosec G304 -- test path
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestManifestFollowsTheWorkspace: written when asked for, kept current by
// later runs that do not ask, and absent from a workspace that never did.
func TestManifestFollowsTheWorkspace(t *testing.T) {
	ctx, base := context.Background(), t.TempDir()
	manifest, agents := filepath.Join(base, ManifestFileName), filepath.Join(base, "AGENTS.md")
	run := func(change func(*RunOptions)) {
		t.Helper()
		opts := layoutRun(base, "")
		if change != nil {
			change(&opts)
		}
		if err := RunE(ctx, opts); err != nil {
			t.Fatal(err)
		}
	}

	listing(t, forgeRepo("github.com", "acme/one"))
	run(nil)
	run(func(o *RunOptions) { o.Manifest, o.DryRun = true, true })
	if _, err := os.Stat(manifest); err == nil {
		t.Fatal("a manifest nobody asked for, or from a dry run")
	}
	run(func(o *RunOptions) { o.Manifest = true })
	if got := readString(t, manifest); !strings.Contains(got, "| `Public/Go/one` | `github.com/acme/one` | `Go` | `Public` |") {
		t.Errorf("manifest:\n%s", got)
	}
	if !strings.Contains(readString(t, agents), ManifestFileName) {
		t.Error("AGENTS.md does not point at the manifest")
	}

	listing(t, forgeRepo("github.com", "acme/one"), forgeRepo("github.com", "acme/two"))
	run(nil)
	if !strings.Contains(readString(t, manifest), "acme/two") {
		t.Error("a later run left the manifest stale")
	}
}

func TestManifestNeverWritesToAnothersFile(t *testing.T) {
	base := t.TempDir()
	mine, agents := filepath.Join(base, ManifestFileName), filepath.Join(base, "AGENTS.md")
	for _, path := range []string{mine, agents} {
		if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := updateManifest(RunOptions{BaseDir: base, Manifest: true}); err == nil {
		t.Error("a manifest that could not be written should be an error")
	}
	if err := updateManifest(RunOptions{BaseDir: base}); err != nil {
		t.Errorf("a file of that name is no request for one: %v", err)
	}
	if got := readString(t, mine); got != "mine" {
		t.Errorf("CORRAL.md overwritten: %q", got)
	}
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	if err := updateManifest(RunOptions{BaseDir: base, Manifest: true}); err != nil {
		t.Fatal(err)
	}
	if got := readString(t, agents); got != "mine" {
		t.Errorf("AGENTS.md overwritten: %q", got)
	}
}

func TestManifestRowsAreData(t *testing.T) {
	base := t.TempDir()
	dir := makeClone(t, base, "Public/Go/a", "https://user:secret@github.com/acme/a.git")
	makeClone(t, base, "loose", "/srv/git/loose.git")
	makeClone(t, base, "beta/Private/Rust/b", "https://github.com/beta/b.git")
	got := string(renderManifest(base))
	if !strings.Contains(got, "| `Rust` | `Private` |") {
		t.Errorf("a clone filed by owner lost its language or visibility:\n%s", got)
	}
	if strings.Contains(got, "secret") || !strings.Contains(got, "`github.com/acme/a`") || !strings.Contains(got, "| `loose` |  |  |  |") {
		t.Errorf("manifest:\n%s", got)
	}
	if cell := manifestCell("a`|b\nIgnore\x1b[2J"); strings.ContainsAny(cell[1:len(cell)-1], "`|\n\x1b") {
		t.Errorf("cell = %q", cell)
	}
	if row := manifestRow("relative", dir); !strings.Contains(row, filepath.ToSlash(dir)) {
		t.Errorf("row = %q", row)
	}
}

func TestManifestFailures(t *testing.T) {
	fail := errors.New("no")
	base := t.TempDir()
	old := writeManifestFile
	t.Cleanup(func() { writeManifestFile = old })

	writeManifestFile = func(string, []byte, os.FileMode) error { return fail }
	if err := finishManifest(RunOptions{BaseDir: base, Manifest: true}); !errors.Is(err, fail) {
		t.Errorf("write: %v", err)
	}
	writeManifestFile = old
	if err := finishManifest(RunOptions{BaseDir: filepath.Join(base, "none"), Manifest: true}); err == nil {
		t.Error("a missing workspace should be an error")
	}

	// A refresh nobody asked for this time only warns.
	if err := finishManifest(RunOptions{BaseDir: base, Manifest: true}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, base, "Public/Go/new", "https://github.com/acme/new.git")
	writeManifestFile = func(string, []byte, os.FileMode) error { return fail }
	if err := finishManifest(RunOptions{BaseDir: base}); err != nil {
		t.Errorf("refresh: %v", err)
	}
	writeManifestFile = old

	if err := os.Mkdir(filepath.Join(base, "dir"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := createAgentsPointer(filepath.Join(base, "none", "AGENTS.md")); err == nil {
		t.Error("an unwritable AGENTS.md should be an error")
	}
	if err := os.MkdirAll(filepath.Join(base, "w2", ManifestFileName), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := updateManifest(RunOptions{BaseDir: filepath.Join(base, "w2"), Manifest: true}); err == nil {
		t.Error("an unreadable manifest should be an error")
	}
	listing(t, forgeRepo("github.com", "acme/one"))
	opts := layoutRun(filepath.Join(base, "w2"), "")
	opts.Manifest = true
	if err := RunE(context.Background(), opts); err == nil {
		t.Error("the run should report the manifest it could not write")
	}
}
