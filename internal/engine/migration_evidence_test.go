// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

// diagnosticsOf runs fn and returns what it wrote through diag.
func diagnosticsOf(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	diag.SetOutput(&buf)
	t.Cleanup(func() { diag.SetOutput(nil) })
	fn()
	return buf.String()
}

// stdoutOf runs fn and returns what it printed.
func stdoutOf(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	fn()
	_ = w.Close()
	out, _ := io.ReadAll(r)
	return string(out)
}

// TestMigrateLegacyWarnsOnlyWhenTheMoveFails pins the warning to the
// failure: a move that happens is silent, and one refused by the
// filesystem is named, so a clone left behind is never left unexplained.
func TestMigrateLegacyWarnsOnlyWhenTheMoveFails(t *testing.T) {
	repo := migratableRepo()
	setup := func(t *testing.T) (base, legacy, target string) {
		base = t.TempDir()
		legacy = filepath.Join(base, normalizeLanguage(repo.Language), repo.Name)
		if err := os.MkdirAll(legacy, 0o750); err != nil {
			t.Fatal(err)
		}
		writeCloneFixture(t, legacy, "https://github.com/acme/myrepo.git")
		return base, legacy, filepath.Join(base, repositoryCollection(repo), repositoryBucket(repo), repo.Name)
	}

	base, _, target := setup(t)
	if out := diagnosticsOf(t, func() { migrateLegacy(base, []github.Repo{repo}) }); out != "" {
		t.Errorf("a successful migration warned: %q", out)
	}
	if _, err := os.Stat(filepath.Join(target, ".git")); err != nil {
		t.Fatalf("the clone was not migrated: %v", err)
	}

	base, legacy, target := setup(t)
	if err := os.MkdirAll(target, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "occupied.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := diagnosticsOf(t, func() { migrateLegacy(base, []github.Repo{repo}) })
	if !strings.Contains(out, "failed migrating "+legacy) {
		t.Errorf("a refused migration was not reported: %q", out)
	}
}

func TestRepoNameFromURLAtTheFirstByte(t *testing.T) {
	for in, want := range map[string]string{"/repo.git": "repo", ":repo": "repo", "repo": "repo"} {
		if got := repoNameFromURL(in); got != want {
			t.Errorf("repoNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFindOrphansMatchesByIdentityAlone: a clone whose directory and
// remote name differ in case from the listing is still that repository,
// because its canonical remote identity matches. Name lookups alone are
// case-sensitive and would report it as an orphan.
func TestFindOrphansMatchesByIdentityAlone(t *testing.T) {
	root := t.TempDir()
	makeClone(t, root, "Public/Go/legacy-dir", "git@github.com:acme/API.git")
	repos := []github.Repo{{Name: "api", Owner: "acme", FullName: "acme/api", CloneURL: "https://github.com/acme/api.git"}}
	if got := findOrphansOn("acme", root, repos, "", ""); len(got) != 0 {
		t.Fatalf("findOrphans = %v, want none: the remote identity names a listed repository", got)
	}
}

// TestFindOrphansOnASelfHostedForge: the owner's namespace is derived from
// the listed clone URLs, so orphans are found on a host no forge declares.
func TestFindOrphansOnASelfHostedForge(t *testing.T) {
	root := t.TempDir()
	makeClone(t, root, "Public/Go/api", "https://git.example.test/acme/api.git")
	gone := makeClone(t, root, "Public/Go/retired", "https://git.example.test/acme/retired.git")
	repos := []github.Repo{{Name: "api", Owner: "acme", CloneURL: "https://git.example.test/acme/api.git"}}
	if got := findOrphansOn("acme", root, repos, "", ""); len(got) != 1 || got[0] != gone {
		t.Fatalf("findOrphans = %v, want exactly [%s]", got, gone)
	}
}

func TestEmitOrphansSaysWhenThereAreNone(t *testing.T) {
	if out := stdoutOf(t, func() { emitOrphans("acme", nil) }); !strings.Contains(out, "No orphaned repositories found for acme.") {
		t.Errorf("no-orphan message missing:\n%s", out)
	}
	out := stdoutOf(t, func() { emitOrphans("acme", []string{"/x/retired"}) })
	if !strings.Contains(out, "Orphan found: /x/retired") || strings.Contains(out, "No orphaned") {
		t.Errorf("orphan listing wrong:\n%s", out)
	}
}

type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

// TestEmitOrphanReportKeepsTheFirstEncodeError: NDJSON orphan lines that
// cannot be written fail the run with the first error, and lines that can
// be written raise none.
func TestEmitOrphanReportKeepsTheFirstEncodeError(t *testing.T) {
	root := t.TempDir()
	makeClone(t, root, "Public/Go/one", "https://github.com/acme/one.git")
	makeClone(t, root, "Public/Go/two", "https://github.com/acme/two.git")
	opts := RunOptions{Owner: "acme", BaseDir: root, Orphans: true, Output: OutputNDJSON}
	repos := []github.Repo{{Name: "kept", Owner: "acme", CloneURL: "https://github.com/acme/kept.git"}}

	var ok runOutcome
	var buf bytes.Buffer
	if got := emitOrphanReport(opts, repos, &ok, json.NewEncoder(&buf)); len(got) != 2 || ok.outputErr != nil {
		t.Fatalf("orphans %v, outputErr %v; want 2 and none", got, ok.outputErr)
	}
	if n := strings.Count(buf.String(), `"ORPHAN"`); n != 2 {
		t.Errorf("wrote %d ORPHAN lines, want 2:\n%s", n, buf.String())
	}

	first := errors.New("disk full")
	var failed runOutcome
	emitOrphanReport(opts, repos, &failed, json.NewEncoder(failingWriter{first}))
	if !errors.Is(failed.outputErr, first) {
		t.Errorf("outputErr = %v, want %v", failed.outputErr, first)
	}
}
