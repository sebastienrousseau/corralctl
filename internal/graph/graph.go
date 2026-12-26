// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// Package graph builds the dependency graph between the repositories of a
// workspace from their package manifests.
package graph

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RepoInput represents a repository within the corral workspace to analyze.
type RepoInput struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Language  string `json:"language"`
	RemoteURL string `json:"remote_url"`
}

// Node represents a repository vertex in the workspace dependency graph.
type Node struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Language     string   `json:"language"`
	PackageName  string   `json:"package_name,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
}

// Edge represents a directed dependency link from one repository to another.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Graph represents the complete cross-repository dependency topology.
type Graph struct {
	Nodes            []Node              `json:"nodes"`
	Edges            []Edge              `json:"edges"`
	TopologicalOrder []string            `json:"topological_order,omitempty"`
	Cycles           [][]string          `json:"cycles,omitempty"`
	Dependents       map[string][]string `json:"dependents,omitempty"`
}

// BuildGraph inspects the package manifests across the provided repositories and
// constructs an inter-repository dependency graph with topological ordering.
func BuildGraph(repos []RepoInput) *Graph {
	idx := indexRepos(repos)
	edges, dependents, adjList := resolveEdges(idx)
	sortEdges(edges)

	for k := range dependents {
		sort.Strings(dependents[k])
	}

	order, cycles := computeTopologicalOrder(idx.nodes, adjList)

	return &Graph{
		Nodes:            idx.nodes,
		Edges:            edges,
		TopologicalOrder: order,
		Cycles:           cycles,
		Dependents:       dependents,
	}
}

// repoIndex holds the nodes read from each repository's manifest and the
// lookup tables used to resolve raw dependency strings to repository names.
type repoIndex struct {
	nodes      []Node
	pkgToRepo  map[string]string
	nameToRepo map[string]string
	rawDeps    map[string][]string
}

// indexRepos reads every repository's manifest and builds its node and the
// package, name and remote lookups.
func indexRepos(repos []RepoInput) repoIndex {
	idx := repoIndex{
		nodes:      make([]Node, 0, len(repos)),
		pkgToRepo:  make(map[string]string),
		nameToRepo: make(map[string]string),
		rawDeps:    make(map[string][]string),
	}
	for _, r := range repos {
		pkgName, deps := extractManifestInfo(r.Path, r.Language)
		idx.nodes = append(idx.nodes, Node{
			Name:         r.Name,
			Path:         r.Path,
			Language:     r.Language,
			PackageName:  pkgName,
			Dependencies: []string{},
		})
		idx.nameToRepo[strings.ToLower(r.Name)] = r.Name
		if pkgName != "" {
			idx.pkgToRepo[strings.ToLower(pkgName)] = r.Name
		}
		if canon := remoteKey(r.RemoteURL); canon != "" {
			idx.pkgToRepo[canon] = r.Name
		}
		idx.rawDeps[r.Name] = deps
	}
	return idx
}

// remoteKey is canonicalURL of a non-empty remote, and empty otherwise.
func remoteKey(remote string) string {
	if remote == "" {
		return ""
	}
	return canonicalURL(remote)
}

// edgeBuilder accumulates the deduplicated edges of the graph together with
// the reverse (dependents) and forward (adjacency) indexes.
type edgeBuilder struct {
	edges      []Edge
	seen       map[string]bool
	dependents map[string][]string
	adjList    map[string][]string // from -> to (dependencies)
}

// add records from -> to once and reports whether it was new.
func (eb *edgeBuilder) add(from, to string) bool {
	key := from + "->" + to
	isNew := !eb.seen[key]
	if isNew {
		eb.seen[key] = true
		eb.edges = append(eb.edges, Edge{From: from, To: to})
		eb.dependents[to] = append(eb.dependents[to], from)
		eb.adjList[from] = append(eb.adjList[from], to)
	}
	return isNew
}

// resolveEdges resolves every node's raw dependencies to repositories, fills
// in each node's sorted Dependencies and returns the edges and indexes.
func resolveEdges(idx repoIndex) ([]Edge, map[string][]string, map[string][]string) {
	eb := edgeBuilder{
		edges:      make([]Edge, 0),
		seen:       make(map[string]bool),
		dependents: make(map[string][]string),
		adjList:    make(map[string][]string),
	}
	for i := range idx.nodes {
		repoName := idx.nodes[i].Name
		resolved := make([]string, 0)
		for _, dep := range idx.rawDeps[repoName] {
			target := resolveDep(dep, idx.pkgToRepo, idx.nameToRepo)
			if target != "" && target != repoName && eb.add(repoName, target) {
				resolved = append(resolved, target)
			}
		}
		sort.Strings(resolved)
		idx.nodes[i].Dependencies = resolved
	}
	return eb.edges, eb.dependents, eb.adjList
}

// sortEdges orders edges by From, then To.
func sortEdges(edges []Edge) {
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From == edges[j].From {
			return edges[i].To < edges[j].To
		}
		return edges[i].From < edges[j].From
	})
}

// resolveDep maps a raw dependency string to a known corral repository name.
func resolveDep(dep string, pkgToRepo, nameToRepo map[string]string) string {
	lower := strings.ToLower(dep)
	if target, ok := pkgToRepo[lower]; ok {
		return target
	}
	if target, ok := nameToRepo[lower]; ok {
		return target
	}
	base := filepath.Base(lower)
	if target, ok := nameToRepo[base]; ok {
		return target
	}
	return ""
}

// canonicalURL extracts a normalized host/path key from a Git remote URL.
func canonicalURL(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimPrefix(u, "git@")
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimPrefix(u, "ssh://")
	u = strings.Replace(u, ":", "/", 1)
	u = strings.TrimSuffix(u, ".git")
	return strings.ToLower(u)
}

// computeTopologicalOrder performs topological sorting and cycle detection.
func computeTopologicalOrder(nodes []Node, adjList map[string][]string) ([]string, [][]string) {
	inDegree, depMap := degreeIndex(nodes, adjList)
	order := kahnOrder(nodes, inDegree, depMap)
	var cycles [][]string
	if len(order) < len(nodes) {
		cycles = remainingCycle(nodes, inDegree)
	}
	return order, cycles
}

// degreeIndex returns each node's dependency count and, for each dependency,
// the nodes that depend on it.
func degreeIndex(nodes []Node, adjList map[string][]string) (map[string]int, map[string][]string) {
	inDegree := make(map[string]int)
	depMap := make(map[string][]string) // to -> list of from (who depends on it)
	for _, n := range nodes {
		inDegree[n.Name] = len(adjList[n.Name])
		for _, dep := range adjList[n.Name] {
			depMap[dep] = append(depMap[dep], n.Name)
		}
	}
	return inDegree, depMap
}

// kahnOrder runs Kahn's algorithm, always taking the alphabetically first
// ready node, and decrements inDegree in place as nodes are emitted.
func kahnOrder(nodes []Node, inDegree map[string]int, depMap map[string][]string) []string {
	queue := make([]string, 0)
	for _, n := range nodes {
		if inDegree[n.Name] == 0 {
			queue = append(queue, n.Name)
		}
	}
	sort.Strings(queue)

	order := make([]string, 0, len(nodes))
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		order = append(order, curr)
		queue = releaseDependents(queue, depMap[curr], inDegree)
	}
	return order
}

// releaseDependents decrements each dependent's inDegree and enqueues, in
// sorted position, those that reach zero.
func releaseDependents(queue, dependents []string, inDegree map[string]int) []string {
	for _, dependent := range dependents {
		inDegree[dependent]--
		if inDegree[dependent] == 0 {
			queue = append(queue, dependent)
			sort.Strings(queue)
		}
	}
	return queue
}

// remainingCycle groups every node still holding unmet dependencies into a
// single sorted cycle, or returns nil when there are none.
func remainingCycle(nodes []Node, inDegree map[string]int) [][]string {
	remaining := make(map[string]bool)
	for _, n := range nodes {
		if inDegree[n.Name] > 0 {
			remaining[n.Name] = true
		}
	}
	cycleNodes := make([]string, 0, len(remaining))
	for name := range remaining {
		cycleNodes = append(cycleNodes, name)
	}
	sort.Strings(cycleNodes)
	var cycles [][]string
	if len(cycleNodes) > 0 {
		cycles = append(cycles, cycleNodes)
	}
	return cycles
}

// extractManifestInfo reads language-specific package manifests from a repository path.
func extractManifestInfo(root, lang string) (string, []string) {
	lowerLang := strings.ToLower(lang)

	switch {
	case lowerLang == "go" || fileExists(filepath.Join(root, "go.mod")):
		return parseGoMod(filepath.Join(root, "go.mod"))
	case lowerLang == "rust" || fileExists(filepath.Join(root, "Cargo.toml")):
		return parseCargoTOML(filepath.Join(root, "Cargo.toml"))
	case lowerLang == "javascript" || lowerLang == "typescript" || fileExists(filepath.Join(root, "package.json")):
		return parsePackageJSON(filepath.Join(root, "package.json"))
	case lowerLang == "python" || fileExists(filepath.Join(root, "pyproject.toml")):
		return parsePyprojectTOML(filepath.Join(root, "pyproject.toml"))
	default:
		return "", nil
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// scanLines feeds every whitespace-trimmed line of the file at path to visit.
// A file that cannot be opened yields no lines.
func scanLines(path string, visit func(line string)) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		visit(strings.TrimSpace(scanner.Text()))
	}
}

// firstField returns the first whitespace-separated field of s, if any.
func firstField(s string) (string, bool) {
	var first string
	fields := strings.Fields(s)
	if len(fields) > 0 {
		first = fields[0]
	}
	return first, len(fields) > 0
}

// goModParser accumulates the module path and requirements of a go.mod.
type goModParser struct {
	moduleName string
	deps       []string
	inRequire  bool
}

// line consumes one trimmed go.mod line.
func (p *goModParser) line(line string) {
	switch {
	case strings.HasPrefix(line, "module "):
		p.moduleName = strings.TrimSpace(strings.TrimPrefix(line, "module"))
	case line == "require (":
		p.inRequire = true
	case p.inRequire && line == ")":
		p.inRequire = false
	case p.inRequire:
		if dep, ok := firstField(line); ok && !strings.HasPrefix(dep, "//") {
			p.deps = append(p.deps, dep)
		}
	case strings.HasPrefix(line, "require "):
		if dep, ok := firstField(strings.TrimPrefix(line, "require")); ok {
			p.deps = append(p.deps, dep)
		}
	}
}

// parseGoMod parses a go.mod file extracting the module path and required dependencies.
func parseGoMod(path string) (string, []string) {
	var p goModParser
	scanLines(path, p.line)
	return p.moduleName, p.deps
}

// parsePackageJSON parses a Node package.json manifest.
func parsePackageJSON(path string) (string, []string) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", nil
	}
	var manifest struct {
		Name            string            `json:"name"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", nil
	}
	var deps []string
	for dep := range manifest.Dependencies {
		deps = append(deps, dep)
	}
	for dep := range manifest.DevDependencies {
		deps = append(deps, dep)
	}
	return manifest.Name, deps
}

