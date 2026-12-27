//go:build ignore

// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// proof_check verifies that the proofs still stand for the code.
//
// Lean checks the theorems, and they are about models. Each row of
// proofs/MODELS.tsv names a Go function, the model it is compared with, the
// vectors the model wrote, and the Go test that replays them. This checks
// that all four exist, that the test uses the function and the vectors, that
// no vectors go unread, and that no proof is assumed rather than given.
//
//	go run scripts/proof_check.go         # check
//	go run scripts/proof_check.go -list   # and name every function without a model
//
// It needs no Lean. `make proofs` also builds the proofs and checks that the
// committed vectors are the ones the models write.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// assumed matches what makes Lean accept a statement without a proof its
// kernel has checked.
var assumed = regexp.MustCompile(`\b(sorry|admit|axiom|native_decide|unsafe|implemented_by|extern)\b`)

type row struct{ file, function, model, vectors, test string }

type checker struct {
	problems []string
	modelled map[string]bool
}

func (c *checker) fail(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

func main() {
	c := &checker{modelled: map[string]bool{}}
	rows := c.readRows()
	read := map[string]bool{}
	for _, r := range rows {
		c.checkRow(r)
		read[r.vectors+".tsv"] = true
	}
	c.checkVectors(read)
	theorems := c.checkLean()
	c.checkReadme(theorems)
	if len(c.problems) > 0 {
		fmt.Fprintf(os.Stderr, "proof-check: %d problem(s)\n  %s\n", len(c.problems), strings.Join(c.problems, "\n  "))
		os.Exit(1)
	}
	all := functions()
	if slices.Contains(os.Args[1:], "-list") {
		for _, fn := range all {
			if !c.modelled[fn] {
				fmt.Println(fn)
			}
		}
	}
	fmt.Printf("proof-check: %d theorems; %d of %d functions replayed against a proved model, the rest rest on tests\n",
		theorems, len(c.modelled), len(all))
}

func (c *checker) readRows() []row {
	var rows []row
	for line := range strings.Lines(string(c.read("proofs/MODELS.tsv"))) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if strings.HasPrefix(line, "#") {
			continue
		}
		if len(f) != 5 {
			c.fail("MODELS.tsv: want 5 columns in %q", line)
			continue
		}
		rows = append(rows, row{f[0], f[1], f[2], f[3], f[4]})
	}
	return rows
}

func (c *checker) checkRow(r row) {
	if funcIn(r.file, r.function) == nil {
		c.fail("%s has no function %s", r.file, r.function)
	}
	c.modelled[r.file+" "+r.function] = true
	module, def, _ := strings.Cut(r.model, ".")
	lean := string(c.read("proofs/Corralctl/" + module + ".lean"))
	if !regexp.MustCompile(`(?m)^def ` + regexp.QuoteMeta(def) + `\b`).MatchString(lean) {
		c.fail("proofs/Corralctl/%s.lean does not define %s", module, def)
	}
	body := modelTest(filepath.Dir(r.file), r.test)
	if body == nil {
		c.fail("no model*_test.go in %s has the test %s", filepath.Dir(r.file), r.test)
		return
	}
	calls, literals := uses(body)
	if !calls[r.function] {
		c.fail("%s does not call %s", r.test, r.function)
	}
	if !literals[`"`+r.vectors+`"`] {
		c.fail("%s does not read the vectors %q", r.test, r.vectors)
	}
}

func (c *checker) checkVectors(read map[string]bool) {
	files, _ := filepath.Glob("proofs/vectors/*.tsv")
	for _, f := range files {
		if !read[filepath.Base(f)] {
			c.fail("%s is replayed by no test in MODELS.tsv", f)
		}
		delete(read, filepath.Base(f))
	}
	for name := range read {
		c.fail("proofs/vectors/%s does not exist", name)
	}
}

// checkLean looks for assumptions in place of proofs, and for a module the
// build would leave out. It returns how many theorems there are.
func (c *checker) checkLean() int {
	files, _ := filepath.Glob("proofs/Corralctl/*.lean")
	root := string(c.read("proofs/Corralctl.lean"))
	theorems := 0
	for _, f := range files {
		text := string(c.read(f))
		if word := assumed.FindString(text); word != "" {
			c.fail("%s contains %q", f, word)
		}
		module := strings.TrimSuffix(filepath.Base(f), ".lean")
		if !strings.Contains(root+"\n", "import Corralctl."+module+"\n") {
			c.fail("proofs/Corralctl.lean does not import %s", module)
		}
		theorems += strings.Count(text, "\ntheorem ")
	}
	return theorems
}

// checkReadme holds the two numbers proofs/README.md gives to the truth.
func (c *checker) checkReadme(theorems int) {
	want := fmt.Sprintf("%d theorems about models of %d functions", theorems, len(c.modelled))
	if !strings.Contains(string(c.read("proofs/README.md")), want) {
		c.fail("proofs/README.md should say %q", want)
	}
}

func (c *checker) read(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		c.fail("%v", err)
	}
	return data
}

// funcIn returns the declaration of a function or method, or nil.
func funcIn(path, name string) *ast.FuncDecl {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// modelTest returns the named test from the package's model test files.
func modelTest(dir, name string) *ast.FuncDecl {
	files, _ := filepath.Glob(filepath.Join(dir, "model*_test.go"))
	for _, f := range files {
		if fn := funcIn(f, name); fn != nil {
			return fn
		}
	}
	return nil
}

// uses returns the functions a declaration calls and its string literals.
func uses(fn *ast.FuncDecl) (calls, literals map[string]bool) {
	calls, literals = map[string]bool{}, map[string]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			switch f := n.Fun.(type) {
			case *ast.Ident:
				calls[f.Name] = true
			case *ast.SelectorExpr:
				calls[f.Sel.Name] = true
			}
		case *ast.BasicLit:
			literals[n.Value] = true
		}
		return true
	})
	return calls, literals
}

// functions names every function that ships, as MODELS.tsv does.
func functions() []string {
	var all []string
	for _, dir := range []string{"cmd", "internal"} {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					all = append(all, filepath.ToSlash(path)+" "+fn.Name.Name)
				}
			}
			return nil
		})
	}
	return all
}
