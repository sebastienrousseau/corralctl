// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"path/filepath"
	"strings"
)

func init() {
	register(cExtractor{})
	register(cppExtractor{})
}

// cExtractor reads declarations out of C source and header files.
type cExtractor struct{}

func (cExtractor) Language() string     { return "c" }
func (cExtractor) Extensions() []string { return []string{".c", ".h"} }
func (c cExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractCPP(path, src, c.Language())
}

// cppExtractor reads declarations out of C++ source and header files.
type cppExtractor struct{}

func (cppExtractor) Language() string     { return "cpp" }
func (cppExtractor) Extensions() []string { return []string{".cpp", ".hpp", ".cc", ".cxx", ".hh"} }
func (c cppExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractCPP(path, src, c.Language())
}

var cppStyle = commentStyle{
	lineComment: "//",
	blockOpen:   "/*",
	blockClose:  "*/",
	quotes:      `"'`,
}

// cppIsTest reports whether path belongs to a test suite by naming convention.
func cppIsTest(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test") ||
		strings.Contains(base, "_test.") || strings.Contains(base, "_unittest.") ||
		strings.Contains(base, "test.") {
		return true
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		if seg == "test" || seg == "tests" || seg == "testing" {
			return true
		}
	}
	return false
}

// cppReservedWord lists C/C++ keywords that take parentheses but are not functions.
func cppReservedWord(name string) bool {
	switch name {
	case "if", "for", "while", "switch", "catch", "return", "sizeof",
		"decltype", "alignas", "alignof", "static_assert", "static_cast",
		"dynamic_cast", "reinterpret_cast", "const_cast", "typeid",
		"requires", "case":
		return true
	}
	return false
}

