// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecCmdRun(t *testing.T) {
	// Create a temporary base directory
	base := t.TempDir()

	// Create some mock local repositories
	// Standard layout: public/go/repo1
	repo1Path := filepath.Join(base, "public", "go", "repo1")
	if err := os.MkdirAll(filepath.Join(repo1Path, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}

	// layout: private/rust/repo2
	repo2Path := filepath.Join(base, "private", "rust", "repo2")
	if err := os.MkdirAll(filepath.Join(repo2Path, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	defer func() {
		os.Stdout = oldStdout
	}()

	// Configure flags
	baseDir = base
	execConcurrency = 2
	execVisibility = "all"
	execLanguages = ""
	execExcludeLangs = ""
	dryRun = false

	// Run with dryRun = true
	dryRun = true
	execCmd.Run(execCmd, []string{"echo test"})

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if !strings.Contains(output, "Would execute \"echo test\"") {
		t.Errorf("expected dry-run output, got: %s", output)
	}
	if !strings.Contains(output, "repo1") || !strings.Contains(output, "repo2") {
		t.Errorf("expected repo names in dry-run, got: %s", output)
	}

	// Test filters
	repos, err := findLocalRepos(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}

	// Test languages filter
	execLanguages = "go"
	filtered := filterLocalRepos(repos)
	if len(filtered) != 1 || !strings.Contains(filtered[0], "repo1") {
		t.Errorf("expected only repo1 with language go filter, got %v", filtered)
	}

	// Test exclude languages filter
	execLanguages = ""
	execExcludeLangs = "rust"
	filtered = filterLocalRepos(repos)
	if len(filtered) != 1 || !strings.Contains(filtered[0], "repo1") {
		t.Errorf("expected only repo1 with exclude rust filter, got %v", filtered)
	}

	// Test visibility filter
	execExcludeLangs = ""
	execVisibility = "private"
	filtered = filterLocalRepos(repos)
	if len(filtered) != 1 || !strings.Contains(filtered[0], "repo2") {
		t.Errorf("expected only repo2 with visibility private filter, got %v", filtered)
	}
}

func TestExecCommandAdditionalBranches(t *testing.T) {
	oldFind, oldBatch, oldExit := findRepos, execBatch, osExit
	oldBase, oldDry, oldConcurrency, oldVisibility := baseDir, dryRun, execConcurrency, execVisibility
	t.Cleanup(func() {
		findRepos, execBatch, osExit = oldFind, oldBatch, oldExit
		baseDir, dryRun, execConcurrency, execVisibility = oldBase, oldDry, oldConcurrency, oldVisibility
	})
	execConcurrency, execVisibility, baseDir, dryRun = 1, "all", "", false
	if err := execCmd.PreRunE(execCmd, nil); err != nil {
		t.Fatal(err)
	}
	exitCode := 0
	osExit = func(code int) { exitCode = code }
	findRepos = func(string) ([]localRepoInfo, error) { return nil, errors.New("scan failed") }
	execCmd.Run(execCmd, []string{"echo", "test"})
	if exitCode != 1 {
		t.Fatalf("scan failure exit = %d", exitCode)
	}

	exitCode = 0
	findRepos = func(string) ([]localRepoInfo, error) { return nil, nil }
	out := captureStdout(t, func() { execCmd.Run(execCmd, []string{"echo", "test"}) })
	if !strings.Contains(out, "No matching") {
		t.Fatalf("empty exec output = %q", out)
	}

	findRepos = func(string) ([]localRepoInfo, error) { return []localRepoInfo{{Path: "/repo"}}, nil }
	execBatch = func(context.Context, []string, execOptions) ExecSummary { return ExecSummary{Failed: 1} }
	execCmd.Run(execCmd, []string{"echo", "joined"})
	if exitCode != 1 {
		t.Fatalf("batch failure exit = %d", exitCode)
	}
	execBatch = func(context.Context, []string, execOptions) ExecSummary { return ExecSummary{Canceled: true} }
	execCmd.Run(execCmd, []string{"echo"})
}

func TestCappedBufferEdges(t *testing.T) {
	buffer := &cappedBuffer{limit: 3}
	n, err := buffer.Write([]byte("abcdef"))
	if err != nil || n != 6 || !strings.Contains(buffer.String(), "abc") || !strings.Contains(buffer.String(), "truncated") {
		t.Fatalf("partial buffer = %d %v %q", n, err, buffer.String())
	}
	if n, err := buffer.Write(nil); err != nil || n != 0 {
		t.Fatalf("nil write = %d %v", n, err)
	}
	if n, err := buffer.Write([]byte("z")); err != nil || n != 1 {
		t.Fatalf("full write = %d %v", n, err)
	}
	plain := &cappedBuffer{limit: 3}
	_, _ = plain.Write([]byte("abc"))
	if got := plain.String(); got != "abc" {
		t.Fatalf("plain buffer = %q", got)
	}
}

func TestFindLocalReposWalkErrorsAndTwoLevelLayout(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "go", "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	repos, err := findLocalRepos(base)
	if err != nil || len(repos) != 1 || repos[0].Language != "go" {
		t.Fatalf("two-level repos = %+v, %v", repos, err)
	}
	oldWalk := walkLocalRepos
	t.Cleanup(func() { walkLocalRepos = oldWalk })
	walkLocalRepos = func(root string, fn fs.WalkDirFunc) error {
		_ = fn(filepath.Join(root, "bad"), nil, errors.New("entry failed"))
		return errors.New("walk failed")
	}
	if _, err := findLocalRepos(base); err == nil {
		t.Fatal("expected outer walk error")
	}
}

func TestExecShellPerPlatform(t *testing.T) {
	oldGOOS := execGOOS
	t.Cleanup(func() { execGOOS = oldGOOS })
	t.Setenv("SHELL", "/usr/bin/fish")
	t.Setenv("COMSPEC", `C:\Windows\System32\cmd.exe`)

	execGOOS = "linux"
	if shell, flag := execShell(); shell != "/bin/sh" || flag != "-c" {
		t.Fatalf("unix shell = %q %q", shell, flag)
	}
	execGOOS = "windows"
	if shell, flag := execShell(); shell != `C:\Windows\System32\cmd.exe` || flag != "/C" {
		t.Fatalf("windows shell with COMSPEC = %q %q", shell, flag)
	}
	t.Setenv("COMSPEC", "")
	if shell, flag := execShell(); shell != "cmd.exe" || flag != "/C" {
		t.Fatalf("windows shell without COMSPEC = %q %q", shell, flag)
	}
}

func TestFilterLocalReposPublicMismatch(t *testing.T) {
	oldVisibility, oldLanguages, oldExclude := execVisibility, execLanguages, execExcludeLangs
	t.Cleanup(func() { execVisibility, execLanguages, execExcludeLangs = oldVisibility, oldLanguages, oldExclude })
	execVisibility, execLanguages, execExcludeLangs = "public", "", ""
	if got := filterLocalRepos([]localRepoInfo{{Path: "/private", Visibility: "private"}}); len(got) != 0 {
		t.Fatalf("public filter result = %v", got)
	}
}

// captureStdout runs fn while os.Stdout is redirected to a pipe, returning the
// captured output. Restores the original stdout even when fn panics.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan struct{})
	defer func() {
		os.Stdout = old
		<-done
	}()

	var buf bytes.Buffer
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()

	fn()
	_ = w.Close()
	<-done
	// Re-open the pipe semantics: reset done so the deferred restore can proceed.
	done = make(chan struct{}, 1)
	done <- struct{}{}
	return buf.String()
}

// TestRunExecCommandsSuccess covers the happy path: a short, harmless command
// runs in every supplied repo and produces a per-repo header. Without this
// test, runExecCommands had 0% coverage despite being a flagship subcommand.
func TestRunExecCommandsSuccess(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available; this test relies on POSIX shell semantics")
	}
	base := t.TempDir()

	// Two repos, both with a .git/ so findLocalRepos picks them up if called.
	a := filepath.Join(base, "public", "go", "alpha")
	b := filepath.Join(base, "public", "rust", "beta")
	for _, p := range []string{a, b} {
		if err := os.MkdirAll(filepath.Join(p, ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	out := captureStdout(t, func() {
		runExecCommands(context.Background(), []string{a, b}, execOptions{Root: base, Command: "echo hello", Concurrency: 2})
	})

	for _, name := range []string{"public/go/alpha", "public/rust/beta"} {
		if !strings.Contains(out, "--- ["+name+"] ---") {
			t.Errorf("expected per-repo header for %q in output: %q", name, out)
		}
	}
	if !strings.Contains(out, "hello") {
		t.Errorf("expected command stdout in captured output, got %q", out)
	}
}

// TestRunExecCommandsReportsFailure ensures a non-zero exit status surfaces in
// the per-repo output instead of being silently swallowed.
func TestRunExecCommandsReportsFailure(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	base := t.TempDir()
	repo := filepath.Join(base, "public", "go", "fails")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}

	out := captureStdout(t, func() {
		runExecCommands(context.Background(), []string{repo}, execOptions{Command: "exit 7", Concurrency: 1})
	})

	if !strings.Contains(out, "Command failed") {
		t.Errorf("expected 'Command failed' message for non-zero exit, got %q", out)
	}
}

// TestRunExecCommandsHonoursContextCancellation pre-cancels the context and
// asserts the worker pool drains without spawning any subprocess output.
// Without this guard, an aborted run could leak workers.
func TestRunExecCommandsHonoursContextCancellation(t *testing.T) {
	base := t.TempDir()
	var paths []string
	for i := 0; i < 4; i++ {
		p := filepath.Join(base, "public", "go", "r"+string(rune('a'+i)))
		if err := os.MkdirAll(filepath.Join(p, ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		runExecCommands(ctx, paths, execOptions{Command: "sleep 5", Concurrency: 2})
		close(done)
	}()

	select {
	case <-done:
		// Workers exited promptly via the ctx.Done() branch.
	case <-time.After(2 * time.Second):
		t.Fatal("runExecCommands did not honour ctx cancellation within 2s")
	}
}

// TestRunExecCommandsEmpty exercises the no-repos path: workers should exit
// immediately when the jobs channel is empty.
func TestRunExecCommandsEmpty(t *testing.T) {
	done := make(chan struct{})
	go func() {
		runExecCommands(context.Background(), nil, execOptions{Command: "echo x", Concurrency: 1})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runExecCommands hung on empty input")
	}
}

// TestExecCmdPreRunEValidation ensures the cobra-level guards reject bad
// flag combinations before any work happens.
func TestExecCmdPreRunEValidation(t *testing.T) {
	cases := []struct {
		name    string
		setup   func()
		wantErr string
	}{
		{
			name:    "zero concurrency",
			setup:   func() { execConcurrency = 0; execVisibility = "all" },
			wantErr: "--concurrency",
		},
		{
			name:    "invalid visibility",
			setup:   func() { execConcurrency = 1; execVisibility = "shared" },
			wantErr: "--visibility",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			err := execCmd.PreRunE(execCmd, []string{"echo"})
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error to mention %q, got %v", tc.wantErr, err)
			}
		})
	}
	// Restore good defaults so later tests don't inherit broken state.
	execConcurrency = 4
	execVisibility = "all"
}

// TestExecCmdNoMatchingRepos covers the "no repos found" early return.
func TestExecCmdNoMatchingRepos(t *testing.T) {
	baseDir = t.TempDir()
	execConcurrency = 1
	execVisibility = "all"
	execLanguages = ""
	execExcludeLangs = ""
	dryRun = false

	out := captureStdout(t, func() {
		execCmd.Run(execCmd, []string{"echo x"})
	})
	if !strings.Contains(out, "No matching repositories found") {
		t.Errorf("expected no-match message, got %q", out)
	}
}

// TestExecCmdScanError covers the findLocalRepos failure branch by pointing
// baseDir at a path that's a file rather than a directory.
func TestExecCmdScanError(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "exec_scan_*")
	if err != nil {
		t.Fatal(err)
	}
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpFile.Name()) }()

	// findLocalRepos uses WalkDir; on a regular file it short-circuits with nil
	// (the walker swallows per-entry errors), returning an empty slice. The
	// outer Run then takes the "no matching repos" branch — assert that, plus
	// the lack of crash on a non-directory baseDir.
	baseDir = tmpFile.Name()
	execConcurrency = 1
	execVisibility = "all"
	execLanguages = ""
	execExcludeLangs = ""
	dryRun = false

	out := captureStdout(t, func() {
		execCmd.Run(execCmd, []string{"echo x"})
	})
	if !strings.Contains(out, "No matching repositories found") {
		t.Errorf("expected no-match message for file baseDir, got %q", out)
	}
}