// scanTOML feeds every meaningful line of a TOML file to visit along with the
// most recent [section] header. Blank lines, comments and headers themselves
// are not visited.
func scanTOML(path string, visit func(section, line string)) {
	section := ""
	scanLines(path, func(line string) {
		if strings.HasPrefix(line, "#") || line == "" {
			return
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			return
		}
		visit(section, line)
	})
}

// tomlKey returns the trimmed key of a key = value line, if it has one.
func tomlKey(line string) (string, bool) {
	key, _, ok := strings.Cut(line, "=")
	return strings.TrimSpace(key), ok
}

// tomlString returns the value of a key = value line with surrounding
// whitespace and quotes removed, if it has one.
func tomlString(line string) (string, bool) {
	_, value, ok := strings.Cut(line, "=")
	return strings.Trim(strings.TrimSpace(value), `"'`), ok
}

// tomlManifest accumulates a package name and dependency names from a TOML
// manifest. isName reports whether a section holds the package name, and
// isDep whether a section's keys are dependencies worth keeping.
type tomlManifest struct {
	name   string
	deps   []string
	isName func(section string) bool
	isDep  func(section, key string) bool
}

// line consumes one TOML line within section.
func (t *tomlManifest) line(section, line string) {
	if t.isName(section) && strings.HasPrefix(line, "name") {
		if v, ok := tomlString(line); ok {
			t.name = v
		}
		return
	}
	if key, ok := tomlKey(line); ok && t.isDep(section, key) {
		t.deps = append(t.deps, key)
	}
}

