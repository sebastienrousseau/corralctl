// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// parity is how a destination's branches and tags differ from the local
// clone's. A successful push leaves it empty; verify exists because a
// push can succeed and still leave the destination short, for instance
// when a forge rewrites or holds back refs on its side.
type parity struct {
	missing []string // on the clone, not on the destination
	differ  []string // on both, at different objects
	extra   []string // on the destination, not on the clone
}

// compareRefs diffs two ref -> object maps, with each list sorted.
func compareRefs(local, remote map[string]string) parity {
	missing, differ := diffAgainst(local, remote)
	extra, _ := diffAgainst(remote, local)
	return parity{missing: missing, differ: differ, extra: extra}
}

// diffAgainst returns, sorted, the refs of a that b lacks and those b
// holds at a different object.
func diffAgainst(a, b map[string]string) (absent, differ []string) {
	for ref, id := range a {
		if theirs, ok := b[ref]; !ok {
			absent = append(absent, ref)
		} else if theirs != id {
			differ = append(differ, ref)
		}
	}
	slices.Sort(absent)
	slices.Sort(differ)
	return absent, differ
}

// empty reports exact parity.
func (p parity) empty() bool {
	return len(p.missing)+len(p.differ)+len(p.extra) == 0
}

// String names each kind of difference with up to five refs.
func (p parity) String() string {
	var parts []string
	for _, kind := range []struct {
		label string
		refs  []string
	}{{"missing", p.missing}, {"different", p.differ}, {"extra", p.extra}} {
		if len(kind.refs) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%s)", len(kind.refs), kind.label, strings.Join(capNames(kind.refs), ", ")))
		}
	}
	return strings.Join(parts, "; ")
}

// verifyParity lists the destination's refs and fails unless they match
// the clone's exactly.
func verifyParity(ctx context.Context, r Repo, d resolved, pushURL string, cred *git.PushCredential) error {
	local, err := localRefs(ctx, r.Path)
	if err != nil {
		return fmt.Errorf("verify: cannot list local refs: %w", err)
	}
	remote, err := remoteRefs(ctx, r.Path, pushURL, cred)
	if err != nil {
		return fmt.Errorf("verify: cannot list %s's refs: %w", d.Name, err)
	}
	if p := compareRefs(local, remote); !p.empty() {
		return fmt.Errorf("pushed, but %s differs from the local clone: %s", d.Name, p)
	}
	return nil
}

// maxNames is how many ref names one message lists.
const maxNames = 5

// capNames returns at most maxNames names, with a count of the rest.
func capNames(names []string) []string {
	if len(names) <= maxNames {
		return names
	}
	return append(slices.Clone(names[:maxNames]), fmt.Sprintf("and %d more", len(names)-maxNames))
}

// plural picks the singular or plural phrase for n.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
