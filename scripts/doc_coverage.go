//go:build ignore

// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// skippedDirs are not part of the documented API surface.
var skippedDirs = map[string]bool{
	"vendor": true, "examples": true, ".git": true, "scratch": true, ".github": true, "scripts": true,
}

// docCounter tallies exported declarations and the ones lacking a doc
// comment.
type docCounter struct {
	fset         *token.FileSet
	total        int
	documented   int
	undocumented []string
}

func main() {
	c := &docCounter{fset: token.NewFileSet()}
	if err := filepath.Walk(".", c.visit); err != nil {
		fmt.Printf("Error walking path: %v\n", err)
		os.Exit(1)
	}
	if !c.report() {
		os.Exit(1)
	}
}

// visit parses every non-test Go file outside skippedDirs.
func (c *docCounter) visit(path string, info os.FileInfo, err error) error {
	switch {
	case err != nil:
		return err
	case info.IsDir() && skippedDirs[info.Name()]:
		return filepath.SkipDir
	case info.IsDir(), !strings.HasSuffix(path, ".go"), strings.HasSuffix(path, "_test.go"):
		return nil
	}
	node, err := parser.ParseFile(c.fset, path, nil, parser.ParseComments)
	if err != nil {
		return err
	}
	ast.Inspect(node, c.inspect)
	return nil
}

// inspect counts the exported declarations n introduces.
func (c *docCounter) inspect(n ast.Node) bool {
	switch decl := n.(type) {
	case *ast.GenDecl:
		if decl.Tok != token.IMPORT {
			c.genDecl(decl)
		}
	case *ast.FuncDecl:
		c.funcDecl(decl)
	}
	return true
}

// count records one exported declaration.
func (c *docCounter) count(hasDoc bool, pos token.Pos, what string) {
	c.total++
	if hasDoc {
		c.documented++
		return
	}
	c.undocumented = append(c.undocumented, fmt.Sprintf("%s: %s", c.fset.Position(pos), what))
}

// genDecl counts exported types, constants and variables. A doc comment
// on the group documents every spec in it.
func (c *docCounter) genDecl(decl *ast.GenDecl) {
	for _, spec := range decl.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if ast.IsExported(s.Name.Name) {
				c.count(s.Doc != nil || decl.Doc != nil, s.Pos(), "type "+s.Name.Name)
			}
		case *ast.ValueSpec:
			for _, name := range s.Names {
				if ast.IsExported(name.Name) {
					c.count(s.Doc != nil || decl.Doc != nil, name.Pos(), "value "+name.Name)
				}
			}
		}
	}
}

// funcDecl counts an exported function, or an exported method of an
// exported type: a method on an unexported type is not reachable API.
func (c *docCounter) funcDecl(decl *ast.FuncDecl) {
	if !ast.IsExported(decl.Name.Name) {
		return
	}
	if recv := receiverName(decl); recv != "" && !ast.IsExported(recv) {
		return
	}
	c.count(decl.Doc != nil, decl.Name.Pos(), "func/method "+decl.Name.Name)
}

// receiverName names a method's receiver type, T or *T, or returns "".
func receiverName(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return ""
	}
	switch t := decl.Recv.List[0].Type.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		if ident, ok := t.X.(*ast.Ident); ok {
			return ident.Name
		}
	}
	return ""
}

// report prints the coverage and every undocumented symbol, and reports
// whether coverage is complete.
func (c *docCounter) report() bool {
	coverage := 0.0
	if c.total > 0 {
		coverage = float64(c.documented) / float64(c.total) * 100
	}
	fmt.Printf("Documentation Coverage: %d/%d (%.2f%%)\n", c.documented, c.total, coverage)
	if len(c.undocumented) > 0 {
		fmt.Println("\nUndocumented exported symbols:")
		for _, sym := range c.undocumented {
			fmt.Println(" -", sym)
		}
	}
	if coverage < 100.0 {
		fmt.Println("\nError: Documentation coverage is below 100%. Please document all exported symbols.")
		return false
	}
	return true
}
