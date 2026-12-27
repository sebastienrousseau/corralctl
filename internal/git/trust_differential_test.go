// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// risksGitSees asks git itself which risky keys the config text sets. ok is
// false when git refuses the file, in which case it runs nothing from it.
func risksGitSees(t *testing.T, path, text string) (keys []string, ok bool) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gitBinary, "config", "--file", path, "--no-includes", "--null", "--list") // #nosec G204 -- fixed test arguments
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	for _, entry := range strings.Split(string(out), "\x00") {
		name, value, _ := strings.Cut(entry, "\n")
		first, last := strings.Index(name, "."), strings.LastIndex(name, ".")
		if first < 0 {
			continue
		}
		key := name
		if first != last {
			key = name[:first] + ".*" + name[last:]
		}
		if rule, found := riskyConfig[strings.ToLower(key)]; found && (!rule.bang || strings.HasPrefix(value, "!")) {
			keys = append(keys, rule.display)
		}
	}
	return keys, true
}

// requireNothingHidden fails when git reads a risky key that riskyKeys does
// not report. Reporting more than git reads is allowed.
func requireNothingHidden(t *testing.T, path, text string) (accepted bool) {
	t.Helper()
	want, ok := risksGitSees(t, path, text)
	got := riskyKeys(text)
	for _, key := range want {
		if !slices.Contains(got, key) {
			t.Errorf("git reads %s from %q, riskyKeys reports %q", key, text, got)
		}
	}
	return ok && len(want) > 0
}

// TestRiskyKeysHidesNothingGitReads holds the ways of writing a config in
// which git reads a key that a line-by-line reading misses.
func TestRiskyKeysHidesNothingGitReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	for name, text := range map[string]string{
		"comment ending in a backslash":  "[core]\n# note \\\n\tsshCommand = x\n",
		"value ending in \\\\":           "[core]\n\ta = b\\\\\n\tsshCommand = x\n",
		"trailing comment and backslash": "[core]\n\ta = b # c \\\n\tsshCommand = x\n",
		"byte-order mark":                "\ufeff[core]\n\tsshCommand = x\n",
		"two headers on one line":        "[a][core] sshCommand = x\n",
		"header after a subsection":      "[a \"b\"] [core]\n\tsshCommand = x\n",
		"command on the next line":       "[submodule \"a\"]\n\tupdate = \\\n!x\n",
		"command after empty quotes":     "[submodule \"a\"]\n\tupdate = \"\"!x\n",
		"command on a CRLF next line":    "[submodule \"a\"]\r\n\tupdate = \\\r\n!x\r\n",
		"quoted value over two lines":    "[core]\n\ta = \"b \\\n # c\"\n\tsshCommand = x\n",
		"value with no equals sign":      "[core]\n\ta\n\tsshCommand = x\n",
	} {
		t.Run(name, func(t *testing.T) {
			if !requireNothingHidden(t, path, text) {
				t.Errorf("git reads no risky key from %q, so this case checks nothing", text)
			}
		})
	}
}

// TestRiskyKeysAgreesWithGitOnGeneratedConfig builds configs from the pieces
// that decide where a line, a comment, a value or a header ends.
func TestRiskyKeysAgreesWithGitOnGeneratedConfig(t *testing.T) {
	pieces := []string{
		"[core]", "[a]", "[submodule \"x\"]", "[filter \"a\\\"]\"]", "[diff.y]", "\n", "\n", "\n", "\r\n", " ", "\t",
		"#", ";", "\\", "\\\n", "\\\\", "\"", "=", "\n[core]", "\nsshCommand = x", "\nupdate = ", "!x", "\nclean = x", "\ncommand=x", "\na = b", "\ufeff",
	}
	rng := rand.New(rand.NewPCG(68, 1)) // #nosec G404 -- a fixed seed makes a failure repeatable
	path := filepath.Join(t.TempDir(), "config")
	checked := 0
	for range 1500 {
		var b strings.Builder
		b.WriteString(pieces[rng.IntN(5)])
		for range 2 + rng.IntN(9) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		b.WriteString("\n")
		if requireNothingHidden(t, path, b.String()) {
			checked++
		}
	}
	if checked < 50 {
		t.Errorf("git read a risky key from only %d generated configs; the pieces no longer make useful ones", checked)
	}
}
