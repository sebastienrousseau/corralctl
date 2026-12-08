// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import "testing"

// TestSwiftTupleBindingDeclaresNoName: `let (a, b) = pair` binds names the
// line scanner cannot attribute to one declaration, so it records none,
// while `class func` stays a method of its type.
func TestSwiftTupleBindingDeclaresNoName(t *testing.T) {
	src := "struct S {\n  let (a, b) = pair\n  class func make() {}\n}\n"
	got, err := extractSwift("S.swift", []byte(src), "swift")
	if err != nil || len(got) != 2 {
		t.Fatalf("extractSwift = %+v, %v", got, err)
	}
	if got[1].Name != "make" || got[1].Kind != KindMethod || got[1].Receiver != "S" {
		t.Fatalf("class func = %+v", got[1])
	}
}
