// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/template"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// LayoutMove is one clone in a layout migration.
type LayoutMove struct {
	// From is the clone's path today.
	From string `json:"from"`
	// To is where the layout puts it, or empty when it stays.
	To string `json:"to,omitempty"`
	// Action is MOVE, DRY-RUN, KEEP or ERROR. KEEP is a clone the layout
	// says nothing about, or one already in place.
	Action string `json:"action"`
	// Message says why a clone was kept or could not be moved.
	Message string `json:"message,omitempty"`
}

// migrationData is what a layout can use when it is applied to clones on
// disk. A field only a forge's listing knows, such as ID, is absent, so a
// template naming one is refused rather than rendered wrong.
type migrationData struct {
	layoutRemote
	Collection string
	Bucket     string
}

// Name is the repository's name as its remote URL spells it.
func (d migrationData) Name() (string, error) {
	parts, err := splitRemoteURL(d.url)
	_, name, _ := cutLast(parts.path, "/")
	return name, err
}

// Owner is the namespace: the owner of a repository on a forge without
// nested groups.
func (d migrationData) Owner() (string, error) { return d.Namespace() }

// FullName is Path, under the name the clone layouts give it.
func (d migrationData) FullName() (string, error) { return d.Path() }

// MigrateLayout moves the clones under baseDir to where layout puts them.
// It works from the clones alone and contacts no forge: the collection and
// language are the directories a clone is in, and everything else is its
// remote URL.
//
// Every move is checked before the first is made. When two clones would
// share a directory, or a target is taken, nothing moves and the error
// names them. With dryRun nothing moves either way.
func MigrateLayout(ctx context.Context, baseDir, layout string, dryRun bool) ([]LayoutMove, error) {
	tmpl, err := parseLayoutTemplate(layout)
	if err != nil {
		return nil, fmt.Errorf("invalid layout template: %w", err)
	}
	if _, err := statPath(baseDir); err != nil {
		return nil, fmt.Errorf("reading the workspace: %w", err)
	}
	moves, err := planLayoutMoves(baseDir, tmpl)
	if err != nil {
		return nil, err
	}
	if err := refuseLayoutConflicts(baseDir, moves); err != nil {
		return nil, err
	}
	return moves, applyLayoutMoves(ctx, baseDir, moves, dryRun)
}

// applyLayoutMoves makes each planned move, recording its outcome in moves,
// or with dryRun marks it as one that would be made. A move that fails does
// not stop the others.
func applyLayoutMoves(ctx context.Context, baseDir string, moves []LayoutMove, dryRun bool) error {
	failed := 0
	for i := range moves {
		m := &moves[i]
		switch {
		case m.Action != "MOVE":
		case dryRun:
			m.Action = "DRY-RUN"
		case ctx.Err() != nil:
			for j := i; j < len(moves); j++ {
				if moves[j].Action == "MOVE" {
					moves[j].Action, moves[j].Message = "KEEP", "not moved: the run was stopped"
				}
			}
			return fmt.Errorf("stopped; run the same command again to finish: %w", ctx.Err())
		default:
			if err := moveClone(baseDir, m.From, m.To); err != nil {
				m.Action, m.Message = "ERROR", err.Error()
				failed++
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of the clones could not be moved; the others were", failed)
	}
	return nil
}

// clonesToMigrate lists every clone under baseDir, in path order.
func clonesToMigrate(baseDir string) ([]string, error) {
	var clones []string
	// The separator makes the walk enter a workspace that is itself a
	// symbolic link.
	root := filepath.Clean(baseDir) + string(filepath.Separator)
	err := walkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == root {
			return nil //nolint:nilerr // an unreadable entry holds no clone that could be moved
		}
		// Left by an interrupted deletion, for a person to look at.
		if git.IsDeletionStaging(path) {
			return filepath.SkipDir
		}
		if git.IsRepository(path) {
			if !git.IsLinkedWorktree(path) {
				clones = append(clones, path)
			}
			return filepath.SkipDir
		}
		if skipDiscoveryDirectory(d.Name()) {
			return filepath.SkipDir
		}
		return nil
	})
	return clones, err
}

// planLayoutMoves works out where every clone belongs, in path order.
func planLayoutMoves(baseDir string, tmpl *template.Template) ([]LayoutMove, error) {
	clones, err := clonesToMigrate(baseDir)
	if err != nil {
		return nil, fmt.Errorf("reading the workspace: %w", err)
	}
	moves := make([]LayoutMove, 0, len(clones))
	for _, clone := range clones {
		move, err := planLayoutMove(baseDir, clone, tmpl)
		if err != nil {
			return nil, err
		}
		moves = append(moves, move)
	}
	return moves, nil
}