// TestRunExecCommandsIgnoresUserShell pins D-01: the command line is
// interpreted by /bin/sh on Unix whatever $SHELL names, so the same
// command means the same thing under fish, nushell or no shell at all.
func TestRunExecCommandsIgnoresUserShell(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	t.Setenv("SHELL", filepath.Join(t.TempDir(), "fish-that-does-not-exist"))
	t.Setenv("COMSPEC", "")
	var summary ExecSummary
	out := captureStdout(t, func() {
		summary = runExecCommands(context.Background(), []string{t.TempDir()}, execOptions{Command: "test 1 = 1 && echo posix", Concurrency: 1})
	})
	if summary.Failed != 0 || !strings.Contains(out, "posix") {
		t.Fatalf("exec used $SHELL instead of /bin/sh: %+v %q", summary, out)
	}
}

// TestRunExecCommandsPerRepositoryTimeout pins D-01: --timeout bounds
// each repository on its own. The slow repository's shell is waiting on
// a child when the deadline fires; the run must still return promptly,
// count only that repository as failed, and leave the fast one alone.
func TestRunExecCommandsPerRepositoryTimeout(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	fast, slow := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(slow, "slow"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	opts := execOptions{
		Command:     "if [ -e slow ]; then sleep 5; echo late; else echo quick; fi",
		Concurrency: 2,
		Timeout:     300 * time.Millisecond,
	}
	start := time.Now()
	var summary ExecSummary
	out := captureStdout(t, func() {
		summary = runExecCommands(context.Background(), []string{fast, slow}, opts)
	})
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("timeout not enforced: run took %s", elapsed)
	}
	if summary.Failed != 1 || summary.Canceled {
		t.Fatalf("summary = %+v, want exactly the slow repository failed", summary)
	}
	if !strings.Contains(out, "quick") || !strings.Contains(out, "timed out after 300ms") {
		t.Fatalf("output = %q", out)
	}
}

