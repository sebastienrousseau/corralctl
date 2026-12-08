// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"path/filepath"
	"strings"
)

func init() {
	register(javaExtractor{})
	register(kotlinExtractor{})
}

// javaExtractor reads declarations out of Java (.java) source files.
type javaExtractor struct{}

func (javaExtractor) Language() string     { return "java" }
func (javaExtractor) Extensions() []string { return []string{".java"} }
func (j javaExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractJava(path, src, j.Language())
}

// kotlinExtractor reads declarations out of Kotlin (.kt, .kts) source files.
type kotlinExtractor struct{}

func (kotlinExtractor) Language() string     { return "kotlin" }
func (kotlinExtractor) Extensions() []string { return []string{".kt", ".kts"} }
func (k kotlinExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractKotlin(path, src, k.Language())
}

var jvmStyle = commentStyle{
	lineComment:  "//",
	blockOpen:    "/*",
	blockClose:   "*/",
	quotes:       `"'`,
	tripleQuotes: true,
}

// jvmIsTest reports whether path belongs to a test suite by naming convention.
func jvmIsTest(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasPrefix(base, "test") || hasAnySuffix(base, jvmTestSuffixes) {
		return true
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		switch seg {
		case "test", "tests", "testing", "androidtest":
			return true
		}
	}
	return false
}

// jvmTestSuffixes are the lower-cased file name endings of a JVM test.
var jvmTestSuffixes = []string{
	"test.java", "tests.java", "testcase.java", "it.java",
	"test.kt", "tests.kt", "_test.kt",
}

