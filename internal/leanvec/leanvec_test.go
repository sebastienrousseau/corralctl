// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package leanvec

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// failing records a fatal failure instead of ending the test.
type failing struct {
	testing.TB
	message string
}

func (f *failing) Helper() {}

func (f *failing) Fatalf(format string, args ...any) {
	f.message = fmt.Sprintf(format, args...)
	panic(f)
}

func failure(t *testing.T, run func(tb testing.TB)) (message string) {
	t.Helper()
	f := &failing{TB: t}
	defer func() {
		if r := recover(); r != nil && r != any(f) {
			panic(r)
		}
		message = f.message
	}()
	run(f)
	return ""
}

func vectors(t *testing.T, content string) {
	t.Helper()
	old := dir
	t.Cleanup(func() { dir = old })
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "v.tsv"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRows(t *testing.T) {
	vectors(t, "\"a\\tb\"\t3\ttrue\tx,y\r\n\"\"\t0\tfalse\t\n")
	rows := Rows(t, "v", 4)
	if len(rows) != 2 {
		t.Fatalf("rows = %v", rows)
	}
	r := rows[0]
	if r.Text(0) != "a\tb" || r.Int(1) != 3 || !r.Bool(2) || !slices.Equal(r.List(3), []string{"x", "y"}) {
		t.Fatalf("first row read as %q", r.Cols)
	}
	if got := rows[1].List(3); got != nil {
		t.Fatalf("an empty column is %q, want no items", got)
	}
}

// A vectors file that is missing, empty or malformed must fail the test that
// reads it: passing with nothing compared would look like agreement.
func TestRowsRefusesAnUnusableFile(t *testing.T) {
	vectors(t, "")
	for name, tc := range map[string]struct {
		run  func(tb testing.TB)
		want string
	}{
		"missing": {func(tb testing.TB) { Rows(tb, "absent", 1) }, "read the vectors"},
		"empty":   {func(tb testing.TB) { Rows(tb, "v", 1) }, "is empty"},
	} {
		if got := failure(t, tc.run); !strings.Contains(got, tc.want) {
			t.Errorf("%s: failure %q, want %q", name, got, tc.want)
		}
	}
	vectors(t, "x\ty\n")
	if got := failure(t, func(tb testing.TB) { Rows(tb, "v", 3) }); !strings.Contains(got, "2 columns") {
		t.Errorf("wrong width: failure %q", got)
	}
	if got := failure(t, func(tb testing.TB) { Rows(tb, "v", 2)[0].Int(0) }); !strings.Contains(got, "column 0") {
		t.Errorf("not a number: failure %q", got)
	}
}