// planLayoutMove works out where one clone belongs. Its error is about the
// layout, and so about every clone; what is wrong with this clone alone
// keeps it where it is.
func planLayoutMove(baseDir, clone string, tmpl *template.Template) (LayoutMove, error) {
	keep := func(why string) (LayoutMove, error) {
		return LayoutMove{From: clone, Action: "KEEP", Message: why}, nil
	}
	parts, err := pathBelow(baseDir, clone)
	if err != nil {
		return keep(err.Error())
	}
	if len(parts) < 3 || canonicalCollectionName(parts[0]) == "" {
		return keep("not under a collection and a language directory")
	}
	origin, err := gitRemoteOrigin(clone)
	if err != nil {
		return keep("its origin remote could not be read: " + err.Error())
	}
	remote, err := splitRemoteURL(origin)
	if err != nil {
		return keep(err.Error())
	}
	var out bytes.Buffer
	data := migrationData{layoutRemote: layoutRemote{url: origin}, Collection: canonicalCollectionName(parts[0]), Bucket: parts[1]}
	if err := tmpl.Execute(&out, data); err != nil {
		return LayoutMove{}, fmt.Errorf(
			"this layout cannot be applied to clones on disk: %w\n"+
				"Use Collection, Bucket, Host, Namespace, Path, Name, Owner or FullName", err)
	}
	target, err := cleanLayoutPath(out.String())
	if err != nil {
		return LayoutMove{}, err
	}
	if usesHostAlias(target, remote.host) {
		return keep("its origin's host, " + remote.host + ", looks like an ssh alias; set the origin to the forge's own URL to move it")
	}
	to := filepath.Join(baseDir, filepath.FromSlash(target))
	if to == filepath.Clean(clone) {
		return keep("already in place")
	}
	return LayoutMove{From: clone, To: to, Action: "MOVE"}, nil
}

// pathBelow is path relative to baseDir, one element for each directory.
func pathBelow(baseDir, path string) ([]string, error) {
	rel, err := filepath.Rel(baseDir, path)
	return strings.Split(filepath.ToSlash(rel), "/"), err
}

// usesHostAlias reports a target with a directory named after a host that
// is not a domain, such as the github-work of git@github-work:owner/repo.
// The forge lists the repository under its real host, so the next clone
// would make a second copy there.
func usesHostAlias(target, host string) bool {
	return !strings.Contains(host, ".") && slices.Contains(strings.Split(target, "/"), host)
}

// refuseLayoutConflicts returns an error naming every target that two
// clones would share, that already exists, or that is inside a clone.
func refuseLayoutConflicts(baseDir string, moves []LayoutMove) error {
	var problems []string
	claimed := make(map[string]string, len(moves))
	for _, m := range moves {
		if m.Action != "MOVE" {
			continue
		}
		// Folded, because on macOS and Windows two spellings are one
		// directory.
		key := strings.ToLower(m.To)
		if other, taken := claimed[key]; taken {
			problems = append(problems, fmt.Sprintf("%s and %s would both be %s", other, m.From, m.To))
			continue
		}
		claimed[key] = m.From
		if why := targetTaken(baseDir, m); why != "" {
			problems = append(problems, why)
		}
	}
	problems = append(problems, nestedTargets(baseDir, moves, claimed)...)
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("nothing was moved:\n  %s", strings.Join(problems, "\n  "))
}

// nestedTargets names each target that would be inside another one.
func nestedTargets(baseDir string, moves []LayoutMove, claimed map[string]string) []string {
	var problems []string
	for _, m := range moves {
		if m.Action != "MOVE" {
			continue
		}
		for dir := filepath.Dir(m.To); len(dir) > len(baseDir); dir = filepath.Dir(dir) {
			if other, taken := claimed[strings.ToLower(dir)]; taken {
				problems = append(problems, fmt.Sprintf("%s would be inside %s, where %s goes", m.To, dir, other))
			}
		}
	}
	return problems
}

// targetTaken says why a clone cannot move to its target, or "".
func targetTaken(baseDir string, m LayoutMove) string {
	targetInfo, err := statPath(m.To)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Sprintf("%s could not be checked: %v", m.To, err)
	}
	if err == nil {
		// A rename that only changes case finds the clone itself.
		if fromInfo, fromErr := statPath(m.From); fromErr != nil || !sameFile(fromInfo, targetInfo) {
			return m.To + " already exists"
		}
	}
	for dir := filepath.Dir(m.To); len(dir) > len(baseDir); dir = filepath.Dir(dir) {
		if git.IsRepository(dir) {
			return fmt.Sprintf("%s would be inside the clone %s", m.To, dir)
		}
	}
	return ""
}

// moveClone renames one clone, points its linked worktrees at the new
// place, and removes the directories the move left empty.
func moveClone(baseDir, from, to string) error {
	if err := mkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	if err := renamePath(from, to); err != nil {
		return err
	}
	relinkWorktrees(from, to)
	// os.Remove deletes only an empty directory, so the first one still in
	// use ends this.
	dir := filepath.Dir(from)
	for len(dir) > len(baseDir) && os.Remove(dir) == nil {
		dir = filepath.Dir(dir)
	}
	return nil
}
