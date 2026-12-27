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
	"github.com/sebastienrousseau/corralctl/internal/workspace"
)

// LayoutMove is one clone, or one linked worktree filed among the clones,
// in a layout migration.
type LayoutMove struct {
	// From is its path today.
	From string `json:"from"`
	// To is where the layout puts it, or empty when it stays.
	To string `json:"to,omitempty"`
	// Action is MOVE, DRY-RUN, KEEP or ERROR. KEEP is a clone the layout
	// says nothing about, or one already in place.
	Action string `json:"action"`
	// Message says why a clone was kept or could not be moved.
	Message string `json:"message,omitempty"`
	// WorktreeOf is the clone a linked worktree belongs to, and is empty
	// for a clone.
	WorktreeOf string `json:"worktree_of,omitempty"`
}

// migrationData is what a layout can use when it is applied to clones on
// disk. A field only a forge's listing knows, such as ID, is absent, so a
// template naming one is refused rather than rendered wrong.
type migrationData struct {
	layoutRemote
	clone      string
	Collection string
	Bucket     string
	language   string
}

// errNotOnDisk is about one clone, not the layout: the clone stays put.
var errNotOnDisk = errors.New("only a forge's listing says which directory it belongs in")

// Visibility is the collection when that says it, and otherwise what the
// forge reported when the clone was last listed.
func (d migrationData) Visibility() (string, error) {
	if d.Collection == "Public" || d.Collection == "Private" {
		return strings.ToLower(d.Collection), nil
	}
	private, known := RecordedVisibility(d.clone)
	switch {
	case !known:
		return "", errNotOnDisk
	case private:
		return visibilityPrivate, nil
	}
	return visibilityPublic, nil
}

// Language is the language's name in lower case, as clone renders it. Web
// holds sites in any language.
func (d migrationData) Language() (string, error) {
	switch d.Bucket {
	case "Web":
		return "", errNotOnDisk
	case "Docker":
		return "dockerfile", nil
	case "Objective-Cpp":
		return "objective-c++", nil
	}
	return strings.ToLower(d.language), nil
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
// remote URL. A linked worktree filed among the clones moves with its clone.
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
	failed := map[string]bool{}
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
		case failed[m.WorktreeOf]:
			m.Action, m.Message = "KEEP", "not moved: its clone could not be moved"
		default:
			if err := makeLayoutMove(baseDir, *m); err != nil {
				m.Action, m.Message = "ERROR", err.Error()
				failed[m.From] = true
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d of the clones could not be moved; the others were", len(failed))
	}
	return nil
}

// makeLayoutMove makes one planned move and repairs the links it broke.
func makeLayoutMove(baseDir string, m LayoutMove) error {
	if m.WorktreeOf != "" {
		return moveCheckout(baseDir, m.From, m.To, relinkWorktree)
	}
	return moveCheckout(baseDir, m.From, m.To, relinkWorktrees)
}

// clonesToMigrate lists every clone under baseDir, and every linked
// worktree that is not inside one, each in path order.
func clonesToMigrate(baseDir string) (clones, worktrees []string, err error) {
	// The separator makes the walk enter a workspace that is itself a
	// symbolic link.
	root := filepath.Clean(baseDir) + string(filepath.Separator)
	err = walkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == root {
			return nil //nolint:nilerr // an unreadable entry holds no clone that could be moved
		}
		// Left by an interrupted deletion, for a person to look at.
		if git.IsDeletionStaging(path) {
			return filepath.SkipDir
		}
		if git.IsRepository(path) {
			if git.IsLinkedWorktree(path) {
				worktrees = append(worktrees, path)
			} else {
				clones = append(clones, path)
			}
			return filepath.SkipDir
		}
		if skipDiscoveryDirectory(d.Name()) {
			return filepath.SkipDir
		}
		return nil
	})
	return clones, worktrees, err
}

// planLayoutMoves works out where every clone belongs, in path order, and
// then every linked worktree, so that a clone moves before its worktrees.
func planLayoutMoves(baseDir string, tmpl *template.Template) ([]LayoutMove, error) {
	clones, worktrees, err := clonesToMigrate(baseDir)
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
	return append(moves, planWorktreeMoves(baseDir, moves, worktrees)...), nil
}

// planLayoutMove works out where one clone belongs. Its error is about the
// layout, and so about every clone; what is wrong with this clone alone
// keeps it where it is.
func planLayoutMove(baseDir, clone string, tmpl *template.Template) (LayoutMove, error) {
	keep := func(why string) (LayoutMove, error) {
		return LayoutMove{From: clone, Action: "KEEP", Message: why}, nil
	}
	place, why := migratablePlace(baseDir, clone)
	if why != "" {
		return keep(why)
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
	data := migrationData{
		layoutRemote: layoutRemote{url: origin}, clone: clone,
		Collection: workspace.Collection(place.Collection), Bucket: bucketDirectory(place.Language), language: place.Language,
	}
	err = tmpl.Execute(&out, data)
	if errors.Is(err, errNotOnDisk) {
		return keep(errNotOnDisk.Error())
	}
	if err != nil {
		return LayoutMove{}, fmt.Errorf(
			"this layout cannot be applied to clones on disk: %w\n"+
				"Use Collection, Bucket, Visibility, Language, Host, Namespace, Owner, Path, Name or FullName", err)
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
		return keep(alreadyInPlace)
	}
	return LayoutMove{From: clone, To: to, Action: "MOVE"}, nil
}

// migratablePlace reads where a clone is filed, or says why that is not
// enough to file it elsewhere.
func migratablePlace(baseDir, clone string) (place workspace.Place, why string) {
	rel, err := filepath.Rel(baseDir, clone)
	if err != nil {
		return place, err.Error()
	}
	place = workspace.Locate(filepath.ToSlash(rel))
	switch {
	case workspace.Collection(place.Collection) == "":
		return place, "not under a collection and a language directory"
	case place.Language == "":
		return place, "no directory says its language; the next clone of its owner files it"
	}
	return place, ""
}

// bucketDirectory is the name clone gives a language directory today, so
// that go and Go do not end up side by side. A name that is not a language's
// is kept.
func bucketDirectory(dir string) string {
	bucket := canonicalLanguage(dir)
	if strings.EqualFold(bucket, dir) || strings.EqualFold(dir, "dockerfile") || strings.EqualFold(dir, "objective-c++") {
		return bucket
	}
	return dir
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

// moveCheckout renames one clone or linked worktree, has relink repair the
// links the move broke, and removes the directories it left empty.
func moveCheckout(baseDir, from, to string, relink func(from, to string)) error {
	if err := mkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	if err := renamePath(from, to); err != nil {
		return err
	}
	relink(from, to)
	// os.Remove deletes only an empty directory, so the first one still in
	// use ends this.
	dir := filepath.Dir(from)
	for len(dir) > len(baseDir) && os.Remove(dir) == nil {
		dir = filepath.Dir(dir)
	}
	return nil
}
