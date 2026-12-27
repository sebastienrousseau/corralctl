// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// Package leanvec reads what the proved models in proofs/ answer, so that a
// test can check that the Go code answers the same.
//
// `proofs/vectors/<name>.tsv` is written by the Lean program
// proofs/Vectors.lean. The theorems are about the models; replaying the
// vectors is what ties the models to this code.
package leanvec

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// dir is the vectors directory as seen from where go test runs.
var dir = findVectors()

// findVectors looks one level up, for cmd, and then two, for a package
// directly below internal/.
func findVectors() string {
	up := ".."
	if _, err := os.Stat(filepath.Join(up, "proofs")); err != nil {
		up = filepath.Join(up, "..")
	}
	return filepath.Join(up, "proofs", "vectors")
}

// Row is one input and the model's answer to it.
type Row struct {
	tb testing.TB
	// Cols are the columns, as Vectors.lean writes them.
	Cols []string
}

// Rows returns the rows of a vectors file, and fails the test unless there
// are some and each has the given number of columns.
func Rows(tb testing.TB, name string, columns int) []Row {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name+".tsv")) // #nosec G304 -- a test's own fixture
	if err != nil {
		tb.Fatalf("read the vectors: %v", err)
	}
	var rows []Row
	for line := range strings.Lines(string(data)) {
		cols := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(cols) != columns {
			tb.Fatalf("%s.tsv: %d columns in %q, want %d", name, len(cols), line, columns)
		}
		rows = append(rows, Row{tb: tb, Cols: cols})
	}
	if len(rows) == 0 {
		tb.Fatalf("%s.tsv is empty", name)
	}
	return rows
}

// Text returns column i, which Vectors.lean wrote as a quoted string.
func (r Row) Text(i int) string {
	r.tb.Helper()
	return parse(r, i, strconv.Unquote)
}

// Int returns column i as a number.
func (r Row) Int(i int) int {
	r.tb.Helper()
	return parse(r, i, strconv.Atoi)
}

// Bool returns column i as true or false.
func (r Row) Bool(i int) bool {
	r.tb.Helper()
	return parse(r, i, strconv.ParseBool)
}

// List returns the comma-separated items of column i; none when it is empty.
func (r Row) List(i int) []string {
	if r.Cols[i] == "" {
		return nil
	}
	return strings.Split(r.Cols[i], ",")
}

func parse[T any](r Row, i int, read func(string) (T, error)) T {
	r.tb.Helper()
	v, err := read(r.Cols[i])
	if err != nil {
		r.tb.Fatalf("column %d of %q: %v", i, r.Cols, err)
	}
	return v
}
