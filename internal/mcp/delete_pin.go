// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sebastienrousseau/corralctl/internal/safefs"
)

// errCloneMoved reports that the path a deletion is checking no longer
// leads to the clone it started with.
var errCloneMoved = errors.New("the path no longer leads to the clone that was checked")

// pinnedClone holds one clone's parent directory open for the length of a
// deletion. The rename, the restore and the removal go through that handle,
// so a directory above the clone that is swapped for a symbolic link, or
// for another directory, cannot send any of them somewhere else.
//
// The guards are git processes and git takes a path, not a handle, so they
// are the part a swap can still mislead. verify closes that from both
// sides: it is called before and after the guards run on the staged copy,
// and refuses unless the path and the handle lead to the same directory.
// What remains is a swap made after the first call and undone before the
// second, by a process that can already write to the workspace.
type pinnedClone struct {
	parent *os.Root
	dir    string // the parent's path, for git and for messages
	base   string
	info   fs.FileInfo
}

// pinClone opens the parent of the clone at safe, a canonical path below
// root, without following a symbolic link below root.
func pinClone(root, safe string) (*pinnedClone, error) {
	if canon, err := evalSafePath(root); err == nil {
		root = canon
	}
	rel, err := relSafePath(root, safe)
	if err != nil {
		return nil, fmt.Errorf("resolving path: %w", err)
	}
	parent, err := safefs.OpenDir(root, filepath.Dir(rel))
	if err != nil {
		return nil, err
	}
	base := filepath.Base(rel)
	info, err := parent.Lstat(base)
	if err != nil {
		_ = parent.Close()
		return nil, err
	}
	return &pinnedClone{parent: parent, dir: filepath.Dir(safe), base: base, info: info}, nil
}

// close releases the handle on the parent directory.
func (p *pinnedClone) close() { _ = p.parent.Close() }

// verify reports whether name, in the pinned directory and at its path, is
// still the clone that was pinned.
func (p *pinnedClone) verify(name string) error {
	held, err := p.parent.Lstat(name)
	if err != nil {
		return err
	}
	atPath, err := os.Lstat(filepath.Join(p.dir, name))
	if err != nil {
		return err
	}
	if !os.SameFile(p.info, held) || !os.SameFile(p.info, atPath) {
		return errCloneMoved
	}
	return nil
}

// stageForRemoval renames the clone aside within its own parent directory
// and returns the new name.
//
// Within the parent, so the rename is a same-directory operation and
// therefore atomic and never a cross-device copy. A name that collides is
// treated as a failure rather than worked around: the only way one exists
// is a previous deletion that crashed midway, and silently reusing it
// would delete whatever it holds.
var stageForRemoval = func(p *pinnedClone) (string, error) {
	suffix := make([]byte, 8)
	if _, err := randRead(suffix); err != nil {
		return "", fmt.Errorf("generating a staging name: %w", err)
	}
	staged := stagePrefix + p.base + "-" + hex.EncodeToString(suffix)
	if _, err := p.parent.Lstat(staged); err == nil {
		return "", fmt.Errorf("staging path %s already exists", filepath.Join(p.dir, staged))
	}
	if err := p.parent.Rename(p.base, staged); err != nil {
		return "", err
	}
	return staged, nil
}

// unstageRemoval puts a staged clone back where it came from.
//
// Indirected alongside stageForRemoval so a test can drive the case where
// restoring fails, which is the one that leaves a user with a directory
// under a name they would never think to look for.
var unstageRemoval = func(p *pinnedClone, staged string) error {
	return p.parent.Rename(staged, p.base)
}

// removeStagedClone deletes the staged copy, through the pinned directory.
var removeStagedClone = func(p *pinnedClone, staged string) error {
	return p.parent.RemoveAll(staged)
}