func TestExecCmdRejectsNegativeTimeout(t *testing.T) {
	oldConcurrency, oldVisibility, oldTimeout := execConcurrency, execVisibility, execTimeout
	t.Cleanup(func() { execConcurrency, execVisibility, execTimeout = oldConcurrency, oldVisibility, oldTimeout })
	execConcurrency, execVisibility, execTimeout = 1, "all", -time.Second
	if err := execCmd.PreRunE(execCmd, nil); err == nil || !strings.Contains(err.Error(), "--timeout must be >= 0") {
		t.Fatalf("negative timeout error = %v", err)
	}
	if flag := execCmd.Flags().Lookup("timeout"); flag == nil || flag.DefValue != "0s" {
		t.Fatalf("--timeout flag = %+v, want default 0s", flag)
	}
}

// TestRunExecCommandsHeaderIsRelativePath pins D-01: two clones that
// share a name in different collections must be told apart in the output.
func TestRunExecCommandsHeaderIsRelativePath(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	base := t.TempDir()
	public := filepath.Join(base, "Public", "Go", "x")
	private := filepath.Join(base, "Private", "Go", "x")
	for _, p := range []string{public, private} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	out := captureStdout(t, func() {
		runExecCommands(context.Background(), []string{public, private}, execOptions{Root: base, Command: "true", Concurrency: 1})
	})
	for _, want := range []string{"--- [Public/Go/x] ---", "--- [Private/Go/x] ---"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing header %q in %q", want, out)
		}
	}
}

