// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPruneGuardSeesIgnoredFiles: `git status` calls this clone clean, and
// its .env exists nowhere else.
func TestPruneGuardSeesIgnoredFiles(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil { // #nosec G204 -- fixed test arguments
		t.Fatalf("%v: %s", err, out)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		held, detail := localStateCheck(context.Background(), dir)
		if held != (want != "") || !strings.Contains(detail, want) {
			t.Errorf("held=%t %q, want %q", held, detail, want)
		}
	}
	check("")
	write(filepath.Join(".git", "info", "exclude"), ".env\n")
	write(".env", "x")
	check("gitignored")
	write("f", "x")
	check("local changes")
}