// hasAnySuffix reports whether s ends with any of suffixes.
func hasAnySuffix(s string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

// javaReservedWord lists Java control flow and language keywords taking parentheses.
func javaReservedWord(name string) bool {
	switch name {
	case "if", "for", "while", "switch", "catch", "synchronized",
		"return", "throw", "new", "super", "this", "assert":
		return true
	}
	return false
}

// extractJava scans Java source code for type, method, and constant declarations.
func extractJava(path string, src []byte, lang string) ([]Symbol, error) {
	s := &javaScan{path: path, lang: lang, isTest: jvmIsTest(path), classes: map[int]string{}}
	for n, raw := range codeLines(src, jvmStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// javaScan is extractJava's state from one line to the next.
type javaScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// classes names the type whose body opens at each brace depth.
	classes map[int]string
	depth   int
}

func (s *javaScan) add(name string, kind Kind, receiver string, line int, exported bool) {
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

// line folds one source line into the scan.
func (s *javaScan) line(raw string, lineNo int) {
	indent := indentOf(raw)
	switch {
	case indent < 0:
	case raw[indent] == '@':
		s.annotation(raw, indent, lineNo)
	default:
		s.declare(raw, javaModifiers(raw, indent), lineNo)
	}
	s.closeScopes(braceDelta(raw))
}

// closeScopes applies a line's braces and forgets every type body that
// closed, so a later method body at the same depth is not taken for one.
// Only a closing brace forgets: a header whose "{" is on the next line
// has recorded its body one deeper than the current depth.
func (s *javaScan) closeScopes(delta int) {
	s.depth += delta
	if delta >= 0 {
		return
	}
	for d := range s.classes {
		if d > s.depth {
			delete(s.classes, d)
		}
	}
}

// annotation skips an annotation, recording an @interface declaration.
func (s *javaScan) annotation(raw string, i, lineNo int) {
	if !strings.HasPrefix(raw[i:], "@interface") {
		return
	}
	name, _ := takeIdent(raw, skipSpace(raw, i+len("@interface")))
	if name != "" {
		s.add(name, KindInterface, s.classes[s.depth], lineNo, true)
		s.classes[s.depth+1] = name
	}
}

// javaMods is what a declaration's leading modifiers say, and where the
// declaration proper starts.
type javaMods struct {
	at                      int
	exported, static, final bool
}

// javaFlagMods are the modifiers that change what is recorded, checked in
// this order; javaOtherMods are skipped and nothing more.
var (
	javaFlagMods  = []string{"public", "protected", "private", "static", "final"}
	javaOtherMods = []string{"abstract", "default", "synchronized", "native", "transient", "volatile", "sealed", "non-sealed"}
)

// javaModifiers skips modifiers from i, one per step, until none matches.
func javaModifiers(raw string, i int) javaMods {
	m := javaMods{at: i}
	for {
		prev := m.at
		m.step(raw)
		if m.at == prev {
			return m
		}
	}
}

// step skips the first modifier that matches at m.at, if any.
func (m *javaMods) step(raw string) {
	for _, mod := range javaFlagMods {
		if end, ok := keywordAt(raw, m.at, mod); ok {
			m.apply(mod)
			m.at = skipSpace(raw, end)
			return
		}
	}
	for _, mod := range javaOtherMods {
		if end, ok := keywordAt(raw, m.at, mod); ok {
			m.at = skipSpace(raw, end)
			return
		}
	}
}

// apply records what a flag modifier means.
func (m *javaMods) apply(mod string) {
	switch mod {
	case "public", "protected":
		m.exported = true
	case "private":
		m.exported = false
	case "static":
		m.static = true
	case "final":
		m.final = true
	}
}

// declare records the type, constant or method the line declares.
func (s *javaScan) declare(raw string, m javaMods, lineNo int) {
	i := m.at
	switch {
	case matchKeyword(raw, &i, "class"), matchKeyword(raw, &i, "enum"), matchKeyword(raw, &i, "record"):
		s.openType(raw, i, KindType, lineNo, m.exported)
	case matchKeyword(raw, &i, "interface"):
		s.openType(raw, i, KindInterface, lineNo, m.exported)
	case m.static && m.final && strings.Contains(raw, "=") && !strings.Contains(raw, "("):
		// static final ... NAME = ...
		s.constant(raw, lineNo, m.exported)
	case strings.Contains(raw, "("):
		s.method(raw, lineNo, m.exported)
	}
}

// openType records a type named after i and the body it opens.
func (s *javaScan) openType(raw string, i int, kind Kind, lineNo int, exported bool) {
	name, _ := takeIdent(raw, skipSpace(raw, i))
	if name != "" {
		s.add(name, kind, s.classes[s.depth], lineNo, exported)
		s.classes[s.depth+1] = name
	}
}

// constant records the name before the line's "=".
func (s *javaScan) constant(raw string, lineNo int, exported bool) {
	fields := strings.Fields(raw[:strings.IndexByte(raw, '=')])
	if len(fields) >= 2 && !javaReservedWord(fields[len(fields)-1]) {
		s.add(fields[len(fields)-1], KindConst, s.classes[s.depth], lineNo, exported)
	}
}

// method records the name before the line's first "(" as a method of
// the type whose body the line is directly in. A line elsewhere is a
// statement in a method or initializer body, where every "(" is a call;
// so is one with "{" or "=" before its "(".
func (s *javaScan) method(raw string, lineNo int, exported bool) {
	owner := s.classes[s.depth]
	beforeParen := raw[:strings.IndexByte(raw, '(')]
	if owner == "" || strings.ContainsAny(beforeParen, "{=") {
		return
	}
	fields := strings.Fields(beforeParen)
	if len(fields) == 0 || javaReservedWord(fields[len(fields)-1]) {
		return
	}
	s.add(fields[len(fields)-1], KindMethod, owner, lineNo, exported)
}

// extractKotlin scans Kotlin source code for type, function, and property declarations.
func extractKotlin(path string, src []byte, lang string) ([]Symbol, error) {
	s := &kotlinScan{path: path, lang: lang, isTest: jvmIsTest(path), containers: map[int]string{}}
	for n, raw := range codeLines(src, jvmStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// kotlinScan is extractKotlin's state from one line to the next.
type kotlinScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// containers names the class, interface or object whose body opens
	// at each brace depth.
	containers map[int]string
	depth      int
}

func (s *kotlinScan) add(name string, kind Kind, receiver string, line int, exported bool) {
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

// line folds one source line into the scan. Annotations declare nothing,
// and neither does a line inside a function, initializer or lambda body:
// only the file's top level and a type's own body hold declarations.
func (s *kotlinScan) line(raw string, lineNo int) {
	indent := indentOf(raw)
	if indent >= 0 && raw[indent] != '@' && s.atDeclarationLevel() {
		i, exported := kotlinModifiers(raw, indent)
		s.declare(raw, i, lineNo, exported)
	}
	s.depth = closeContainers(s.containers, s.depth, braceDelta(raw))
}

// atDeclarationLevel reports whether the current depth is the file's top
// level or directly inside a type body.
func (s *kotlinScan) atDeclarationLevel() bool {
	return s.depth == 0 || s.containers[s.depth] != ""
}

// closeContainers applies a line's braces to depth and forgets every
// container body that closed, so a later function body at the same depth
// is not taken for one. Only a closing brace forgets: a header whose "{"
// is on the next line has recorded its body one deeper than depth.
func closeContainers(containers map[int]string, depth, delta int) int {
	depth += delta
	if delta < 0 {
		for d := range containers {
			if d > depth {
				delete(containers, d)
			}
		}
	}
	return depth
}

// kotlinHiding modifiers hide a declaration; kotlinOtherMods are skipped.
var (
	kotlinHiding    = []string{"private", "internal"}
	kotlinOtherMods = []string{
		"public", "protected", "open", "final", "abstract",
		"override", "data", "sealed", "inline", "suspend",
		"infix", "operator", "tailrec", "const", "lateinit",
		"companion", "inner", "enum", "value",
	}
)

// kotlinModifiers skips modifiers from i, one per step, until none
// matches, and reports whether the declaration is visible.
func kotlinModifiers(raw string, i int) (int, bool) {
	exported := true
	for {
		next, hidden := kotlinModifier(raw, i)
		if next == i {
			return i, exported
		}
		i, exported = next, exported && !hidden
	}
}

// kotlinModifier skips the first modifier that matches at i, if any, and
// reports whether it hides the declaration.
func kotlinModifier(raw string, i int) (int, bool) {
	for _, mod := range kotlinHiding {
		if end, ok := keywordAt(raw, i, mod); ok {
			return skipSpace(raw, end), true
		}
	}
	for _, mod := range kotlinOtherMods {
		if end, ok := keywordAt(raw, i, mod); ok {
			return skipSpace(raw, end), false
		}
	}
	return i, false
}

// declare records what the keyword at i declares.
func (s *kotlinScan) declare(raw string, i, lineNo int, exported bool) {
	owner := s.containers[s.depth]
	switch {
	case matchKeyword(raw, &i, "class"):
		s.openContainer(kotlinNameAfter(raw, i), KindType, lineNo, exported)
	case matchKeyword(raw, &i, "interface"):
		s.openContainer(kotlinNameAfter(raw, i), KindInterface, lineNo, exported)
	case matchKeyword(raw, &i, "object"):
		// A companion object is unnamed; Kotlin calls it Companion.
		name := kotlinNameAfter(raw, i)
		if name == "" {
			name = "Companion"
		}
		s.openContainer(name, KindType, lineNo, exported)
	case matchKeyword(raw, &i, "fun"):
		s.function(raw, i, owner, lineNo, exported)
	case matchKeyword(raw, &i, "val"):
		s.property(kotlinNameAfter(raw, i), KindConst, owner, lineNo, exported)
	case matchKeyword(raw, &i, "var"):
		s.property(kotlinNameAfter(raw, i), KindVar, owner, lineNo, exported)
	}
}

// openContainer records a type and the body it opens.
func (s *kotlinScan) openContainer(name string, kind Kind, lineNo int, exported bool) {
	if name == "" {
		return
	}
	s.add(name, kind, s.containers[s.depth], lineNo, exported)
	s.containers[s.depth+1] = name
}

// property records a val or var.
func (s *kotlinScan) property(name string, kind Kind, owner string, lineNo int, exported bool) {
	if name != "" {
		s.add(name, kind, owner, lineNo, exported)
	}
}

// function records a fun. An extension (`fun String.shout()`) is named
// for itself and belongs to the type it extends; any other fun belongs
// to the type whose body it is in, or to none at the top level.
func (s *kotlinScan) function(raw string, i int, owner string, lineNo int, exported bool) {
	receiver, name := kotlinFunName(raw, skipTypeParams(raw, skipSpace(raw, i)))
	if receiver == "" {
		receiver = owner
	}
	if name == "" {
		return
	}
	kind := KindMethod
	if receiver == "" {
		kind = KindFunc
	}
	s.add(name, kind, receiver, lineNo, exported)
}

// skipTypeParams skips a `<T>` list at i, as in `fun <T> foo()`.
func skipTypeParams(raw string, i int) int {
	if i < len(raw) && raw[i] == '<' {
		if end := strings.IndexByte(raw[i:], '>'); end >= 0 {
			return skipSpace(raw, i+end+1)
		}
	}
	return i
}

// kotlinFunName splits what precedes a fun's "(" into the extended type,
// reduced to its bare name, and the function's own name. A fun without
// an extension receiver returns "" for the type.
func kotlinFunName(raw string, i int) (receiver, name string) {
	head := raw[i:]
	if paren := strings.IndexByte(head, '('); paren >= 0 {
		head = head[:paren]
	}
	dot := strings.LastIndexByte(head, '.')
	if dot < 0 {
		name, _ = takeIdent(raw, i)
		return "", name
	}
	receiver, _ = takeIdent(head, 0)
	name, _ = takeIdent(head, skipSpace(head, dot+1))
	return receiver, name
}

// kotlinNameAfter is the identifier after the space following a keyword.
func kotlinNameAfter(raw string, i int) string {
	name, _ := takeIdent(raw, skipSpace(raw, i))
	return name
}