func TestExecRepoLabelFallsBackToPath(t *testing.T) {
	if got := execRepoLabel("", "/abs/repo"); got != "/abs/repo" {
		t.Fatalf("label without root = %q", got)
	}
	if got := execRepoLabel("/base", "/elsewhere/repo"); got != "/elsewhere/repo" {
		t.Fatalf("label outside root = %q", got)
	}
}

// execRecord mirrors the documented JSON shape of one exec result, so the
// tests check the wire format rather than the Go struct.
type execRecord struct {
	Repo       string `json:"repo"`
	ExitCode   *int   `json:"exit_code"`
	DurationMs *int64 `json:"duration_ms"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	TimedOut   *bool  `json:"timed_out"`
	Error      string `json:"error"`
}

func execTwoRepos(t *testing.T) (base, ok, bad string) {
	t.Helper()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	base = t.TempDir()
	ok = filepath.Join(base, "Public", "Go", "ok")
	bad = filepath.Join(base, "Work", "Go", "bad")
	for _, p := range []string{ok, bad} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bad, "fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return base, ok, bad
}

const execSplitCommand = "echo out; echo err >&2; if [ -e fail ]; then exit 3; fi"

// TestRunExecCommandsNDJSON pins D-01: --output ndjson writes one record
// per repository with stdout and stderr kept apart.
func TestRunExecCommandsNDJSON(t *testing.T) {
	base, ok, bad := execTwoRepos(t)
	var summary ExecSummary
	out := captureStdout(t, func() {
		summary = runExecCommands(context.Background(), []string{ok, bad},
			execOptions{Root: base, Command: execSplitCommand, Concurrency: 1, Output: "ndjson"})
	})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || summary.Failed != 1 {
		t.Fatalf("ndjson = %q, summary %+v", out, summary)
	}
	records := map[string]execRecord{}
	for _, line := range lines {
		var rec execRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		if rec.ExitCode == nil || rec.DurationMs == nil || rec.TimedOut == nil {
			t.Fatalf("record missing a field: %q", line)
		}
		records[rec.Repo] = rec
	}
	good, failed := records["Public/Go/ok"], records["Work/Go/bad"]
	if *good.ExitCode != 0 || good.Stdout != "out\n" || good.Stderr != "err\n" || good.Error != "" || *good.TimedOut {
		t.Fatalf("ok record = %+v", good)
	}
	if *failed.ExitCode != 3 || failed.Error == "" || failed.Stderr != "err\n" {
		t.Fatalf("bad record = %+v", failed)
	}
}

// TestRunExecCommandsJSONDocument checks --output json: one document with
// every result and the summary, in the same shape sync writes.
func TestRunExecCommandsJSONDocument(t *testing.T) {
	base, ok, bad := execTwoRepos(t)
	out := captureStdout(t, func() {
		runExecCommands(context.Background(), []string{ok, bad},
			execOptions{Root: base, Command: execSplitCommand, Concurrency: 2, Output: "json"})
	})
	var doc struct {
		Results []execRecord `json:"results"`
		Summary struct {
			Total    *int  `json:"total"`
			Failed   *int  `json:"failed"`
			Canceled *bool `json:"canceled"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("json document %q: %v", out, err)
	}
	if len(doc.Results) != 2 || doc.Summary.Total == nil || *doc.Summary.Total != 2 ||
		doc.Summary.Failed == nil || *doc.Summary.Failed != 1 || doc.Summary.Canceled == nil {
		t.Fatalf("json document = %+v", doc)
	}
}

