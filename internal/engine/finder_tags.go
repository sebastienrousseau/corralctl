// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
)

// finderNone is the "no colour" index. corralctl writes every managed tag
// without a colour: Finder has only seven, and they belong to the user's own
// tags (an area scheme such as Work or Personal). A colour here would give
// the same dot two meanings across the disk.
const finderNone = 0

var (
	readFinderTags   = platformReadFinderTags
	writeFinderTags  = platformWriteFinderTags
	inspectGitStatus = git.InspectRepoStatus
)

// ApplyCandidateFinderTags tags a repository found by adopt: "New Repo" when
// it has no remote yet, otherwise only stale managed tags are cleared.
func ApplyCandidateFinderTags(path string, isNew bool) error {
	existing, err := readFinderTags(path)
	if err != nil {
		return err
	}
	var managed []string
	if isNew {
		managed = append(managed, finderTag("New Repo", finderNone))
	}
	return writeFinderTags(path, mergeFinderTags(existing, managed))
}

// RefreshRepoFinderTags audits local git status and re-applies the managed
// Finder tag for an existing repository on disk without a network sync.
func RefreshRepoFinderTags(path string) error {
	return applyFinderTags(path, github.Repo{}, RepoResult{Action: "SYNC", Message: "refreshed"})
}

func applyFinderTags(path string, repo github.Repo, result RepoResult) error {
	existing, err := readFinderTags(path)
	if err != nil {
		return err
	}
	return writeFinderTags(path, mergeFinderTags(existing, managedFinderTags(path, repo, result)))
}

// managedFinderTags is at most one tag: the state that needs attention.
// A clean, synced repository gets none, and visibility, collection and
// ecosystem are already the folder path (Public/Go/repo), so they are not
// repeated as tags.
func managedFinderTags(path string, repo github.Repo, result RepoResult) []string {
	status, _ := inspectGitStatus(context.Background(), path)
	if name := determineOperationalTag(status, repo, result); name != "" {
		return []string{finderTag(name, finderNone)}
	}
	return nil
}

func determineOperationalTag(status git.RepoStatus, repo github.Repo, result RepoResult) string {
	switch {
	case needsFix(status, result):
		return "Needs Fix"
	case status.IsDirty || status.HasUnpushed || status.HasStash:
		return "In-Flight"
	case status.HasWorktree:
		return "Worktree"
	case repo.Archived:
		return "On Hold"
	case isExperiment(repo):
		return "Experiment"
	case status.IsDormant:
		return "Dormant"
	default:
		return ""
	}
}

// needsFix reports a failed run or a clone stuck in a conflict or divergence.
func needsFix(status git.RepoStatus, result RepoResult) bool {
	return result.Action == "ERROR" || strings.HasPrefix(result.Action, "FAIL") || status.HasConflict || status.IsDiverged
}

// isExperiment reports a fork, template or mirror.
func isExperiment(repo github.Repo) bool {
	return repo.Fork || repo.IsTemplate || repo.IsMirror
}

func extractFinderColor(tags []string) int {
	for _, tag := range tags {
		parts := strings.SplitN(tag, "\n", 2)
		if len(parts) == 2 {
			if c, err := strconv.Atoi(parts[1]); err == nil && c > 0 {
				return c
			}
		}
	}
	return 0
}

func mergeFinderTags(existing, managed []string) []string {
	merged := make([]string, 0, len(existing)+len(managed))
	seen := make(map[string]struct{}, len(existing)+len(managed))
	for _, tag := range existing {
		if isManagedFinderTag(tag) {
			continue
		}
		if _, ok := seen[tag]; !ok {
			seen[tag] = struct{}{}
			merged = append(merged, tag)
		}
	}
	sort.Strings(managed)
	for _, tag := range managed {
		if _, ok := seen[tag]; !ok {
			seen[tag] = struct{}{}
			merged = append(merged, tag)
		}
	}
	return merged
}

func isManagedFinderTag(tag string) bool {
	name := strings.SplitN(tag, "\n", 2)[0]
	switch name {
	case "Active", "In-Flight", "Pristine", "Dormant", "Worktree", "On Hold", "Needs Fix", "Experiment", "New Repo", "GitHub", "Fork", "Archived", "Template", "Mirror":
		return true
	}
	// Older releases also wrote these; they stay managed so a sync removes them.
	return strings.HasPrefix(name, "Visibility: ") || strings.HasPrefix(name, "Collection: ") || strings.HasPrefix(name, "Ecosystem: ") || strings.HasPrefix(name, "Owner: ")
}

func canonicalVisibility(visibility string) string {
	if strings.EqualFold(visibility, "private") {
		return "Private"
	}
	return "Public"
}

func finderTag(name string, color int) string {
	return name + "\n" + strconv.Itoa(color)
}
