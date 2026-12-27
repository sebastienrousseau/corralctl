// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Names.lean: no name is read as an option, and an object
// id is nothing but hex digits.
func TestNamesMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "names", 5) {
		name := r.Text(0)
		if err := validateRemoteName(name); (err == nil) != r.Bool(2) {
			t.Errorf("validateRemoteName(%q) = %v", name, err)
		}
		if err := validatePushBranch(name); (err == nil) != r.Bool(3) {
			t.Errorf("validatePushBranch(%q) = %v", name, err)
		}
	}
}

func TestObjectIDsMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "hex", 4) {
		id := r.Text(0)
		if o, h := isObjectID(id), isHex(id); o != r.Bool(1) || h != r.Bool(3) {
			t.Errorf("%q: isObjectID = %t, isHex = %t", id, o, h)
		}
	}
}

// proofs/Corralctl/Env.lean: git reads the user's settings and then ours.
func TestWithConfigMatchesModel(t *testing.T) {
	pairs := []configPair{{"core.hooksPath", "none"}, {"user.name", "ours"}}
	for _, r := range leanvec.Rows(t, "env", 4) {
		var env []string
		if r.Text(0) != "" {
			env = strings.Split(r.Text(0), "|")
		}
		if got := inheritedConfigCount(env); got != r.Int(1) {
			t.Errorf("%q: inheritedConfigCount = %d", r.Cols, got)
		}
		if got := strings.Join(withConfig(env, pairs[:r.Int(2)]...), "|"); got != r.Text(3) {
			t.Errorf("%q: withConfig = %q", r.Cols, got)
		}
	}
}
