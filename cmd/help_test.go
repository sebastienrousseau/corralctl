// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// runRoot executes the whole command line in process and returns what it
// wrote to each stream and the exit status.
func runRoot(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	oldExit := osExit
	osExit = func(c int) { code = c }
	rootCmd.SetArgs(args)
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&errOut)
	t.Cleanup(func() {
		osExit = oldExit
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		// Every test shares rootCmd, and a flag stays set between runs.
		for _, c := range append(rootCmd.Commands(), rootCmd) {
			for _, name := range []string{"help", "version"} {
				if f := c.Flags().Lookup(name); f != nil {
					_ = f.Value.Set("false")
					f.Changed = false
				}
			}
		}
	})
	ExecuteContext(context.Background())
	return out.String(), errOut.String(), code
}

// TestHelpGolden pins what --help prints. To accept a change:
//
//	UPDATE_GOLDEN=1 go test ./cmd -run TestHelpGolden
func TestHelpGolden(t *testing.T) {
	t.Setenv("__FANG_TEST_WIDTH", "120")
	t.Setenv("NO_COLOR", "1")
	stdout, stderr, code := runRoot(t, "migrate", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	// The default base directory is the machine's, and padding is invisible.
	got := strings.ReplaceAll(stdout, defaultBaseDir(), "~/Code")
	got = regexp.MustCompile(`(?m)[ \t]+$`).ReplaceAllString(got, "")
	golden := filepath.Join("testdata", "help_migrate.golden")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) // #nosec G304 -- fixed test path
	if err != nil {
		t.Fatal(err)
	}
	if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("--help changed; see the comment on this test.\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// TestErrorsStayPlain: fang would draw a box around an error. Scripts and
// bug reports quote this form.
func TestErrorsStayPlain(t *testing.T) {
	stdout, stderr, code := runRoot(t, "migrate", "--bogus")
	if want := "corralctl: unknown flag: --bogus\n\nRun 'corralctl --help' for usage.\n"; stderr != want || stdout != "" || code != 1 {
		t.Errorf("exit %d, stdout %q, stderr %q, want stderr %q", code, stdout, stderr, want)
	}
}

func TestVersionIsTheBuildVersion(t *testing.T) {
	if stdout, _, _ := runRoot(t, "--version"); stdout != "corralctl version "+Version+"\n" {
		t.Errorf("--version printed %q", stdout)
	}
}
