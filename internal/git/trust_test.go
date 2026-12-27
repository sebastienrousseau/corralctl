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

// plantCleanFilter gives workDir a local filter whose clean command
// touches marker, attaches it to a tracked file and edits that file
// without changing its size, which is when git status must run the
// filter to decide whether the content changed.
func plantCleanFilter(t *testing.T, workDir, marker string) {
	t.Helper()
	writeFile(t, filepath.Join(workDir, ".gitattributes"), "a.txt filter=x\n")
	writeFile(t, filepath.Join(workDir, "a.txt"), "hi\n")
	run(t, "-C", workDir, "add", ".gitattributes", "a.txt")
	run(t, "-C", workDir, "commit", "-m", "attrs")
	run(t, "-C", workDir, "config", "filter.x.clean", "sh -c 'touch \""+marker+"\"; cat'")
	writeFile(t, filepath.Join(workDir, "a.txt"), "hX\n")
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestLocalConfigProgramDoesNotRun is the reproduction: on 0.0.60 the
// clean filter ran on the guard's `git status` despite hardeningArgs,
// because no -c override can disarm every filter driver.
func TestLocalConfigProgramDoesNotRun(t *testing.T) {
	bareDir, workDir := setupTestRepo(t)
	defer cleanup(t, bareDir)
	defer cleanup(t, workDir)
	marker := filepath.Join(t.TempDir(), "filter_ran")
	plantCleanFilter(t, workDir, marker)

	unpublished, reason := HasUnpublishedWork(context.Background(), workDir)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a clean filter named in the clone's own config ran")
	}
	if !unpublished || !strings.Contains(reason, "filter.<name>.clean") {
		t.Fatalf("HasUnpublishedWork = %v, %q; want a refusal naming the key", unpublished, reason)
	}
}

// TestTrustedLocalConfigRuns: a path listed in the user's global
// corral.trustLocalConfig is run as before.
func TestTrustedLocalConfigRuns(t *testing.T) {
	bareDir, workDir := setupTestRepo(t)
	defer cleanup(t, bareDir)
	defer cleanup(t, workDir)
	marker := filepath.Join(t.TempDir(), "filter_ran")
	plantCleanFilter(t, workDir, marker)
	stubTrusted(t, workDir)

	if _, err := runGitOutput(context.Background(), workDir, "status", "--porcelain"); err != nil {
		t.Fatalf("status in a trusted clone failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("a trusted clone's filter did not run; trust had no effect")
	}
}

func stubTrusted(t *testing.T, paths ...string) {
	t.Helper()
	old := trustedLocalConfig
	t.Cleanup(func() { trustedLocalConfig = old })
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p != "*" {
			p = cleanAbs(p)
		}
		set[p] = true
	}
	trustedLocalConfig = func() map[string]bool { return set }
}

func TestCheckLocalConfigError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(dir, "config"), "[core]\n\tsshCommand = evil\n")
	stubTrusted(t)
	err := checkLocalConfig(dir)
	var u *UntrustedConfigError
	if !errors.As(err, &u) || u.Keys[0] != "core.sshCommand" {
		t.Fatalf("checkLocalConfig = %v; want UntrustedConfigError naming core.sshCommand", err)
	}
	if !strings.Contains(err.Error(), "corral.trustLocalConfig") || strings.Contains(err.Error(), "evil") {
		t.Fatalf("message %q must name the opt-in and never echo a config value", err)
	}
	stubTrusted(t, "*")
	if err := checkLocalConfig(dir); err != nil {
		t.Fatalf("a * entry trusts every clone, got %v", err)
	}
}

func TestRiskyKeys(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"plain section", "[core]\n\tsshCommand = x\n\tbare = false\n", []string{"core.sshCommand"}},
		{"quoted subsection", "[filter \"lfs\"]\n\tclean = x\n\tsmudge = y\n\tprocess = z\n",
			[]string{"filter.<name>.clean", "filter.<name>.smudge", "filter.<name>.process"}},
		{"dotted subsection", "[diff.bin]\n\ttextconv = x\n", []string{"diff.<name>.textconv"}},
		{"bracket inside quotes", "[credential \"https://h/a]b\"]\n\thelper = x\n", []string{"credential.<url>.helper"}},
		{"escaped quote", "[merge \"a\\\"]\"]\n\tdriver = x\n", []string{"merge.<name>.driver"}},
		{"entry on header line", "[core] pager = less\n", []string{"core.pager"}},
		{"case-insensitive", "[CORE]\n\tSSHCOMMAND = x\n", []string{"core.sshCommand"}},
		{"comments and blanks", "# [core]\n; sshCommand = x\n\n[user]\n\tname = me\n", nil},
		{"malformed header", "[core\n\tsshCommand = x\n", nil},
		{"continuation is not a key", "[alias]\n\tx = a \\\n[core]\n\tname = y\n", nil},
		{"submodule shell update", "[submodule \"s\"]\n\tupdate = \"!rm -rf /\"\n", []string{"submodule.<name>.update"}},
		{"submodule plain update", "[submodule \"s\"]\n\tupdate = rebase\n", nil},
		{"includes", "[include]\n\tpath = x\n[includeIf \"gitdir:/a/\"]\n\tpath = y\n",
			[]string{"include.path", "includeIf.<condition>.path"}},
		{"key without value", "[core]\n\teditor\n", []string{"core.editor"}},
		{"no newline at the end", "[core]\n\teditor", []string{"core.editor"}},
		{"entry before any section", "sshCommand = x\n", nil},
		{"empty header remainder", "[core]\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := riskyKeys(tc.text)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("riskyKeys = %v; want %v", got, tc.want)
			}
		})
	}
}

