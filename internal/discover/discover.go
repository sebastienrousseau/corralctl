// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// Package discover provides pruned filesystem traversal to detect unmanaged
// and untracked Git repositories.
package discover

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// Seams for filesystem and Git operations, allowing deterministic unit testing.
var (
	walkDir       = filepath.WalkDir
	statPath      = os.Stat
	isRepository  = git.IsRepository
	remoteOrigin  = git.RemoteOriginFromConfig
	currentBranch = git.CurrentBranch
	isEmpty       = git.IsEmpty
)

// Candidate represents a local Git repository discovered on the filesystem.
type Candidate struct {
	// Name is the base name of the repository folder.
	Name string `json:"name"`
	// Path is the absolute or resolved filesystem path of the repository.
	Path string `json:"path"`
	// HasRemote indicates whether an origin remote is configured.
	HasRemote bool `json:"has_remote"`
	// RemoteURL is the configured remote URL for origin, if present.
	RemoteURL string `json:"remote_url,omitempty"`
	// DefaultBranch is the currently checked-out or default branch.
	DefaultBranch string `json:"default_branch"`
	// IsEmpty indicates whether the repository has any commits.
	IsEmpty bool `json:"is_empty"`
	// DetectedLang is the primary language detected from build manifests.
	DetectedLang string `json:"detected_language"`
}

// Options configures the discovery crawler.
type Options struct {
	// BaseDir is the directory where discovery begins.
	BaseDir string
	// ExcludePaths holds directory prefixes to skip entirely during traversal.
	ExcludePaths []string
	// UntrackedOnly, when true, returns only repositories without an origin remote.
	UntrackedOnly bool
	// MaxDepth limits the directory traversal depth (0 means unbounded).
	MaxDepth int
}

// Discover traverses opts.BaseDir, returning all Git repositories matching options.
func Discover(ctx context.Context, opts Options) ([]Candidate, error) {
	if strings.TrimSpace(opts.BaseDir) == "" {
		return nil, errors.New("base directory cannot be empty")
	}
	cleanBase := filepath.Clean(opts.BaseDir)
	info, err := statPath(cleanBase)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("base path is not a directory")
	}

	w := &crawl{ctx: ctx, opts: opts, base: cleanBase}
	if err := walkDir(cleanBase, w.visit); err != nil {
		return nil, err
	}

	candidates := w.candidates
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Path < candidates[j].Path
	})

	return candidates, nil
}

// crawl is Discover's state across one walk of the base directory.
type crawl struct {
	ctx        context.Context
	opts       Options
	base       string
	candidates []Candidate
}

// visit is the fs.WalkDirFunc for one discovery walk.
func (w *crawl) visit(path string, d fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		if filepath.Clean(path) == w.base {
			return walkErr
		}
		return nil
	}
	if w.ctx.Err() != nil {
		return w.ctx.Err()
	}
	if path == w.base || !d.IsDir() {
		return nil
	}
	if w.prune(path, d.Name()) {
		return fs.SkipDir
	}
	if isRepository(path) {
		w.collect(path)
		return fs.SkipDir
	}
	return nil
}

// prune reports a directory that must not be descended into: a known
// build or dependency tree, one past MaxDepth, or one under an exclusion.
func (w *crawl) prune(path, name string) bool {
	return shouldPrune(name) || w.tooDeep(path) || w.excluded(path)
}

// tooDeep reports a directory at or beyond opts.MaxDepth below the base.
func (w *crawl) tooDeep(path string) bool {
	if w.opts.MaxDepth <= 0 {
		return false
	}
	rel, relErr := filepath.Rel(w.base, path)
	return relErr == nil && strings.Count(filepath.ToSlash(rel), "/") >= w.opts.MaxDepth
}

// excluded reports a directory under one of opts.ExcludePaths.
func (w *crawl) excluded(path string) bool {
	pathSlash := filepath.ToSlash(path)
	for _, excl := range w.opts.ExcludePaths {
		if strings.HasPrefix(pathSlash, filepath.ToSlash(filepath.Clean(excl))) {
			return true
		}
	}
	return false
}

// collect inspects a repository and keeps it if the options allow.
func (w *crawl) collect(path string) {
	cand, candErr := inspectCandidate(w.ctx, path)
	if candErr == nil && (!w.opts.UntrackedOnly || !cand.HasRemote) {
		w.candidates = append(w.candidates, cand)
	}
}

func inspectCandidate(ctx context.Context, path string) (Candidate, error) {
	name := filepath.Base(path)
	cand := Candidate{
		Name:    name,
		Path:    path,
		IsEmpty: isEmpty(ctx, path),
	}

	remote, err := remoteOrigin(path)
	if err == nil && strings.TrimSpace(remote) != "" {
		cand.HasRemote = true
		cand.RemoteURL = strings.TrimSpace(remote)
	}

	branch, branchErr := currentBranch(ctx, path)
	if branchErr == nil && branch != "" {
		cand.DefaultBranch = branch
	} else {
		cand.DefaultBranch = "main"
	}

	cand.DetectedLang = detectLanguage(path)
	return cand, nil
}

func shouldPrune(name string) bool {
	switch name {
	case ".git", ".cache", ".next", ".venv", "DerivedData", "Pods",
		"build", "dist", "node_modules", "target", "vendor", "venv",
		".cargo", ".idea", ".vscode":
		return true
	default:
		return false
	}
}

func detectLanguage(path string) string {
	checks := []struct {
		file string
		lang string
	}{
		{"go.mod", "Go"},
		{"Cargo.toml", "Rust"},
		{"package.json", "TypeScript"},
		{"pyproject.toml", "Python"},
		{"requirements.txt", "Python"},
		{"pom.xml", "Java"},
		{"build.gradle", "Java"},
		{"Package.swift", "Swift"},
	}
	for _, c := range checks {
		if _, err := statPath(filepath.Join(path, c.file)); err == nil {
			return c.lang
		}
	}
	return "other"
}