// extractCPP scans C and C++ source code for declarations.
func extractCPP(path string, src []byte, lang string) ([]Symbol, error) {
	s := &cppScan{
		path:         path,
		lang:         lang,
		isTest:       cppIsTest(path),
		classes:      map[int]string{},
		accessPublic: map[int]bool{},
	}
	for n, raw := range codeLines(src, cppStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// cppScan is extractCPP's state from one line to the next.
type cppScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// classes names the class whose body opens at each brace depth, so a
	// declaration inside it is a method.
	classes map[int]string
	// accessPublic records the access a class body grants at each depth:
	// a class starts private, a struct public, and public:/private:
	// change it.
	accessPublic map[int]bool
	depth        int
	// funcDepth is non-zero inside a function body, which holds no
	// declarations worth reporting.
	funcDepth int
	// pendingKeyword is "class" or "struct" when the keyword ended its line
	// and the name follows on the next.
	pendingKeyword string
}

// cppModifiers are the specifiers skipped before a declaration.
var cppModifiers = []string{"extern", "static", "inline", "virtual", "explicit", "friend", "constexpr", "consteval", "volatile", "const"}

func (s *cppScan) add(name string, kind Kind, receiver string, line int, exported bool) {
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
func (s *cppScan) line(raw string, lineNo int) {
	indent := indentOf(raw)
	if indent < 0 {
		return
	}
	if s.funcDepth > 0 {
		s.depth += braceDelta(raw)
		if s.depth < s.funcDepth {
			s.funcDepth = 0
		}
		return
	}
	switch {
	case raw[indent] == '#':
		s.directive(raw, indent, lineNo)
	case s.access(raw[indent:]):
	default:
		i, exported := s.modifiers(raw, indent)
		s.declaration(raw, indent, i, lineNo, exported)
	}
	s.depth += braceDelta(raw)
}

// directive records a #define: a function-like macro as a function, any
// other as a constant.
func (s *cppScan) directive(raw string, i, lineNo int) {
	i = skipSpace(raw, i+1)
	end, ok := keywordAt(raw, i, "define")
	if !ok {
		return
	}
	name, after := takeIdent(raw, skipSpace(raw, end))
	if name == "" {
		return
	}
	kind := KindConst
	if after < len(raw) && raw[after] == '(' {
		kind = KindFunc
	}
	s.add(name, kind, "", lineNo, !strings.HasPrefix(name, "_"))
}

// access records an access specifier and reports whether rest was one.
func (s *cppScan) access(rest string) bool {
	switch strings.TrimSpace(rest) {
	case "public:":
		s.accessPublic[s.depth] = true
	case "private:", "protected:":
		s.accessPublic[s.depth] = false
	default:
		return false
	}
	return true
}

// modifiers skips leading specifiers and returns where the declaration
// starts and whether it is visible: a class member follows its access,
// and a file-scope static is not exported.
func (s *cppScan) modifiers(raw string, i int) (int, bool) {
	exported := true
	if isPub, ok := s.accessPublic[s.depth]; ok {
		exported = isPub
	}
	for advanced := true; advanced; {
		advanced = false
		for _, mod := range cppModifiers {
			if end, ok := keywordAt(raw, i, mod); ok {
				i = skipSpace(raw, end)
				advanced = true
				if mod == "static" && s.depth == 0 {
					exported = false
				}
			}
		}
	}
	return i, exported
}

// declaration classifies the line from i: a name left pending by the
// previous line, a type, an alias, a namespace, or a function.
func (s *cppScan) declaration(raw string, indent, i, lineNo int, exported bool) {
	switch {
	case s.pendingKeyword != "":
		s.pendingType(raw, i, lineNo, exported)
	case matchKeyword(raw, &i, "class"), matchKeyword(raw, &i, "struct"),
		matchKeyword(raw, &i, "union"), matchKeyword(raw, &i, "enum"):
		s.typeDecl(raw, indent, i, lineNo, exported)
	case matchKeyword(raw, &i, "using"):
		s.alias(raw, i, lineNo, exported)
	case matchKeyword(raw, &i, "namespace"):
		// A namespace declares nothing a caller looks up by name.
	default:
		s.function(raw, i, lineNo, exported)
	}
}

// pendingType names the type whose keyword ended the previous line.
func (s *cppScan) pendingType(raw string, i, lineNo int, exported bool) {
	keyword := s.pendingKeyword
	s.pendingKeyword = ""
	name, after := takeIdent(raw, i)
	if name == "" || strings.HasPrefix(strings.TrimSpace(raw[after:]), ";") {
		return
	}
	s.openType(name, lineNo, exported, keyword == "class")
}

// typeDecl records a class, struct, union or enum (including enum class),
// skipping a forward declaration, which ends with ';' before any body.
func (s *cppScan) typeDecl(raw string, indent, i, lineNo int, exported bool) {
	i = skipSpace(raw, i)
	if matchKeyword(raw, &i, "class") || matchKeyword(raw, &i, "struct") {
		i = skipSpace(raw, i)
	}
	isClass := strings.Contains(raw[indent:], "class")
	name, after := takeIdent(raw, i)
	if name == "" {
		s.pendingKeyword = "struct"
		if isClass {
			s.pendingKeyword = "class"
		}
		return
	}
	if strings.HasPrefix(strings.TrimSpace(raw[after:]), ";") {
		return
	}
	s.openType(name, lineNo, exported, isClass)
}

// openType records a type and the body it opens one level down.
func (s *cppScan) openType(name string, lineNo int, exported, isClass bool) {
	s.add(name, KindType, "", lineNo, exported && !strings.HasPrefix(name, "_"))
	s.classes[s.depth+1] = name
	s.accessPublic[s.depth+1] = !isClass
}

// alias records `using Name = ...`, not a using-directive.
func (s *cppScan) alias(raw string, i, lineNo int, exported bool) {
	name, after := takeIdent(raw, skipSpace(raw, i))
	if name != "" && strings.HasPrefix(strings.TrimSpace(raw[after:]), "=") {
		s.add(name, KindType, "", lineNo, exported && !strings.HasPrefix(name, "_"))
	}
}

// function records a function or method declaration and, when its body
// opens on this line, skips that body.
func (s *cppScan) function(raw string, i, lineNo int, exported bool) {
	name, receiver, ok := cppFunctionOrMethod(raw[i:], s.classes[s.depth])
	if !ok {
		return
	}
	kind := KindFunc
	if receiver != "" {
		kind = KindMethod
	}
	s.add(name, kind, receiver, lineNo, exported && !strings.HasPrefix(name, "_"))
	if strings.Contains(raw, "{") {
		s.funcDepth = s.depth + 1
	}
}

// cppFunctionOrMethod inspects a line to extract a function or method signature.
func cppFunctionOrMethod(line, currentClass string) (name, receiver string, ok bool) {
	// Look for a parameter list opening '('
	parenIdx := strings.IndexByte(line, '(')
	if parenIdx <= 0 {
		return "", "", false
	}

	beforeParen := strings.TrimSpace(line[:parenIdx])
	if cppAssignsBeforeParen(line, beforeParen, parenIdx) {
		return "", "", false
	}

	lastToken := cppCalleeToken(beforeParen)
	if lastToken == "" || cppReservedWord(lastToken) {
		return "", "", false
	}

	// Check for qualified name: Receiver::Name
	if parts := strings.Split(lastToken, "::"); len(parts) == 2 {
		return parts[1], parts[0], true
	}

	// In-class method, or a global or namespace function when there is no
	// enclosing class.
	return lastToken, currentClass, true
}

// cppAssignsBeforeParen reports an '=' ahead of the parameter list, which
// makes the line an initialisation rather than a declaration — unless it is
// an operator overload (e.g. operator= or operator==).
func cppAssignsBeforeParen(line, beforeParen string, parenIdx int) bool {
	if strings.Contains(beforeParen, "operator") {
		return false
	}
	eqIdx := strings.IndexByte(line, '=')
	return eqIdx >= 0 && eqIdx < parenIdx
}

// cppCalleeToken is the name immediately before the parameter list, with
// any pointer or reference sigils stripped, or "" when nothing is left.
func cppCalleeToken(beforeParen string) string {
	tokens := strings.Fields(beforeParen)
	lastToken := strings.TrimLeft(tokens[len(tokens)-1], "*&")
	if lastToken == "" {
		return ""
	}
	// Check if this was an operator overload, e.g. "operator ==" or "operator=="
	if len(tokens) >= 2 && tokens[len(tokens)-2] == "operator" {
		lastToken = "operator" + lastToken
	}
	return lastToken
}
