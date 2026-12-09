// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

// symlinkedRoot returns a workspace root reached through a symlink, as
// macOS's /tmp -> /private/tmp is, and the directory it resolves to.
func symlinkedRoot(t *testing.T) (link, real string) {
	t.Helper()
	dir := t.TempDir()
	real = filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o750); err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	return link, real
}

// TestSafeMutationPathRefusesASymlinkedRoot pins the canonicalisation of
// the root in the root refusal: compared uncanonicalised, the resolved
// root sits at "../real" from its symlink, which is not ".", and
// corral_delete_repo would accept the whole workspace as its target.
func TestSafeMutationPathRefusesASymlinkedRoot(t *testing.T) {
	link, real := symlinkedRoot(t)
	idx := &Index{Root: link}
	for _, target := range []string{link, real, "."} {
		if got, err := idx.SafeMutationPath(target); err == nil {
			t.Errorf("SafeMutationPath(%q) = %q; must refuse the workspace root", target, got)
		}
	}
}

// TestSafePathAcceptsAChildOfASymlinkedRoot pins the other half: a clone
// under a symlinked root resolves inside it, rather than "escaping" it
// because only one side of the comparison was canonicalised.
func TestSafePathAcceptsAChildOfASymlinkedRoot(t *testing.T) {
	link, real := symlinkedRoot(t)
	child := filepath.Join(link, "Public", "go", "alpha")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	idx := &Index{Root: link}
	want := filepath.Join(real, "Public", "go", "alpha")
	got, err := idx.SafePath(child)
	if err != nil || got != want {
		t.Errorf("SafePath(%q) = %q, %v; want %q", child, got, err, want)
	}
	if got, err := idx.SafeMutationPath(child); err != nil || got != want {
		t.Errorf("SafeMutationPath(%q) = %q, %v; want %q", child, got, err, want)
	}
}
