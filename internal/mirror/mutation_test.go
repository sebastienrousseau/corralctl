// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"strings"
	"testing"
)

// These pin boundaries that mutation testing (make mutation) found no
// test holding: each fails if its comparison is loosened or tightened.

func TestBoundBoundaries(t *testing.T) {
	if got := bound("abcde", 5); got != "abcde" {
		t.Fatalf("a string of exactly n bytes is kept whole, got %q", got)
	}
	// Continuation bytes from the start: the cut walks back to zero and
	// stops there rather than indexing before the string.
	if got := bound("\x80\x80\x80", 1); got != "…" {
		t.Fatalf("bound of continuation bytes = %q", got)
	}
}

func TestHostOfLeadingAt(t *testing.T) {
	if got := hostOf("@example.com:me/r.git"); got != "example.com" {
		t.Fatalf("hostOf with an empty user = %q", got)
	}
}

func TestParityBoundaries(t *testing.T) {
	if (parity{missing: []string{"a"}, differ: []string{"b"}}).empty() {
		t.Fatal("missing and different refs are not parity")
	}
	if (parity{differ: []string{"b"}, extra: []string{"c"}}).empty() {
		t.Fatal("different and extra refs are not parity")
	}
	if s := (parity{extra: []string{"c"}}).String(); s != "1 extra (c)" {
		t.Fatalf("String names only the kinds present, got %q", s)
	}
	five := []string{"a", "b", "c", "d", "e"}
	if got := capNames(five, 5); strings.Join(got, ",") != "a,b,c,d,e" {
		t.Fatalf("exactly n names are kept without a count, got %v", got)
	}
}
