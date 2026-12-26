// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"strings"
	"testing"
)

// TestJavaLinesThatDeclareNoMethod covers parenthesised lines that are not
// declarations: one opening with "(", an assignment from a call, and a
// keyword followed by a condition.
func TestJavaLinesThatDeclareNoMethod(t *testing.T) {
	src := "class A {\n  (x);\n  int y = compute();\n  if (y) {}\n}\n"
	got, err := extractJava("A.java", []byte(src), "java")
	if err != nil || len(got) != 1 || got[0].Name != "A" {
		t.Fatalf("extractJava = %+v, %v; want only the class", got, err)
	}
}

// TestJavaCallsInBodiesAreNotDeclarations: a call inside a method body,
// an initializer block or a nested class's closed-over body declares
// nothing; only members written directly in a type body are recorded.
func TestJavaCallsInBodiesAreNotDeclarations(t *testing.T) {
	src := `public class Outer {
  static { init(); }
  public int run(int x) {
    log(x);
    return compute(x);
  }
  static class Inner {
    void inner() {
      helper();
    }
  }
  void after() {
    tail();
  }
}
`
	got, err := extractJava("Outer.java", []byte(src), "java")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got))
	for _, s := range got {
		names = append(names, s.Receiver+"."+s.Name)
	}
	want := []string{".Outer", "Outer.run", "Outer.Inner", "Inner.inner", "Outer.after"}
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Fatalf("symbols = %v, want %v", names, want)
	}
}