// parse scans the manifest at path and returns its name and dependencies.
func (t *tomlManifest) parse(path string) (string, []string) {
	scanTOML(path, t.line)
	return t.name, t.deps
}

// parseCargoTOML parses a Rust Cargo.toml manifest.
func parseCargoTOML(path string) (string, []string) {
	t := tomlManifest{
		isName: func(section string) bool { return section == "[package]" },
		isDep: func(section, _ string) bool {
			return strings.HasPrefix(section, "[dependencies") || strings.HasPrefix(section, "[dev-dependencies")
		},
	}
	return t.parse(path)
}

// parsePyprojectTOML parses a Python pyproject.toml manifest.
func parsePyprojectTOML(path string) (string, []string) {
	t := tomlManifest{
		isName: func(section string) bool { return section == "[project]" || section == "[tool.poetry]" },
		isDep: func(section, key string) bool {
			return section == "[tool.poetry.dependencies]" && key != "python"
		},
	}
	return t.parse(path)
}

// ToMermaid exports the complete workspace dependency graph in Mermaid flowchart syntax.
func (g *Graph) ToMermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	if len(g.Nodes) == 0 {
		return b.String()
	}

	edges := make([]Edge, len(g.Edges))
	copy(edges, g.Edges)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From == edges[j].From {
			return edges[i].To < edges[j].To
		}
		return edges[i].From < edges[j].From
	})

	edgeNodes := make(map[string]bool)
	for _, e := range edges {
		fmt.Fprintf(&b, "    %s[\"%s\"] --> %s[\"%s\"]\n", sanitizeID(e.From), e.From, sanitizeID(e.To), e.To)
		edgeNodes[e.From] = true
		edgeNodes[e.To] = true
	}

	for _, n := range g.Nodes {
		if !edgeNodes[n.Name] {
			fmt.Fprintf(&b, "    %s[\"%s\"]\n", sanitizeID(n.Name), n.Name)
		}
	}
	return b.String()
}

