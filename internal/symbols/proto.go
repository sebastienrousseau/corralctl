// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package symbols

import (
	"path/filepath"
	"strings"
)

func init() {
	register(protoExtractor{})
}

// protoExtractor reads declarations out of Protocol Buffer (.proto) source files.
type protoExtractor struct{}

func (protoExtractor) Language() string     { return "protobuf" }
func (protoExtractor) Extensions() []string { return []string{".proto"} }
func (p protoExtractor) Extract(path string, src []byte) ([]Symbol, error) {
	return extractProto(path, src, p.Language())
}

var protoStyle = commentStyle{
	lineComment: "//",
	blockOpen:   "/*",
	blockClose:  "*/",
	quotes:      `"'`,
}

// protoIsTest reports whether path belongs to a test suite by naming convention.
func protoIsTest(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.proto") ||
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

// extractProto scans Protocol Buffer (.proto) source code for declarations.
func extractProto(path string, src []byte, lang string) ([]Symbol, error) {
	s := &protoScan{
		path:     path,
		lang:     lang,
		isTest:   protoIsTest(path),
		services: map[int]string{},
		messages: map[int]string{},
	}
	for n, raw := range codeLines(src, protoStyle) {
		s.line(raw, n+1)
	}
	return s.out, nil
}

// protoScan is extractProto's state from one line to the next.
type protoScan struct {
	path, lang string
	isTest     bool
	out        []Symbol
	// services and messages name the declaration whose body opens at each
	// brace depth, so an rpc or a nested type finds its receiver.
	services map[int]string
	messages map[int]string
	depth    int
}

// protoKeywords are the declaration keywords, in the order they are tried.
var protoKeywords = []string{"message", "enum", "service", "rpc"}

// add records one declaration.
func (s *protoScan) add(name string, kind Kind, receiver string, line int) {
	s.out = append(s.out, Symbol{
		Name:     name,
		Kind:     kind,
		File:     s.path,
		Line:     line,
		Receiver: receiver,
		Exported: true,
		Language: s.lang,
		Test:     s.isTest,
	})
}

// line processes one line of code, then moves the brace depth past it.
func (s *protoScan) line(raw string, lineNo int) {
	if indent := indentOf(raw); indent >= 0 {
		s.decl(raw, indent, lineNo)
	}
	s.depth += braceDelta(raw)
}

// decl records the declaration a line opens with, if any.
func (s *protoScan) decl(raw string, indent, lineNo int) {
	for _, kw := range protoKeywords {
		i := indent
		if !matchKeyword(raw, &i, kw) {
			continue
		}
		if name, _ := takeIdent(raw, skipSpace(raw, i)); name != "" {
			s.named(kw, name, lineNo)
		}
		return
	}
}

// named records a declaration introduced by keyword kw.
func (s *protoScan) named(kw, name string, lineNo int) {
	switch kw {
	case "message":
		s.add(name, KindType, s.messages[s.depth], lineNo)
		s.messages[s.depth+1] = name
	case "enum":
		s.add(name, KindType, s.messages[s.depth], lineNo)
	case "service":
		s.add(name, KindInterface, "", lineNo)
		s.services[s.depth+1] = name
	default: // rpc
		s.add(name, KindMethod, s.services[s.depth], lineNo)
	}
}
