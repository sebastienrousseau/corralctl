// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// addCommit adds a commit to dir, dated at, and returns nothing: the tests
// below read its effect through InspectRepoStatus.
func addCommit(t *testing.T, dir, name string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, "git", "-C", dir, "add", name)
	date := at.UTC().Format(time.RFC3339)
	cmd := exec.Command("git", "-C", dir, "commit", "-q", "-m", name, "--date", date) // #nosec G204 -- test repository directory
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_COMMITTER_DATE="+date)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit failed: %v (%s)", err, out)
	}
}

func inspect(t *testing.T, dir string) RepoStatus {
	t.Helper()
	st, err := InspectRepoStatus(context.Background(), dir)
	if err != nil {
		t.Fatalf("InspectRepoStatus: %v", err)
	}
	return st
}

// TestInspectRepoStatusAheadOnlyIsNotDiverged pins both sides of the
// divergence test: commits ahead of the upstream are unpushed work, and
// with nothing behind they are not a divergence.
func TestInspectRepoStatusAheadOnlyIsNotDiverged(t *testing.T) {
	bare, work := setupTestRepo(t)
	defer cleanup(t, bare)
	defer cleanup(t, work)
	addCommit(t, work, "ahead.txt", time.Now())

	st := inspect(t, work)
	if !st.HasUnpushed || st.UnpushedCount != 1 {
		t.Errorf("HasUnpushed=%t UnpushedCount=%d; want true, 1", st.HasUnpushed, st.UnpushedCount)
	}
	if st.IsDiverged {
		t.Error("a clone only ahead of its upstream is not diverged")
	}
}

// TestInspectRepoStatusBehindOnlyIsNotDiverged: a clone that has only
// fallen behind holds nothing unpushed and has not diverged.
func TestInspectRepoStatusBehindOnlyIsNotDiverged(t *testing.T) {
	bare, work := setupTestRepo(t)
	defer cleanup(t, bare)
	defer cleanup(t, work)
	other := t.TempDir()
	run(t, "git", "clone", "-q", bare, other)
	run(t, "git", "-C", other, "config", "user.name", "Other")
	run(t, "git", "-C", other, "config", "user.email", "other@test.com")
	addCommit(t, other, "upstream.txt", time.Now())
	run(t, "git", "-C", other, "push", "-q", "origin", "main")
	run(t, "git", "-C", work, "fetch", "-q", "origin")

	st := inspect(t, work)
	if st.HasUnpushed || st.IsDiverged {
		t.Errorf("HasUnpushed=%t IsDiverged=%t; a clone only behind has neither", st.HasUnpushed, st.IsDiverged)
	}
}

// TestInspectRepoStatusNoUpstreamAllPublished: with no tracking branch the
// check falls back to commits no remote ref reaches, and a count of zero
// is no unpushed work.
func TestInspectRepoStatusNoUpstreamAllPublished(t *testing.T) {
	bare, work := setupTestRepo(t)
	defer cleanup(t, bare)
	defer cleanup(t, work)
	run(t, "git", "-C", work, "branch", "--unset-upstream")

	st := inspect(t, work)
	if st.HasUnpushed || st.UnpushedCount != 0 {
		t.Errorf("HasUnpushed=%t UnpushedCount=%d; every commit is on a remote", st.HasUnpushed, st.UnpushedCount)
	}
}

// TestInspectRepoStatusRecentWorkIsNotDormant pins the 60-day threshold
// from below: work from today and from three days ago is not dormant.
func TestInspectRepoStatusRecentWorkIsNotDormant(t *testing.T) {
	for _, age := range []time.Duration{0, 3 * 24 * time.Hour} {
		bare, work := setupTestRepo(t)
		addCommit(t, work, "recent.txt", time.Now().Add(-age))
		if st := inspect(t, work); st.IsDormant {
			t.Errorf("a clone whose last commit is %s old is not dormant", age)
		}
		cleanup(t, bare)
		cleanup(t, work)
	}
}
