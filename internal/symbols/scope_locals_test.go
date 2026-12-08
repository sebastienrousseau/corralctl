// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"strings"
	"testing"
)

// symbolKeys renders symbols as Receiver.Name for a compact comparison.
func symbolKeys(syms []Symbol) string {
	keys := make([]string, 0, len(syms))
	for _, s := range syms {
		keys = append(keys, s.Receiver+"."+s.Name)
	}
	return strings.Join(keys, " ")
}

// TestKotlinLocalsAndExtensions: a val, var or fun declared inside a
// function body is local and not recorded; a closed class does not own
// the bodies after it; an extension function is named for itself and
// belongs to the type it extends.
func TestKotlinLocalsAndExtensions(t *testing.T) {
	src := `class A {
  val x = 1
  fun f() {
    val local = 2
    var count = 0
  }
}
fun String.shout(): String = this
fun <T> List<T>.second(): T = this[1]
fun after() {
  val y = 3
}
`
	got, err := extractKotlin("A.kt", []byte(src), "kotlin")
	if err != nil {
		t.Fatal(err)
	}
	want := ".A A.x A.f String.shout List.second .after"
	if keys := symbolKeys(got); keys != want {
		t.Fatalf("symbols = %s\nwant      %s", keys, want)
	}
}

// TestSwiftLocalsAreNotMembers: a let or var inside a function body is
// local, and a closed type does not own a later top-level function body.
func TestSwiftLocalsAreNotMembers(t *testing.T) {
	src := `struct S {
  let a = 1
  func f() {
    let local = 2
    var n = 0
  }
}
func after() {
  let y = 3
}
let top = 4
`
	got, err := extractSwift("S.swift", []byte(src), "swift")
	if err != nil {
		t.Fatal(err)
	}
	want := ".S S.a S.f .after .top"
	if keys := symbolKeys(got); keys != want {
		t.Fatalf("symbols = %s\nwant      %s", keys, want)
	}
}

// TestKotlinNamelessTypeDeclaresNothing: a class keyword with no name
// after it, as on a line cut mid-declaration, records nothing.
func TestKotlinNamelessTypeDeclaresNothing(t *testing.T) {
	got, err := extractKotlin("x.kt", []byte("class\ninterface (\n"), "kotlin")
	if err != nil || len(got) != 0 {
		t.Fatalf("extractKotlin = %+v, %v; want nothing", got, err)
	}
}
