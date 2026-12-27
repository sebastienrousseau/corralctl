// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package github

import (
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/States.lean: CI is green only when all of it is.
func TestVerdictMatchesModel(t *testing.T) {
	// Every way a check run or a commit status says each of the three.
	says := map[rune][]func(*verdict){
		'p': {
			func(v *verdict) { v.addRun("queued", "") },
			func(v *verdict) { v.addRun("in_progress", "") },
			func(v *verdict) { v.addStatus("pending") },
		},
		'x': {
			func(v *verdict) { v.addRun("completed", "failure") },
			func(v *verdict) { v.addRun("completed", "cancelled") },
			func(v *verdict) { v.addRun("completed", "timed_out") },
			func(v *verdict) { v.addRun("completed", "action_required") },
			func(v *verdict) { v.addRun("completed", "startup_failure") },
			func(v *verdict) { v.addStatus("failure") },
			func(v *verdict) { v.addStatus("error") },
		},
		'o': {
			func(v *verdict) { v.addRun("completed", "success") },
			func(v *verdict) { v.addRun("completed", "neutral") },
			func(v *verdict) { v.addRun("completed", "skipped") },
			func(v *verdict) { v.addStatus("success") },
		},
	}
	for _, r := range leanvec.Rows(t, "ci", 2) {
		for way := range 7 {
			var v verdict
			for _, run := range strings.TrimSuffix(r.Cols[0], ".") {
				says[run][way%len(says[run])](&v)
			}
			if v.String() != r.Cols[1] {
				t.Errorf("%q, way %d: %s", r.Cols, way, v)
			}
		}
	}
}

// proofs/Corralctl/Limits.lean: a listing stops exactly at its limit.
func TestLimitMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "limit", 4) {
		c := &repoCollector{limit: r.Int(0), repos: make([]Repo, r.Int(1))}
		if c.wants() != r.Bool(2) || c.remaining() != r.Int(3) {
			t.Errorf("%q: wants %t, remaining %d", r.Cols, c.wants(), c.remaining())
		}
	}
}