// TestRunExecCommandsJSONTimedOut checks the timed_out field and the
// exit code of a killed command.
func TestRunExecCommandsJSONTimedOut(t *testing.T) {
	base, ok, _ := execTwoRepos(t)
	out := captureStdout(t, func() {
		runExecCommands(context.Background(), []string{ok},
			execOptions{Root: base, Command: "sleep 5", Concurrency: 1, Timeout: 200 * time.Millisecond, Output: "ndjson"})
	})
	var rec execRecord
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("record %q: %v", out, err)
	}
	if rec.TimedOut == nil || !*rec.TimedOut || rec.ExitCode == nil || *rec.ExitCode != -1 {
		t.Fatalf("timed-out record = %q", out)
	}
}

func TestExecCmdOutputValidation(t *testing.T) {
	oldConcurrency, oldVisibility, oldOutput, oldDry := execConcurrency, execVisibility, execOutput, dryRun
	t.Cleanup(func() {
		execConcurrency, execVisibility, execOutput, dryRun = oldConcurrency, oldVisibility, oldOutput, oldDry
	})
	execConcurrency, execVisibility, dryRun = 1, "all", false
	execOutput = "xml"
	if err := execCmd.PreRunE(execCmd, nil); err == nil || !strings.Contains(err.Error(), "--output must be text, json, or ndjson") {
		t.Fatalf("bad output error = %v", err)
	}
	execOutput = " NDJSON "
	if err := execCmd.PreRunE(execCmd, nil); err != nil || execOutput != "ndjson" {
		t.Fatalf("ndjson accepted = %v, normalised %q", err, execOutput)
	}
	dryRun = true
	if err := execCmd.PreRunE(execCmd, nil); err == nil || !strings.Contains(err.Error(), "--dry-run") {
		t.Fatalf("dry-run with ndjson error = %v", err)
	}
}