// ToDOT exports the complete workspace dependency graph in Graphviz DOT format.
func (g *Graph) ToDOT() string {
	var b strings.Builder
	b.WriteString("digraph G {\n")
	b.WriteString("    rankdir=LR;\n")
	b.WriteString("    node [shape=box];\n")
	if len(g.Nodes) == 0 {
		b.WriteString("}\n")
		return b.String()
	}

	edges := make([]Edge, len(g.Edges))
	copy(edges, g.Edges)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From == edges[j].From {
			return edges[i].To < edges[j].To
		}
		return edges[i].From < edges[j].From
	})

	edgeNodes := make(map[string]bool)
	for _, e := range edges {
		fmt.Fprintf(&b, "    \"%s\" -> \"%s\";\n", e.From, e.To)
		edgeNodes[e.From] = true
		edgeNodes[e.To] = true
	}

	for _, n := range g.Nodes {
		if !edgeNodes[n.Name] {
			fmt.Fprintf(&b, "    \"%s\";\n", n.Name)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// TargetToMermaid exports a focused repository and its direct dependencies and dependents in Mermaid flowchart syntax.
func (g *Graph) TargetToMermaid(target string, deps, dependents []string) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	tid := sanitizeID(target)
	fmt.Fprintf(&b, "    %s[\"%s\"]\n", tid, target)
	for _, dep := range deps {
		fmt.Fprintf(&b, "    %s --> %s[\"%s\"]\n", tid, sanitizeID(dep), dep)
	}
	for _, dep := range dependents {
		fmt.Fprintf(&b, "    %s[\"%s\"] --> %s\n", sanitizeID(dep), dep, tid)
	}
	fmt.Fprintf(&b, "    style %s fill:#e1f5fe,stroke:#0288d1,stroke-width:2px;\n", tid)
	return b.String()
}

// TargetToDOT exports a focused repository and its direct dependencies and dependents in Graphviz DOT format.
func (g *Graph) TargetToDOT(target string, deps, dependents []string) string {
	var b strings.Builder
	b.WriteString("digraph G {\n")
	b.WriteString("    rankdir=LR;\n")
	b.WriteString("    node [shape=box];\n")
	fmt.Fprintf(&b, "    \"%s\" [style=filled, fillcolor=\"#e1f5fe\"];\n", target)
	for _, dep := range deps {
		fmt.Fprintf(&b, "    \"%s\" -> \"%s\";\n", target, dep)
	}
	for _, dep := range dependents {
		fmt.Fprintf(&b, "    \"%s\" -> \"%s\";\n", dep, target)
	}
	b.WriteString("}\n")
	return b.String()
}

func sanitizeID(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
