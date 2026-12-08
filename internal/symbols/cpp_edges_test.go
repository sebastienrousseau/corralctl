// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import "testing"

// TestCPPEdgesDeclareNothing covers lines that look like the start of a
// declaration and name nothing: a bare #define, and a class keyword ending
// its line followed by a forward declaration or by no name at all.
func TestCPPEdgesDeclareNothing(t *testing.T) {
	for name, src := range map[string]string{
		"bare define":                 "#define\n",
		"pending forward declaration": "class\nWidget;\n",
		"pending without a name":      "struct\n{\n",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := extractCPP("x.h", []byte(src), "cpp")
			if err != nil || len(got) != 0 {
				t.Fatalf("extractCPP(%q) = %+v, %v; want nothing", src, got, err)
			}
		})
	}
}

// TestCPPPendingKeywordNamesTheType: a class keyword alone on its line
// takes its name from the next, and its body starts private.
func TestCPPPendingKeywordNamesTheType(t *testing.T) {
	src := "class\nWidget {\n  void hidden();\npublic:\n  void shown();\n};\n"
	got, err := extractCPP("x.h", []byte(src), "cpp")
	if err != nil || len(got) != 3 {
		t.Fatalf("extractCPP = %+v, %v", got, err)
	}
	if got[0].Name != "Widget" || got[1].Exported || !got[2].Exported || got[2].Receiver != "Widget" {
		t.Fatalf("symbols = %+v", got)
	}
}
