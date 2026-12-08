// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import "strings"

func init() { register(rustExtractor{}) }

// rustExtractor reads declarations out of Rust source.
//
// Rust is the friendliest of the scanned languages: every declaration
// begins with an unambiguous keyword, and the one piece of structure that
// matters — which type a method belongs to — is written explicitly at the
// top of the `impl` block rather than inferred. Tracking brace depth is
// enough to know when that block ends.
type rustExtractor struct{}

// rustStyle is Rust's comment and string syntax. Block comments nest,
// which is unusual and worth honouring: `/* /* */ */` is one comment, and
// treating the inner close as the outer one would un-blank real code.
var rustStyle = commentStyle{
	lineComment:  "//",
	blockOpen:    "/*",
	blockClose:   "*/",
	nestedBlocks: true,
	quotes:       `"`,
}

// Language implements Extractor.
func (rustExtractor) Language() string { return "rust" }

// Extensions implements Extractor.
func (rustExtractor) Extensions() []string { return []string{".rs"} }

// Extract implements Extractor.
func (r rustExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	s := &rustScan{
		path:            path,
		lang:            r.Language(),
		isTest:          rustIsTest(path),
		impls:           map[int]string{},
		testModuleDepth: -1,
	}
	for n, raw := range codeLines(src, rustStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// rustScan is Extract's state from one line to the next.
type rustScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// impls maps the brace depth of an impl body to the type it is for, so
	// a fn inside it is reported as a method on that type.
	impls map[int]string
	depth int
	// testModuleDepth is the brace depth of a `#[cfg(test)] mod tests`
	// body, which is where Rust puts its unit tests — inside the file they
	// test, so the filename cannot reveal them. -1 when not in one.
	testModuleDepth int
	// pendingTest carries the attribute across the lines between it and
	// the `mod` it applies to, since `#[cfg(test)]` sits on its own line.
	pendingTest bool
	// attributeBracketDepth is non-zero while an attribute spans lines;
	// inCfg says that attribute is a cfg(...).
	attributeBracketDepth int
	inCfg                 bool
}

// add records one declaration. inTest is per line rather than per file:
// a #[cfg(test)] mod inside an ordinary source file makes everything in
// it test code, and Rust puts its unit tests exactly there.
func (s *rustScan) add(name string, kind Kind, receiver string, line int, exported, inTest bool) {
	if name == "" || name == "_" {
		return
	}
	s.out = append(s.out, Symbol{
		Name:     name,
		Kind:     kind,
		File:     s.path,
		Line:     line,
		Receiver: receiver,
		Exported: exported,
		Language: s.lang,
		Test:     inTest,
	})
}

// line folds one source line into the scan.
func (s *rustScan) line(raw string, lineNo int) {
	indent := indentOf(raw)
	switch {
	case indent < 0:
		s.depth += braceDelta(raw)
	case s.attributeBracketDepth > 0:
		s.continueAttribute(raw)
	case raw[indent] == '#':
		s.attribute(raw, indent)
	default:
		s.item(raw, indent, lineNo)
	}
}

// continueAttribute reads one more line of an attribute that spans lines.
func (s *rustScan) continueAttribute(raw string) {
	if strings.Contains(raw, "cfg(test)") || (s.inCfg && strings.Contains(raw, "test")) {
		s.pendingTest = true
	}
	s.attributeBracketDepth = updateDepth(s.attributeBracketDepth, bracketDelta(raw))
	if s.attributeBracketDepth == 0 {
		s.inCfg = false
	}
	s.depth += braceDelta(raw)
}

// attribute reads a line starting an attribute. An attribute declares
// nothing; the item is on a following line. #[cfg(test)] is the exception
// worth noticing, because what follows it is test code.
func (s *rustScan) attribute(raw string, i int) {
	if strings.Contains(raw, "cfg(test)") {
		s.pendingTest = true
	}
	if bd := bracketDelta(raw[i:]); bd > 0 {
		s.attributeBracketDepth = bd
		s.inCfg = strings.Contains(raw, "cfg(")
	}
	s.depth += braceDelta(raw)
}

// item reads a line that may declare something, then tracks the scopes it
// opens and closes.
func (s *rustScan) item(raw string, indent, lineNo int) {
	inTest := s.isTest || s.testModuleDepth >= 0
	i, exported := rustVisibility(raw, indent)
	s.declare(raw, rustSkipModifiers(raw, i), lineNo, exported, inTest)
	// A `mod` body is a scope like any other, but not one that owns
	// methods: clearing the entry stops the enclosing impl from claiming
	// functions declared inside it.
	if _, ok := keywordAt(raw, indent, "mod"); ok {
		delete(s.impls, s.depth+1)
	}
	s.closeScopes(braceDelta(raw))
}

// rustVisibility skips a `pub` and reports whether there was one.
// pub(crate), pub(super) and pub(in path) are narrower than public, but
// they are still the declared surface rather than a private detail.
func rustVisibility(raw string, i int) (int, bool) {
	end, ok := keywordAt(raw, i, "pub")
	if !ok {
		return i, false
	}
	i = skipSpace(raw, end)
	if i < len(raw) && raw[i] == '(' {
		if j := strings.IndexByte(raw[i:], ')'); j >= 0 {
			i = skipSpace(raw, i+j+1)
		}
	}
	return i, true
}

// rustModifiers are the qualifiers skipped before an item keyword.
var rustModifiers = []string{"default", "const", "async", "unsafe", "extern"}

// rustSkipModifiers skips qualifiers, in order. `const fn` is a function;
// a bare `const NAME` is a constant, left for declare. The ABI string in
// `extern "C" fn` needs no handling: the blanking pass has already
// replaced it with spaces, and skipSpace walks over what is left.
func rustSkipModifiers(raw string, i int) int {
	for _, mod := range rustModifiers {
		if mod == "const" && !rustConstIsFnModifier(raw, i) {
			continue
		}
		if end, ok := keywordAt(raw, i, mod); ok {
			i = skipSpace(raw, end)
		}
	}
	return i
}

// declare records the item whose keyword starts at i, if any.
func (s *rustScan) declare(raw string, i, lineNo int, exported, inTest bool) {
	add := func(name string, kind Kind, receiver string) {
		s.add(name, kind, receiver, lineNo, exported, inTest)
	}
	switch {
	case matchKeyword(raw, &i, "impl"):
		// `impl Trait for Type` and `impl Type` both belong to Type.
		s.impls[s.depth+1] = rustImplTarget(raw, i)
	case matchKeyword(raw, &i, "fn"):
		kind, receiver := s.fnOwner()
		add(rustNameAfter(raw, i), kind, receiver)
	case matchKeyword(raw, &i, "trait"):
		// A trait's methods belong to the trait. `Fetch.fetch` is how
		// somebody refers to one, so it is how they should find it.
		name := rustNameAfter(raw, i)
		add(name, KindInterface, "")
		s.impls[s.depth+1] = name
	case matchKeyword(raw, &i, "struct"), matchKeyword(raw, &i, "enum"), matchKeyword(raw, &i, "union"):
		add(rustNameAfter(raw, i), KindType, "")
	case matchKeyword(raw, &i, "type"):
		// An associated type inside an impl or trait belongs to it: bare,
		// every `type Output = ...` in a crate collides into one name.
		add(rustNameAfter(raw, i), KindType, s.impls[s.depth])
	case matchKeyword(raw, &i, "const"), matchKeyword(raw, &i, "static"):
		add(rustConstName(raw, i), KindConst, "")
	case matchKeyword(raw, &i, "macro_rules"):
		// A macro is invoked like a function and looked for like one.
		add(rustMacroName(raw, i), KindFunc, "")
	}
}

// fnOwner is the kind and receiver of a fn at the current depth.
func (s *rustScan) fnOwner() (Kind, string) {
	if target := s.impls[s.depth]; target != "" {
		return KindMethod, target
	}
	return KindFunc, ""
}

// rustNameAfter is the identifier after the space following a keyword.
func rustNameAfter(raw string, i int) string {
	name, _ := takeIdent(raw, skipSpace(raw, i))
	return name
}

// rustConstName names a const or static, past `static mut`.
func rustConstName(raw string, i int) string {
	i = skipSpace(raw, i)
	if end, ok := keywordAt(raw, i, "mut"); ok {
		i = skipSpace(raw, end)
	}
	name, _ := takeIdent(raw, i)
	return name
}

// rustMacroName names a `macro_rules! name`.
func rustMacroName(raw string, i int) string {
	i = skipSpace(raw, i)
	if i < len(raw) && raw[i] == '!' {
		i = skipSpace(raw, i+1)
	}
	name, _ := takeIdent(raw, i)
	return name
}

// closeScopes applies the braces a line opened or closed: it starts a
// pending test module, and drops every impl and test scope now closed.
func (s *rustScan) closeScopes(opened int) {
	if s.pendingTest && opened > 0 {
		s.testModuleDepth = s.depth + 1
		s.pendingTest = false
	}
	s.depth += opened
	for d := range s.impls {
		if d > s.depth {
			delete(s.impls, d)
		}
	}
	if s.testModuleDepth >= 0 && s.depth < s.testModuleDepth {
		s.testModuleDepth = -1
	}
}

// rustConstIsFnModifier reports whether a `const` at i modifies a function
// rather than declaring a constant.
func rustConstIsFnModifier(line string, i int) bool {
	end, ok := keywordAt(line, i, "const")
	if !ok {
		return false
	}
	rest := strings.TrimLeft(line[end:], " \t")
	_, isFn := keywordAt(rest, 0, "fn")
	return isFn
}

// rustImplTarget extracts the type an impl block is for.
//
// `impl<T> Trait<T> for Type<T>` yields "Type": the target is what follows
// `for` when there is one, and the first path segment otherwise. Generic
// arguments and module paths are stripped, because a lookup is by the name
// people type.
func rustImplTarget(line string, i int) string {
	// Skip generic parameters on the impl itself: impl<T, U>.
	i = skipSpace(line, i)
	if i < len(line) && line[i] == '<' {
		i = rustSkipGenerics(line, i)
	}
	rest := line[min(i, len(line)):]
	// Everything up to the body, or the where clause.
	rest, _, _ = strings.Cut(rest, "{")
	rest, _, _ = strings.Cut(rest, " where")
	if _, after, found := strings.Cut(rest, " for "); found {
		rest = after
	}
	return rustBareTypeName(rest)
}

// rustSkipGenerics returns the offset just past the balanced <...> group
// that opens at line[i], or len(line) when it never closes.
func rustSkipGenerics(line string, i int) int {
	depth := 0
	for ; i < len(line); i++ {
		if line[i] == '<' {
			depth++
		} else if line[i] == '>' {
			depth--
			if depth == 0 {
				i++
				break
			}
		}
	}
	return i
}

// rustBareTypeName reduces a type expression to its last path segment
// without generic arguments or references.
func rustBareTypeName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "&*")
	s = strings.TrimSpace(s)
	if end, ok := keywordAt(s, 0, "mut"); ok {
		s = strings.TrimSpace(s[end:])
	}
	if j := strings.IndexByte(s, '<'); j >= 0 {
		s = s[:j]
	}
	if j := strings.LastIndex(s, "::"); j >= 0 {
		s = s[j+2:]
	}
	name, _ := takeIdent(strings.TrimSpace(s), 0)
	return name
}

// rustIsTest reports whether path is a test file. Rust's integration tests
// live in a top-level tests/ directory; unit tests live inline and are
// found by the cfg(test) tracking in Extract.
func rustIsTest(path string) bool {
	for _, seg := range strings.Split(path, "/") {
		if seg == "tests" || seg == "benches" {
			return true
		}
	}
	return false
}
