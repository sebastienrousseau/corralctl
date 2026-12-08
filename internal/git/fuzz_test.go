// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"strings"
	"testing"
)

// keep returns s with every byte outside allowed dropped.
func keep(s, allowed string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(allowed, r) {
			return r
		}
		return -1
	}, s)
}

// FuzzCanonicalRemote checks the property identity rests on: every way of
// writing one repository's remote names the same identity. Migration,
// prune and delete all gate on that equality.
func FuzzCanonicalRemote(f *testing.F) {
	f.Add("github.com", "acme/api")
	f.Add("GitLab.com", "group/sub/api")
	f.Add("git.hub", "o/r-1_x")
	f.Fuzz(func(t *testing.T, host, path string) {
		const lower = "abcdefghijklmnopqrstuvwxyz0123456789"
		host = strings.Trim(keep(strings.ToLower(host), lower+".-"), ".-")
		segs := strings.FieldsFunc(keep(path, lower+"ABCDEFGHIJKLMNOPQRSTUVWXYZ_-/"), func(r rune) bool { return r == '/' })
		if host == "" || len(segs) == 0 || strings.Contains(host, "..") {
			t.Skip()
		}
		p := strings.Join(segs, "/")
		want := CanonicalRemote("https://" + host + "/" + p + ".git")
		for _, form := range []string{
			"https://" + host + "/" + p,
			"https://" + strings.ToUpper(host) + "/" + p + "/",
			"ssh://git@" + host + "/" + p + ".git",
			"git@" + host + ":" + p + ".git",
			"  git@" + host + ":" + p + "  ",
		} {
			if got := CanonicalRemote(form); got != want {
				t.Fatalf("CanonicalRemote(%q) = %q; want %q", form, got, want)
			}
		}
		if want != strings.ToLower(want) {
			t.Fatalf("identity %q is not lower-case", want)
		}
	})
}

// FuzzRiskyKeys checks that nothing before a risky entry can hide it: a
// blank line ends any continuation, in git and here, so the entry after
// it is always seen, whatever the fuzzer put first.
func FuzzRiskyKeys(f *testing.F) {
	f.Add("[filter \"x\"]\n\tclean = y\n")
	f.Add("[core\n")
	f.Add("[a \"]\\\"\"]\n\tb = c \\")
	f.Add("x")
	f.Fuzz(func(t *testing.T, prefix string) {
		text := prefix + "\n\n[core]\n\tsshCommand = x\n"
		for _, k := range riskyKeys(text) {
			if k == "core.sshCommand" {
				return
			}
		}
		t.Fatalf("core.sshCommand after %q was not reported", prefix)
	})
}

// FuzzForcedUpdates checks the porcelain reader on arbitrary output: it
// never panics, and every forced update it reports names a ref and a
// summary.
func FuzzForcedUpdates(f *testing.F) {
	f.Add("+\trefs/heads/main:refs/heads/main\tabc...def (forced update)\n")
	f.Add("+\t:\t\n")
	f.Fuzz(func(t *testing.T, out string) {
		for _, u := range forcedUpdates(out) {
			if ref, summary, ok := strings.Cut(u, " "); !ok || ref == "" || summary == "" {
				t.Fatalf("forced update %q lacks a ref or a summary", u)
			}
		}
	})
}
