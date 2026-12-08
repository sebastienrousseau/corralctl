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
	if strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "tests.java") ||
		strings.HasSuffix(base, "testcase.java") || strings.HasPrefix(base, "test") ||
		strings.HasSuffix(base, "test.kt") || strings.HasSuffix(base, "tests.kt") ||
		strings.HasSuffix(base, "_test.kt") || strings.HasSuffix(base, "it.java") {
		return true
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		if seg == "test" || seg == "tests" || seg == "testing" || seg == "androidtest" {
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
	lines := codeLines(src, jvmStyle)
	isTest := jvmIsTest(path)

	var out []Symbol

	add := func(name string, kind Kind, receiver string, line int, exported bool) {
		out = append(out, Symbol{
			Name:     name,
			Kind:     kind,
			File:     path,
			Line:     line,
			Receiver: receiver,
			Exported: exported,
			Language: lang,
			Test:     isTest,
		})
	}

	containers := map[int]string{}
	depth := 0

	for n, raw := range lines {
		indent := indentOf(raw)
		if indent < 0 {
			depth += braceDelta(raw)
			continue
		}
		lineNo := n + 1
		i := indent

		// Skip annotations
		if raw[i] == '@' {
			depth += braceDelta(raw)
			continue
		}

		exported := true

		// Parse Kotlin modifiers
		for {
			prev := i
			if end, ok := keywordAt(raw, i, "private"); ok {
				exported = false
				i = skipSpace(raw, end)
			} else if end, ok := keywordAt(raw, i, "internal"); ok {
				exported = false
				i = skipSpace(raw, end)
			} else {
				for _, mod := range []string{
					"public", "protected", "open", "final", "abstract",
					"override", "data", "sealed", "inline", "suspend",
					"infix", "operator", "tailrec", "const", "lateinit",
					"companion", "inner", "enum", "value",
				} {
					if end, ok := keywordAt(raw, i, mod); ok {
						i = skipSpace(raw, end)
						break
					}
				}
			}
			if i == prev {
				break
			}
		}

		switch {
		case matchKeyword(raw, &i, "class"):
			i = skipSpace(raw, i)
			name, _ := takeIdent(raw, i)
			if name != "" {
				add(name, KindType, containers[depth], lineNo, exported)
				containers[depth+1] = name
			}

		case matchKeyword(raw, &i, "interface"):
			i = skipSpace(raw, i)
			name, _ := takeIdent(raw, i)
			if name != "" {
				add(name, KindInterface, containers[depth], lineNo, exported)
				containers[depth+1] = name
			}

		case matchKeyword(raw, &i, "object"):
			i = skipSpace(raw, i)
			name, _ := takeIdent(raw, i)
			if name == "" {
				name = "Companion"
			}
			add(name, KindType, containers[depth], lineNo, exported)
			containers[depth+1] = name

		case matchKeyword(raw, &i, "fun"):
			i = skipSpace(raw, i)
			// Handle generic type params if any e.g. fun <T> foo()
			if i < len(raw) && raw[i] == '<' {
				if endAngle := strings.IndexByte(raw[i:], '>'); endAngle >= 0 {
					i = skipSpace(raw, i+endAngle+1)
				}
			}
			name, _ := takeIdent(raw, i)
			if name != "" {
				kind := KindFunc
				parent := containers[depth]
				if parent != "" {
					kind = KindMethod
				}
				add(name, kind, parent, lineNo, exported)
			}

		case matchKeyword(raw, &i, "val"):
			i = skipSpace(raw, i)
			name, _ := takeIdent(raw, i)
			if name != "" {
				add(name, KindConst, containers[depth], lineNo, exported)
			}

		case matchKeyword(raw, &i, "var"):
			i = skipSpace(raw, i)
			name, _ := takeIdent(raw, i)
			if name != "" {
				add(name, KindVar, containers[depth], lineNo, exported)
			}
		}

		depth += braceDelta(raw)
	}

	return out, nil
}
