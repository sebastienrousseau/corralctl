// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/workspace"
)

// ByForgeLayout names the built-in layout that keeps repositories from
// several forges apart. It is accepted wherever a layout template is.
const ByForgeLayout = "by-forge"

// byForgeTemplate is what ByForgeLayout stands for. The collection and
// language stay first, where the index, `exec` and `doctor` read them. Path
// is the repository's whole path on its host, so nested groups that hold a
// repository of the same name do not meet.
const byForgeTemplate = "{{.Collection}}/{{.Bucket}}/{{.Host}}/{{.Path}}"

// remoteParts is where a repository lives, as a layout uses it.
type remoteParts struct {
	host, namespace, path string
}

var errNoRemoteIdentity = errors.New("the repository's host and path could not be read from its remote URL")

// splitRemoteURL reads the host, namespace and path from a remote URL. It
// refuses a URL with a part that could not be a directory of its own: the
// value reaches here from a clone's config, which anybody may have written.
func splitRemoteURL(raw string) (remoteParts, error) {
	host, path, ok := git.SplitRemote(raw)
	namespace, _, nested := cutLast(path, "/")
	if !ok || !nested {
		return remoteParts{}, errNoRemoteIdentity
	}
	for _, part := range append(strings.Split(path, "/"), host) {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") || strings.ContainsFunc(part, notInDirectoryName) {
			return remoteParts{}, errNoRemoteIdentity
		}
	}
	return remoteParts{host: host, namespace: namespace, path: path}, nil
}

// notInDirectoryName reports a character that is a separator on some
// platform, or that a terminal would act on.
func notInDirectoryName(r rune) bool {
	return r < ' ' || r == 0x7f || strings.ContainsRune(`\:*?"<>|`, r)
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// layoutRemote supplies the layout fields read from a remote URL. They are
// methods, so a template that uses one a repository cannot answer fails
// instead of rendering an empty directory name.
type layoutRemote struct{ url string }

// Host is the hosting service's domain, such as "gitlab.com", also when the
// URL names the host it serves ssh over port 443 from.
func (l layoutRemote) Host() (string, error) {
	parts, err := splitRemoteURL(l.url)
	return forgeHost(parts.host), err
}

// Namespace is everything between the host and the repository's name,
// nested groups included: "group/subgroup".
func (l layoutRemote) Namespace() (string, error) {
	parts, err := splitRemoteURL(l.url)
	return parts.namespace, err
}

// Path is the namespace and the repository's name as the URL spells them.
func (l layoutRemote) Path() (string, error) {
	parts, err := splitRemoteURL(l.url)
	return parts.path, err
}

// refuseSecondForge stops a classic-layout run into a workspace whose
// classic layout already holds clones from another host. The classic
// layout has no place for the host, so owner/tool on two forges is one
// directory, and which of them gets it would depend on which ran first.
func refuseSecondForge(opts RunOptions, repos []github.Repo) error {
	if !usesClassicLayout(opts) {
		return nil
	}
	listed := map[string]bool{}
	for _, repo := range repos {
		if parts, err := splitRemoteURL(repo.CloneURL); err == nil {
			listed[forgeHost(parts.host)] = true
		}
	}
	if len(listed) == 0 {
		return nil
	}
	others := map[string]bool{}
	for _, paths := range discoverExistingRepos(opts.BaseDir) {
		for _, path := range paths {
			if host := classicCloneHost(opts.BaseDir, path); host != "" && !listed[host] {
				others[host] = true
			}
		}
	}
	if len(others) == 0 {
		return nil
	}
	return fmt.Errorf(
		"refusing to add repositories from %s: %s already holds clones from %s, "+
			"and the default layout cannot tell two forges apart\n"+
			"Preview the layout that can with `corralctl migrate --dry-run`, apply it with "+
			"`corralctl migrate --yes`, then pass --layout %s. A different --base-dir also works",
		nameList(listed), opts.BaseDir, nameList(others), ByForgeLayout)
}

// classicCloneHost is the forge host of a clone that sits where the classic
// layout puts one, and "" for any other clone. Work is left out: `adopt`
// files repositories there from anywhere, and no listing ever writes to it.
func classicCloneHost(baseDir, path string) string {
	rel, err := filepath.Rel(baseDir, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	collection := workspace.Collection(parts[0])
	if len(parts) != 3 || !slices.Contains([]string{"Public", "Private", "Forks"}, collection) {
		return ""
	}
	origin, err := gitRemoteOrigin(path)
	if err != nil {
		return ""
	}
	remote, err := splitRemoteURL(origin)
	// A host without a dot is an alias from the user's ssh config, such as
	// git@github-work:owner/repo. Which forge it means is not known here,
	// so it is no evidence of a second one.
	if err != nil || !strings.Contains(remote.host, ".") {
		return ""
	}
	return forgeHost(remote.host)
}

// forgeHost folds the hosts a forge serves ssh over port 443 from into the
// forge's own.
func forgeHost(host string) string {
	return strings.TrimPrefix(strings.TrimPrefix(host, "altssh."), "ssh.")
}

func nameList(set map[string]bool) string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