// TestExecCmdMachineOutputKeepsStdoutClean checks that the "no matching
// repositories" notice goes to stderr when stdout carries JSON, and that
// a failed JSON write fails the run.
func TestExecCmdMachineOutputKeepsStdoutClean(t *testing.T) {
	oldFind, oldExit, oldOutput, oldDry, oldBase := findRepos, osExit, execOutput, dryRun, baseDir
	oldConcurrency, oldVisibility := execConcurrency, execVisibility
	t.Cleanup(func() {
		findRepos, osExit, execOutput, dryRun, baseDir = oldFind, oldExit, oldOutput, oldDry, oldBase
		execConcurrency, execVisibility = oldConcurrency, oldVisibility
	})
	execOutput, dryRun, baseDir, execConcurrency, execVisibility = "json", false, t.TempDir(), 1, "all"
	exitCode := 0
	osExit = func(code int) { exitCode = code }
	findRepos = func(string) ([]localRepoInfo, error) { return nil, nil }
	if out := captureStdout(t, func() { execCmd.Run(execCmd, []string{"true"}) }); out != "" {
		t.Fatalf("stdout carried a notice in json mode: %q", out)
	}

	repo := t.TempDir()
	findRepos = func(string) ([]localRepoInfo, error) { return []localRepoInfo{{Path: repo}}, nil }
	old := os.Stdout
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = f // read-only: the JSON write fails
	t.Cleanup(func() { os.Stdout = old; _ = f.Close() })
	execCmd.Run(execCmd, []string{"true"})
	if exitCode != 1 {
		t.Fatalf("failed JSON write exit = %d", exitCode)
	}
}

// TestExecVisibilityReachesEveryCollection pins D-01: Forks and Work are
// top-level collections of the layout, so --visibility must reach them.
func TestExecVisibilityReachesEveryCollection(t *testing.T) {
	oldConcurrency, oldVisibility, oldLanguages, oldExclude := execConcurrency, execVisibility, execLanguages, execExcludeLangs
	t.Cleanup(func() {
		execConcurrency, execVisibility, execLanguages, execExcludeLangs = oldConcurrency, oldVisibility, oldLanguages, oldExclude
	})
	base := t.TempDir()
	for _, rel := range []string{"Public/Go/a", "Private/Go/b", "Forks/Go/c", "Work/Rust/d"} {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(rel), ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	repos, err := findLocalRepos(base)
	if err != nil {
		t.Fatal(err)
	}
	execConcurrency, execLanguages, execExcludeLangs = 1, "", ""
	for _, tc := range [][2]string{{"Forks", "c"}, {" work ", "d"}, {"public", "a"}, {"PRIVATE", "b"}} {
		value, want := tc[0], tc[1]
		execVisibility = value
		if err := execCmd.PreRunE(execCmd, nil); err != nil {
			t.Fatalf("--visibility %q refused: %v", value, err)
		}
		got := filterLocalRepos(repos)
		if len(got) != 1 || filepath.Base(got[0]) != want {
			t.Fatalf("--visibility %q = %v, want only %s", value, got, want)
		}
	}
	execVisibility = "all"
	if got := filterLocalRepos(repos); len(got) != 4 {
		t.Fatalf("--visibility all = %v", got)
	}
	execVisibility = "shared"
	err = execCmd.PreRunE(execCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "all, public, private, work, forks") {
		t.Fatalf("unknown visibility error = %v", err)
	}
}

// TestExecExitStatus pins each branch of execExitStatus without relying on
// how a timed-out process happens to report its end: a command that never
// started (or was killed before reporting a status) gives -1.
func TestExecExitStatus(t *testing.T) {
	if code, msg := execExitStatus(nil); code != 0 || msg != "" {
		t.Errorf("nil error = %d %q, want 0 \"\"", code, msg)
	}
	if code, msg := execExitStatus(errors.New("never started")); code != -1 || msg != "never started" {
		t.Errorf("start failure = %d %q, want -1 \"never started\"", code, msg)
	}
	err := exec.Command("sh", "-c", "exit 3").Run() // #nosec G204 -- fixed test command
	if code, _ := execExitStatus(err); code != 3 {
		t.Errorf("exit 3 = %d, want 3", code)
	}
}
