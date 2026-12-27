// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package graph

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Order.lean: dependencies come first, and what is reported
// as a cycle is one. The vectors are every graph of three repositories.
func TestTopologicalOrderMatchesModel(t *testing.T) {
	names := func(items []string) []string {
		out := make([]string, 0, len(items))
		for _, item := range items {
			out = append(out, "repo"+item)
		}
		return out
	}
	nodes := []Node{{Name: "repo2"}, {Name: "repo0"}, {Name: "repo1"}}
	for _, r := range leanvec.Rows(t, "order", 3) {
		adj := map[string][]string{}
		for i, deps := range strings.Split(r.Cols[0], ";") {
			if deps != "" {
				adj[names([]string{string(rune('0' + i))})[0]] = names(strings.Split(deps, ","))
			}
		}
		order, cycles := computeTopologicalOrder(nodes, adj)
		if !slices.Equal(order, names(r.List(1))) || !slices.Equal(slices.Concat(cycles...), names(r.List(2))) {
			t.Errorf("%q: order %q, cycles %q", r.Cols, order, cycles)
		}
	}
}
