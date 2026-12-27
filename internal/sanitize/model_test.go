// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package sanitize

import (
	"testing"
	"unicode/utf8"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Sanitize.lean: no control or invisible character gets
// through, and the output is bounded.
func TestUntrustedMatchesModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "sanitize", 3) {
		if got := Untrusted(r.Text(1), r.Int(0)); got != r.Text(2) {
			t.Errorf("Untrusted(%s, %s) = %q, model says %s", r.Cols[1], r.Cols[0], got, r.Cols[2])
		}
	}
}

// Every character there is, one at a time: Go drops exactly what the model
// drops, whatever version of Unicode this Go has.
func TestDroppedCharactersMatchModel(t *testing.T) {
	ranges := leanvec.Rows(t, "dropped", 2)
	for c := range rune(utf8.MaxRune + 1) {
		if !utf8.ValidRune(c) {
			continue
		}
		for len(ranges) > 0 && int(c) > ranges[0].Int(1) {
			ranges = ranges[1:]
		}
		want := len(ranges) > 0 && int(c) >= ranges[0].Int(0)
		if got := Untrusted(string(c), 1) == ""; got != want {
			t.Errorf("%U: dropped = %t, model says %t", c, got, want)
		}
	}
}
