// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import "testing"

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
