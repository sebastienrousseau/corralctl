// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/engine"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

// resetInit gives init a workspace that does not exist, no credentials and
// no network, and returns the options of every sync it starts.
func resetInit(t *testing.T) (root string, runs *[]engine.RunOptions) {
	t.Helper()
	oldBase, oldDry, oldYes, oldForge, oldURL := baseDir, dryRun, assumeYes, forgeName, forgeURL
	oldToken, oldRun, oldMkdir, oldLook, oldSelf := initToken, initRun, initMkdirAll, initLookPath, initExecutable
	t.Cleanup(func() {
		baseDir, dryRun, assumeYes, forgeName, forgeURL = oldBase, oldDry, oldYes, oldForge, oldURL
		initToken, initRun, initMkdirAll, initLookPath, initExecutable = oldToken, oldRun, oldMkdir, oldLook, oldSelf
	})
	root = filepath.Join(t.TempDir(), "my code")
	baseDir, dryRun, assumeYes, forgeName, forgeURL = root, false, false, "", ""
	runs = &[]engine.RunOptions{}
	initToken = func(context.Context, string, github.AuthMode, string) string { return "" }
	initRun = func(_ context.Context, opts engine.RunOptions) error { *runs = append(*runs, opts); return nil }
	initLookPath = func(string) (string, error) { return "/usr/bin/corralctl", nil }
	return root, runs
}

func runInit(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var err error
	out := captureStdout(t, func() {
		if err = initCmd.PreRunE(initCmd, args); err == nil {
			err = initCmd.RunE(initCmd, args)
		}
	})
	return out, err
}

func TestInitChangesNothingWithoutYes(t *testing.T) {
	root, runs := resetInit(t)
	out, err := runInit(t, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); err == nil {
		t.Error("the workspace was created")
	}
	if len(*runs) != 1 || !(*runs)[0].DryRun || (*runs)[0].BaseDir != root || (*runs)[0].Owner != "acme" {
		t.Errorf("runs = %+v, want one preview", *runs)
	}
	for _, want := range []string{"--yes creates it", "gh auth login", "Nothing was cloned"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestInitWithYes(t *testing.T) {
	root, runs := resetInit(t)
	assumeYes = true
	if _, err := runInit(t, "acme"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Error(err)
	}
	if len(*runs) != 1 || (*runs)[0].DryRun {
		t.Errorf("runs = %+v, want one sync", *runs)
	}
	dryRun = true
	if _, err := runInit(t, "acme"); err != nil || !(*runs)[1].DryRun {
		t.Errorf("--dry-run should win over --yes: %v", err)
	}
}

// TestInitInstructionsWork parses the printed JSON and shell line back, so
// a workspace path with a space cannot produce a command that splits.
func TestInitInstructionsWork(t *testing.T) {
	root, _ := resetInit(t)
	initLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	initExecutable = func() (string, error) { return "/opt/it's/corralctl", nil }
	out, err := runInit(t)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	body := out[strings.Index(out, "\n{")+1 : strings.LastIndex(out, "\n}")+2]
	if err := json.Unmarshal([]byte(body), &config); err != nil {
		t.Fatalf("%v in %s", err, body)
	}
	want := []string{"/opt/it's/corralctl", "mcp", "--root", root}
	got := append([]string{config.Servers["corral"].Command}, config.Servers["corral"].Args...)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("mcp.json runs %q, want %q", got, want)
	}
	_, line, _ := strings.Cut(out, "claude mcp add corral -- ")
	line, _, _ = strings.Cut(line, "\n")
	if sh, err := exec.LookPath("sh"); err == nil {
		parsed, err := exec.Command(sh, "-c", "printf '%s\\n' "+line).Output() // #nosec G204 -- the line under test
		if err != nil || strings.TrimSpace(string(parsed)) != strings.Join(want, "\n") {
			t.Errorf("the shell reads %q as %q, %v", line, parsed, err)
		}
	}
	initExecutable = func() (string, error) { return "", errors.New("no") }
	if got := mcpCommand(root)[0]; got != "corralctl" {
		t.Errorf("command = %q", got)
	}
}

func TestInitCredentials(t *testing.T) {
	resetInit(t)
	forgeName, forgeURL = "gitlab", "https://git.example.com"
	asked := map[string]string{}
	initToken = func(_ context.Context, name string, _ github.AuthMode, url string) string {
		asked[name] = url
		if name == "github" {
			return "SECRET"
		}
		return ""
	}
	out, err := runInit(t)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "SECRET") {
		t.Error("a credential was printed")
	}
	if !strings.Contains(out, "set CORRAL_GITLAB_TOKEN") || !strings.Contains(out, "github     found") {
		t.Errorf("output:\n%s", out)
	}
	if asked["gitlab"] != forgeURL || asked["github"] != "" {
		t.Errorf("--forge-url belongs to the selected forge only: %v", asked)
	}
}

func TestInitFailures(t *testing.T) {
	resetInit(t)
	fail := errors.New("no")

	initRun = func(context.Context, engine.RunOptions) error { return fail }
	if out, err := runInit(t, "acme"); !errors.Is(err, fail) || !strings.Contains(out, "claude mcp add") {
		t.Errorf("a failed sync: err %v, output %q", err, out)
	}
	assumeYes = true
	initMkdirAll = func(string, os.FileMode) error { return fail }
	if _, err := runInit(t); !errors.Is(err, fail) {
		t.Errorf("mkdir: %v", err)
	}
	oldAbs := initAbs
	initAbs = func(string) (string, error) { return "", fail }
	if _, err := runInit(t); !errors.Is(err, fail) {
		t.Errorf("abs: %v", err)
	}
	initAbs = oldAbs
	forgeName = "gitub"
	if _, err := runInit(t); err == nil {
		t.Error("an unknown forge should be an error")
	}
	forgeName = ""
	oldConcurrency := concurrency
	t.Cleanup(func() { concurrency = oldConcurrency })
	concurrency = 0
	if _, err := runInit(t); err == nil {
		t.Error("a bad configured default should be an error")
	}
}

// TestInitTakesTheConfiguredDefaults: a first sync that ignored the
// configured layout would move an existing workspace back to the default.
func TestInitTakesTheConfiguredDefaults(t *testing.T) {
	for _, name := range []string{"layout", "protocol", "visibility", "include-forks", "blobless", "full-clone", "auth", "forge", "forge-url"} {
		if initCmd.Flags().Lookup(name) == nil {
			t.Errorf("init has no --%s, so the configured value is dropped", name)
		}
	}
}
