// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// InspectRepoStatus tolerates every git read failing or answering
// unexpectedly: the field it would have set stays at its zero value.
func TestInspectRepoStatusUnusableAnswers(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		upstream string
		fallback error
		log      string
		logErr   error
	}{
		{name: "short upstream count, log fails", upstream: "1", logErr: errors.New("log failed")},
		{name: "fallback fails, log not a number", fallback: errors.New("rev-list failed"), log: "soon"},
		{name: "fallback fails, epoch zero", fallback: errors.New("rev-list failed"), log: "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oldRun := runGitOutput
			t.Cleanup(func() { runGitOutput = oldRun })
			runGitOutput = func(_ context.Context, _ string, args ...string) (string, error) {
				switch strings.Join(args, " ") {
				case "rev-list --left-right --count @{u}...HEAD":
					if tc.upstream == "" {
						return "", errors.New("no upstream")
					}
					return tc.upstream, nil
				case "rev-list --count --all --not --remotes":
					return "", tc.fallback
				case "log -1 --format=%at":
					return tc.log, tc.logErr
				case "status --porcelain":
					return "", nil
				default:
					return "", errors.New("unavailable")
				}
			}
			st, err := InspectRepoStatus(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			if st != (RepoStatus{}) {
				t.Fatalf("status = %+v, want zero", st)
			}
		})
	}
}