// TestLocalConfigFilesLayouts covers a linked worktree (a .git file and a
// commondir), a .git file that names nothing, and a bare repository.
func TestLocalConfigFilesLayouts(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, "main", ".git")
	wtGit := filepath.Join(common, "worktrees", "wt")
	if err := os.MkdirAll(wtGit, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(wtGit, "commondir"), "../..\n")
	wt := filepath.Join(root, "wt")
	if err := os.MkdirAll(wt, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+wtGit+"\n")
	writeFile(t, filepath.Join(common, "config"), "[core]\n\tgitProxy = x\n")
	writeFile(t, filepath.Join(wtGit, "config.worktree"), "[diff]\n\texternal = y\n")
	if got := localConfigRisks(wt); strings.Join(got, ",") != "core.gitProxy,diff.external" {
		t.Fatalf("worktree risks = %v", got)
	}

	rel := filepath.Join(root, "rel")
	if err := os.MkdirAll(filepath.Join(rel, "real"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(rel, ".git"), "gitdir: real\n")
	writeFile(t, filepath.Join(rel, "real", "config"), "[core]\n\taskPass = x\n")
	if got := localConfigRisks(rel); strings.Join(got, ",") != "core.askPass" {
		t.Fatalf("relative gitdir risks = %v", got)
	}

	junk := filepath.Join(root, "junk")
	if err := os.MkdirAll(junk, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(junk, ".git"), "not a gitdir line\n")
	if got := localConfigFiles(junk)[0]; got != filepath.Join(junk, ".git", "config") {
		t.Fatalf("junk .git file resolved to %q", got)
	}

	bare := filepath.Join(root, "bare.git")
	if err := os.MkdirAll(bare, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bare, "config"), "[remote \"o\"]\n\tuploadpack = x\n")
	if got := localConfigRisks(bare); strings.Join(got, ",") != "remote.<name>.uploadpack" {
		t.Fatalf("bare risks = %v", got)
	}
}

func TestReadGitFileUnreadable(t *testing.T) {
	dir := t.TempDir()
	if got := readGitFile(dir, filepath.Join(dir, "missing")); got != filepath.Join(dir, "missing") {
		t.Fatalf("readGitFile of a missing file = %q", got)
	}
}

func TestLocalConfigRisksUnreadable(t *testing.T) {
	dir := t.TempDir()
	// A directory where the config file should be: reading it fails with
	// something other than not-exist, on every platform and as root.
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := localConfigRisks(dir); strings.Join(got, ",") != "(unreadable local config)" {
		t.Fatalf("unreadable config risks = %v", got)
	}
}

func TestLoadTrustedLocalConfig(t *testing.T) {
	global := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, global, "[corral]\n\ttrustLocalConfig = /a/b/../c\n\ttrustLocalConfig = *\n\ttrustLocalConfig =\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	got := loadTrustedLocalConfig()
	if !got["*"] || !got[cleanAbs("/a/c")] || len(got) != 2 {
		t.Fatalf("loadTrustedLocalConfig = %v", got)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "absent"))
	if got := loadTrustedLocalConfig(); len(got) != 0 {
		t.Fatalf("an unset key trusts nothing, got %v", got)
	}
}

func TestCleanAbsFallback(t *testing.T) {
	old := absPath
	t.Cleanup(func() { absPath = old })
	absPath = func(string) (string, error) { return "", errors.New("no cwd") }
	if got := cleanAbs("a/../b"); got != "b" {
		t.Fatalf("cleanAbs fallback = %q", got)
	}
}

// TestRunnersRefuseUntrustedConfig: every runner that executes git in an
// existing clone checks it first.
func TestRunnersRefuseUntrustedConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config"), "[core]\n\tsshCommand = x\n")
	stubTrusted(t)
	ctx := context.Background()
	var u *UntrustedConfigError
	if err := Pull(ctx, dir, PullOptions{}); !errors.As(err, &u) {
		t.Errorf("Pull = %v", err)
	}
	if err := updateSubmodules(ctx, dir, nil); !errors.As(err, &u) {
		t.Errorf("updateSubmodules = %v", err)
	}
	if err := runMirror(ctx, dir, nil, "push", "push"); !errors.As(err, &u) {
		t.Errorf("runMirror = %v", err)
	}
	if _, err := gitOutput(ctx, dir, "status"); !errors.As(err, &u) {
		t.Errorf("gitOutput = %v", err)
	}
}
