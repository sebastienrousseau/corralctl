// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindLocalReposReadsTheByOwnerLayout keeps exec's --visibility and
// --language working when each owner has a directory.
func TestFindLocalReposReadsTheByOwnerLayout(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "acme/Private/Go/tool/.git"), 0o750); err != nil {
		t.Fatal(err)
	}
	repos, err := findLocalRepos(base)
	if err != nil || len(repos) != 1 || repos[0].Visibility != "private" || repos[0].Language != "go" {
		t.Errorf("repos = %+v, %v; want one private Go repository", repos, err)
	}
}
