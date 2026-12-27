// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/forge"
	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Mirror.lean: nothing is published on one witness.
func TestVisibilityMatchesModel(t *testing.T) {
	old := recordedVisibility
	t.Cleanup(func() { recordedVisibility = old })
	base := t.TempDir()
	for _, r := range leanvec.Rows(t, "visibility", 3) {
		recordedVisibility = func(string) (bool, bool) { return r.Cols[0] == "private", r.Cols[0] != "unknown" }
		private, known := visibility(base, filepath.Join(base, filepath.FromSlash(r.Cols[1])))
		if private != r.Bool(2) || known != (r.Cols[0] != "unknown") {
			t.Errorf("%q: private=%t known=%t", r.Cols, private, known)
		}
	}
}

// proofs/Corralctl/Mirror.lean: a private clone never goes into a public
// repository.
func TestWrongVisibilityMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "push", 3) {
		err := wrongVisibility(Repo{Private: r.Bool(0)}, resolved{}, forge.Remote{Private: r.Bool(1)})
		if (err == nil) != r.Bool(2) {
			t.Errorf("%q: wrongVisibility = %v", r.Cols, err)
		}
	}
}

// proofs/Corralctl/Mirror.lean: verified means identical.
func TestParityMatchesModel(t *testing.T) {
	refs := func(items []string) map[string]string {
		m := map[string]string{}
		for _, item := range items {
			ref, id, _ := strings.Cut(item, "=")
			m[ref] = id
		}
		return m
	}
	for _, r := range leanvec.Rows(t, "parity", 6) {
		p := compareRefs(refs(r.List(0)), refs(r.List(1)))
		if !slices.Equal(p.missing, r.List(2)) || !slices.Equal(p.differ, r.List(3)) ||
			!slices.Equal(p.extra, r.List(4)) || p.empty() != r.Bool(5) {
			t.Errorf("%q: got %+v", r.Cols, p)
		}
	}
}

// proofs/Corralctl/Mirror.lean: five connection failures in a row open the
// breaker, and fewer never do.
func TestBreakerMatchesModel(t *testing.T) {
	events := map[rune]Result{
		'm': {Action: ActionMirror},
		'u': {Action: ActionError, Message: "ssh: connect: Connection refused"},
		'o': {Action: ActionError, Message: "remote rejected the push"},
	}
	for _, r := range leanvec.Rows(t, "breaker", 3) {
		var b breaker
		for _, e := range r.Cols[0] {
			b.record(events[e])
		}
		if _, tripped := b.tripped(); tripped != r.Bool(1) || b.run != r.Int(2) {
			t.Errorf("%q: tripped=%t run=%d", r.Cols, tripped, b.run)
		}
	}
}
