// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

// symlinkedRoot returns a workspace root reached through a symlink, as
// macOS's /tmp -> /private/tmp is, and the fully resolved directory it
// points at.
func symlinkedRoot(t *testing.T) (link, actual string) {
	t.Helper()
	dir := t.TempDir()
	actual = filepath.Join(dir, "real")
	if err := os.Mkdir(actual, 0o750); err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(dir, "link")
	if err := os.Symlink(actual, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	// The temporary directory may itself sit behind a symlink (macOS's
	// /var -> /private/var): what SafePath returns is fully resolved.
	resolved, err := filepath.EvalSymlinks(actual)
	if err != nil {
		t.Fatal(err)
	}
	return link, resolved
}

// TestSafeMutationPathRefusesASymlinkedRoot pins the canonicalisation of
// the root in the root refusal: compared uncanonicalised, the resolved
// root sits at "../real" from its symlink, which is not ".", and
// corral_delete_repo would accept the whole workspace as its target.
func TestSafeMutationPathRefusesASymlinkedRoot(t *testing.T) {
	link, actual := symlinkedRoot(t)
	idx := &Index{Root: link}
	for _, target := range []string{link, actual, "."} {
		if got, err := idx.SafeMutationPath(target); err == nil {
			t.Errorf("SafeMutationPath(%q) = %q; must refuse the workspace root", target, got)
		}
	}
}

// TestSafePathAcceptsAChildOfASymlinkedRoot pins the other half: a clone
// under a symlinked root resolves inside it, rather than "escaping" it
// because only one side of the comparison was canonicalised.
func TestSafePathAcceptsAChildOfASymlinkedRoot(t *testing.T) {
	link, actual := symlinkedRoot(t)
	child := filepath.Join(link, "Public", "go", "alpha")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	idx := &Index{Root: link}
	want := filepath.Join(actual, "Public", "go", "alpha")
	got, err := idx.SafePath(child)
	if err != nil || got != want {
		t.Errorf("SafePath(%q) = %q, %v; want %q", child, got, err, want)
	}
	if got, err := idx.SafeMutationPath(child); err != nil || got != want {
		t.Errorf("SafeMutationPath(%q) = %q, %v; want %q", child, got, err, want)
	}
}
