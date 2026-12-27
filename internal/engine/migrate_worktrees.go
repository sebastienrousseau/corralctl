// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/workspace"
)

// alreadyInPlace is why a clone the layout would not move is kept.
const alreadyInPlace = "already in place"

// planWorktreeMoves works out where the linked worktrees filed among the
// clones belong: beside their clone, wherever clones, the moves planned for
// the clones, puts it.
func planWorktreeMoves(baseDir string, clones []LayoutMove, worktrees []string) []LayoutMove {
	byPath := make(map[string]LayoutMove, len(clones))
	for _, m := range clones {
		byPath[realPath(m.From)] = m
	}
	moves := make([]LayoutMove, 0, len(worktrees))
	for _, wt := range worktrees {
		moves = append(moves, planWorktreeMove(baseDir, wt, byPath))
	}
	return moves
}

// planWorktreeMove works out where one linked worktree belongs.
func planWorktreeMove(baseDir, wt string, clones map[string]LayoutMove) LayoutMove {
	move := LayoutMove{From: wt, Action: "KEEP"}
	clone, ok := clones[realPath(git.MainCheckout(wt))]
	if !ok {
		move.Message = "a linked worktree of a clone that is not in this workspace"
		return move
	}
	move.WorktreeOf = clone.From
	home := clone.To
	if clone.Action == "KEEP" {
		if clone.Message != alreadyInPlace {
			move.Message = "a linked worktree; its clone stays"
			return move
		}
		home = clone.From
	}
	rel, ok := besideClone(baseDir, clone.From, wt)
	if !ok {
		move.Message = "a linked worktree not under a collection and a language directory"
		return move
	}
	to := filepath.Join(filepath.Dir(home), rel)
	if to == filepath.Clean(wt) {
		move.Message = alreadyInPlace
		return move
	}
	move.To, move.Action = to, "MOVE"
	return move
}

// besideClone is the worktree's path relative to the directory its clone is
// in. One filed elsewhere, because its clone has already moved or under
// another language, keeps its path below its own language directory.
func besideClone(baseDir, clone, wt string) (string, bool) {
	rel, err := filepath.Rel(filepath.Dir(clone), wt)
	if err == nil && filepath.IsLocal(rel) {
		return rel, true
	}
	rel, err = filepath.Rel(baseDir, wt)
	if err != nil {
		return "", false
	}
	place := workspace.Locate(filepath.ToSlash(rel))
	if workspace.Collection(place.Collection) == "" || place.Language == "" {
		return "", false
	}
	_, below, ok := strings.Cut(filepath.ToSlash(rel), "/"+place.Language+"/")
	return filepath.FromSlash(below), ok
}

// realPath is path with symbolic links resolved, as git records it, or path
// itself when that fails.
func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// relinkWorktree tells a clone where its linked worktree is now.
func relinkWorktree(_, wt string) {
	if err := repairFromTree(context.Background(), wt); err != nil {
		diag.Warnf("moved linked worktree %s, but could not repair its link: %v (run `git -C %s worktree repair`)", wt, err, wt)
	}
}
