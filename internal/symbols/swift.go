// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"path/filepath"
	"strings"
)

func init() {
	register(swiftExtractor{})
}

// swiftExtractor reads declarations out of Swift (.swift) source files.
type swiftExtractor struct{}

func (swiftExtractor) Language() string     { return "swift" }
func (swiftExtractor) Extensions() []string { return []string{".swift"} }
func (s swiftExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractSwift(path, src, s.Language())
}

var swiftStyle = commentStyle{
	lineComment:  "//",
	blockOpen:    "/*",
	blockClose:   "*/",
	nestedBlocks: true,
	quotes:       `"`,
	tripleQuotes: true,
}

// swiftIsTest reports whether path belongs to a test suite by naming convention.
func swiftIsTest(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(base, "test.swift") || strings.HasSuffix(base, "tests.swift") ||
		strings.HasSuffix(base, "_test.swift") || strings.HasPrefix(base, "test") {
		return true
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		if seg == "test" || seg == "tests" || seg == "testing" {
			return true
		}
	}
	return false
}

// extractSwift scans Swift source code for declarations.
func extractSwift(path string, src []byte, lang string) ([]Symbol, error) {
	s := &swiftScan{path: path, lang: lang, isTest: swiftIsTest(path), containers: map[int]string{}}
	for n, raw := range codeLines(src, swiftStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// swiftScan is extractSwift's state from one line to the next.
type swiftScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// containers names the type or extension whose body opens at each
	// brace depth.
	containers map[int]string
	depth      int
}

func (s *swiftScan) add(name string, kind Kind, receiver string, line int, exported bool) {
	s.out = append(s.out, Symbol{
		Name:     name,
		Kind:     kind,
		File:     s.path,
		Line:     line,
		Receiver: receiver,
		Exported: exported,
		Language: s.lang,
		Test:     s.isTest,
	})
}

// line folds one source line into the scan. Attributes (@objc, @main),
// compiler directives and lines inside function bodies declare nothing.
func (s *swiftScan) line(raw string, lineNo int) {
	indent := indentOf(raw)
	if indent >= 0 && raw[indent] != '@' && raw[indent] != '#' && s.atDeclarationLevel() {
		i, exported := swiftModifiers(raw, indent)
		s.declare(raw, i, lineNo, exported)
	}
	s.depth = closeContainers(s.containers, s.depth, braceDelta(raw))
}

// atDeclarationLevel reports whether the current depth is the file's top
// level or directly inside a type or extension body. A let or var inside
// a function, closure or accessor body is local, not a member.
func (s *swiftScan) atDeclarationLevel() bool {
	return s.depth == 0 || s.containers[s.depth] != ""
}

// swiftAccessMods set visibility; swiftOtherMods are skipped.
var (
	swiftAccessMods = []string{"public", "open", "private", "fileprivate"}
	swiftOtherMods  = []string{
		"internal", "final", "static", "class",
		"mutating", "nonmutating", "override", "indirect",
		"lazy", "weak", "unowned", "async", "throws", "rethrows",
		"required", "convenience", "dynamic", "optional",
	}
)

// swiftModifiers skips modifiers from i, one per step, until none
// matches, and reports whether the declaration is visible.
func swiftModifiers(raw string, i int) (int, bool) {
	exported := true
	for {
		prev := i
		i, exported = swiftModifier(raw, i, exported)
		if i == prev {
			return i, exported
		}
	}
}

// swiftModifier skips the first modifier that matches at i, if any.
func swiftModifier(raw string, i int, exported bool) (int, bool) {
	for _, mod := range swiftAccessMods {
		if end, ok := keywordAt(raw, i, mod); ok {
			return skipSpace(raw, end), mod == "public" || mod == "open"
		}
	}
	for _, mod := range swiftOtherMods {
		if end, ok := keywordAt(raw, i, mod); ok && (mod != "class" || swiftClassIsModifier(raw, end)) {
			return skipSpace(raw, end), exported
		}
	}
	return i, exported
}

// swiftClassIsModifier reports whether `class` ending at end modifies a
// member (`class func`, `class var`) rather than declaring a class.
func swiftClassIsModifier(raw string, end int) bool {
	rest := skipSpace(raw, end)
	_, isFunc := keywordAt(raw, rest, "func")
	_, isVar := keywordAt(raw, rest, "var")
	_, isLet := keywordAt(raw, rest, "let")
	return isFunc || isVar || isLet
}

// declare records what the keyword at i declares.
func (s *swiftScan) declare(raw string, i, lineNo int, exported bool) {
	switch {
	case matchKeyword(raw, &i, "struct"), matchKeyword(raw, &i, "class"),
		matchKeyword(raw, &i, "actor"), matchKeyword(raw, &i, "enum"):
		s.openType(raw, i, KindType, lineNo, exported)
	case matchKeyword(raw, &i, "protocol"):
		s.openType(raw, i, KindInterface, lineNo, exported)
	case matchKeyword(raw, &i, "extension"):
		// An extension declares nothing new, but its members belong to
		// the type it extends.
		if name := swiftNameAfter(raw, i); name != "" {
			s.containers[s.depth+1] = name
		}
	case matchKeyword(raw, &i, "func"):
		s.member(raw, i, KindFunc, lineNo, exported)
	case matchKeyword(raw, &i, "let"):
		s.member(raw, i, KindConst, lineNo, exported)
	case matchKeyword(raw, &i, "var"):
		s.member(raw, i, KindVar, lineNo, exported)
	}
}

// openType records a type and the body it opens.
func (s *swiftScan) openType(raw string, i int, kind Kind, lineNo int, exported bool) {
	if name := swiftNameAfter(raw, i); name != "" {
		s.add(name, kind, s.containers[s.depth], lineNo, exported)
		s.containers[s.depth+1] = name
	}
}

// member records a func, let or var; a func inside a type is a method.
func (s *swiftScan) member(raw string, i int, kind Kind, lineNo int, exported bool) {
	name := swiftNameAfter(raw, i)
	if name == "" {
		return
	}
	parent := s.containers[s.depth]
	if kind == KindFunc && parent != "" {
		kind = KindMethod
	}
	s.add(name, kind, parent, lineNo, exported)
}

// swiftNameAfter is the identifier after the space following a keyword.
func swiftNameAfter(raw string, i int) string {
	name, _ := takeIdent(raw, skipSpace(raw, i))
	return name
}
