// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// The model of proofs/Corralctl/Config.lean, for which it is proved that a
// comment, a value or a header cannot hide the entry after it.
func TestRiskyKeysMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "config", 2) {
		want := r.List(1)
		slices.Sort(want)
		got := slices.Sorted(slices.Values(riskyKeys(r.Text(0))))
		if !slices.Equal(slices.Compact(got), slices.Compact(want)) {
			t.Errorf("riskyKeys(%s) = %q, model says %q", r.Cols[0], got, want)
		}
	}
}

// proofs/Corralctl/Identity.lean: one identity is one repository, however its
// URL is spelled.
func TestCanonicalRemoteMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "identity", 2) {
		if got := CanonicalRemote(r.Text(0)); got != r.Text(1) {
			t.Errorf("CanonicalRemote(%q) = %q, model says %q", r.Text(0), got, r.Text(1))
		}
	}
}

// gitAnswers stubs what git answers, by the start of its arguments.
func gitAnswers(t *testing.T, answers map[string]func() (string, error)) {
	t.Helper()
	old := runGitOutput
	t.Cleanup(func() { runGitOutput = old })
	runGitOutput = func(_ context.Context, _ string, args ...string) (string, error) {
		line := strings.Join(args, " ")
		for prefix, answer := range answers {
			if strings.HasPrefix(line, prefix) {
				return answer()
			}
		}
		t.Fatalf("unexpected git %s", line)
		return "", nil
	}
}

func says(out string, err error) func() (string, error) {
	return func() (string, error) { return out, err }
}

// exitOne is the error of a git command that exits 1, its "no such thing".
func exitOne(t *testing.T) error {
	t.Helper()
	err := exec.Command("git", "config", "--file", os.DevNull, "--get", "no.such").Run() // #nosec G204 -- fixed test arguments
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 1 {
		t.Fatalf("git config --get of a missing key: %v, want exit 1", err)
	}
	return err
}

// proofs/Corralctl/Guards.lean: a clone is deletable only when every check
// ran and found nothing.
func TestHasUnpublishedWorkMatchesModel(t *testing.T) {
	none, broken := exitOne(t), errors.New("git broke")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitmodules"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	type answers = map[string]func() (string, error)
	tree := answers{"clean": says("", nil), "work": says(" M a\n", nil), "unknown": says("", broken)}
	stash := answers{"clean": says("", none), "work": says("abc\n", nil), "unknown": says("", broken)}
	modules := answers{"clean": says("\n", nil), "work": says("sub:2\n", nil), "unknown": says("", broken)}
	commits := answers{"clean": says("0\n", nil), "work": says("3\n", nil), "unknown": says("", broken)}
	remote := answers{"clean": says("abc refs/tags/v1\n", nil), "work": says("", nil), "unknown": says("", broken)}
	for _, r := range leanvec.Rows(t, "unpublished", 6) {
		gitAnswers(t, answers{
			"status": tree[r.Cols[0]], "rev-parse": stash[r.Cols[1]], "submodule": modules[r.Cols[2]],
			"rev-list": commits[r.Cols[3]], "show-ref": says("abc refs/tags/v1\n", nil), "ls-remote": remote[r.Cols[4]],
		})
		if got, detail := HasUnpublishedWork(context.Background(), dir); got != r.Bool(5) || got != (detail != "") {
			t.Errorf("%q: HasUnpublishedWork = %t, %q", r.Cols, got, detail)
		}
	}
}

// proofs/Corralctl/Guards.lean: a pull runs only when upstream has every
// commit of the branch.
func TestPullRefusalMatchesModel(t *testing.T) {
	broken := errors.New("git broke")
	idle, busy := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(busy, "rebase-merge"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, r := range leanvec.Rows(t, "pull", 4) {
		where, ahead := says(idle+"\n", nil), says(r.Cols[2]+"\n", nil)
		if r.Bool(1) {
			where = says(busy+"\n", nil)
		}
		if !r.Bool(0) {
			where = says("", broken)
		}
		if r.Cols[2] == "unknown" {
			ahead = says("", broken)
		}
		gitAnswers(t, map[string]func() (string, error){"rev-parse": where, "rev-list": ahead})
		if got := pullRefusal(context.Background(), idle); (got != "") != r.Bool(3) {
			t.Errorf("%q: pullRefusal = %q", r.Cols, got)
		}
	}
}
