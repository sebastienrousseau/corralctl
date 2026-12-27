// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Paths.lean: a layout cannot leave the workspace.
func TestCleanLayoutPathMatchesModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the model splits paths at slashes only")
	}
	for _, r := range leanvec.Rows(t, "paths", 3) {
		got, err := cleanLayoutPath(r.Text(0))
		if got != r.Text(2) || (err != nil) != (r.Text(2) == "") {
			t.Errorf("cleanLayoutPath(%s) = %q, %v; model says %s", r.Cols[0], got, err, r.Cols[2])
		}
	}
}

// proofs/Corralctl/Owners.lean: the majority decides, and a second owner is
// refused in a workspace that has one.
func TestOwnerSurveyMatchesModel(t *testing.T) {
	diag.SetOutput(t.Output())
	t.Cleanup(func() { diag.SetOutput(nil) })
	for _, r := range leanvec.Rows(t, "owners", 8) {
		s := ownerSurvey{own: filed{r.Int(0), r.Int(1)}, all: filed{r.Int(2), r.Int(3)}}
		if r.Bool(5) {
			s.others = map[string]bool{"someone": true}
		}
		if got := s.prefersByOwner(r.Bool(4)); got != r.Bool(6) {
			t.Errorf("%q: prefersByOwner = %t", r.Cols, got)
		}
		if err := s.checkOwners(RunOptions{Owner: "acme"}); (err != nil) != r.Bool(7) {
			t.Errorf("%q: checkOwners = %v", r.Cols, err)
		}
	}
}

// proofs/Corralctl/Owners.lean: no two clones end up in one place, and none
// inside another.
func TestRefuseLayoutConflictsMatchesModel(t *testing.T) {
	base := t.TempDir()
	for _, r := range leanvec.Rows(t, "conflicts", 2) {
		targets := strings.Fields(r.Cols[0])
		moves := make([]LayoutMove, 0, len(targets))
		for i, target := range targets {
			moves = append(moves, LayoutMove{
				From: filepath.Join(base, "old", fmt.Sprint(i)), To: filepath.Join(base, filepath.FromSlash(target)), Action: "MOVE",
			})
		}
		if err := refuseLayoutConflicts(base, moves); (err == nil) != r.Bool(1) {
			t.Errorf("targets %q: %v; model accepts: %s", r.Cols[0], err, r.Cols[1])
		}
	}
}

// proofs/Corralctl/Guards.lean: exit 0 means that everything worked.
func TestExitStatusMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "exit", 4) {
		o := &runOutcome{summary: Summary{Canceled: r.Bool(0), Failed: r.Int(2)}}
		if r.Bool(1) {
			o.outputErr = errors.New("broken pipe")
		}
		got := 0
		if err := runOutcomeError(o); err != nil {
			got = exitStatus(err)
		}
		if got != r.Int(3) {
			t.Errorf("%q: exit status %d", r.Cols, got)
		}
	}
}
