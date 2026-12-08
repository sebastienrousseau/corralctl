// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/graph"
	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
	"github.com/sebastienrousseau/corralctl/internal/tui"
	"github.com/spf13/cobra"
)

var (
	graphRepo        string
	graphJSON        bool
	graphMermaid     bool
	graphDOT         bool
	graphInteractive bool
	graphOutput      string
	graphScan        = corralmcp.Scan
	graphRunBrowser  = tui.RunGraphBrowser
)

// RepoGraphDetail represents single-repository dependency inspection details.
type RepoGraphDetail struct {
	TargetRepo   string   `json:"target_repo"`
	Path         string   `json:"path"`
	Language     string   `json:"language"`
	PackageName  string   `json:"package_name,omitempty"`
	Dependencies []string `json:"dependencies"`
	Dependents   []string `json:"dependents"`
}

// WorkspaceGraphReport represents full workspace dependency topology.
type WorkspaceGraphReport struct {
	Nodes            []graph.Node        `json:"nodes"`
	Edges            []graph.Edge        `json:"edges"`
	TopologicalOrder []string            `json:"topological_order,omitempty"`
	Cycles           [][]string          `json:"cycles,omitempty"`
	Dependents       map[string][]string `json:"dependents,omitempty"`
}

var graphCmd = &cobra.Command{
	Use:   "graph [base_dir]",
	Short: "Analyze inter-repository package dependencies across the workspace",
	Long:  "Analyze inter-repository package dependencies across Go modules, Rust crates, Node packages, and Python projects in the workspace corral.",
	Args:  cobra.MaximumNArgs(1),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if graphOutput != "" && graphOutput != "text" && graphOutput != "json" && graphOutput != "mermaid" && graphOutput != "dot" {
			return errors.New("--output must be text, json, mermaid, or dot")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		root := resolvedBaseDir(args)
		idx, err := graphScan(root)
		if err != nil {
			return err
		}

		repos := make([]graph.RepoInput, 0, len(idx.Repos))
		for _, r := range idx.Repos {
			repos = append(repos, graph.RepoInput{
				Name:      r.Name,
				Path:      r.Path,
				Language:  r.Language,
				RemoteURL: r.RemoteURL,
			})
		}

		g := graph.BuildGraph(repos)
		if graphInteractive {
			return graphRunBrowser(g)
		}
		format := "text"
		switch {
		case graphJSON || graphOutput == "json":
			format = "json"
		case graphMermaid || graphOutput == "mermaid":
			format = "mermaid"
		case graphDOT || graphOutput == "dot":
			format = "dot"
		}
		return runGraphWith(idx, graphRepo, format, g)
	},
}

func runGraphWith(idx *corralmcp.Index, repoFilter string, format string, g *graph.Graph) error {
	if repoFilter != "" {
		return runRepoGraph(idx, repoFilter, format, g)
	}
	return runWorkspaceGraph(format, g)
}

// runRepoGraph reports one repository's direct dependencies and dependents
// in format.
func runRepoGraph(idx *corralmcp.Index, repoFilter string, format string, g *graph.Graph) error {
	match, err := idx.Find(repoFilter)
	if err != nil {
		return fmt.Errorf("repository %q: %w", repoFilter, err)
	}
	repoName := match.Name
	node := findGraphNode(g, repoName)
	if node == nil {
		return fmt.Errorf("repository %q not found in graph", repoName)
	}

	deps := nonNilStrings(node.Dependencies)
	dependents := nonNilStrings(g.Dependents[repoName])

	switch format {
	case "mermaid":
		fmt.Print(g.TargetToMermaid(repoName, deps, dependents))
		return nil
	case "dot":
		fmt.Print(g.TargetToDOT(repoName, deps, dependents))
		return nil
	case "json":
		res := RepoGraphDetail{
			TargetRepo:   repoName,
			Path:         node.Path,
			Language:     node.Language,
			PackageName:  node.PackageName,
			Dependencies: deps,
			Dependents:   dependents,
		}
		return writeJSON(os.Stdout, res)
	}

	printRepoGraphText(repoName, node, deps, dependents)
	return nil
}

// findGraphNode returns the node named name, or nil.
func findGraphNode(g *graph.Graph, name string) *graph.Node {
	for i := range g.Nodes {
		if g.Nodes[i].Name == name {
			return &g.Nodes[i]
		}
	}
	return nil
}

// nonNilStrings returns s, or an empty slice when s is nil, so JSON renders
// an empty list rather than null.
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// printRepoGraphText prints the text report for a single repository.
func printRepoGraphText(repoName string, node *graph.Node, deps, dependents []string) {
	fmt.Printf("Repository:   %s\n", repoName)
	fmt.Printf("Path:         %s\n", node.Path)
	if node.Language != "" {
		fmt.Printf("Language:     %s\n", node.Language)
	}
	if node.PackageName != "" {
		fmt.Printf("Package:      %s\n", node.PackageName)
	}
	printGraphNameList("Dependencies (%d):\n", "Dependencies: none", deps)
	printGraphNameList("Dependents (%d):\n", "Dependents:   none", dependents)
}

// printGraphNameList prints a counted, bulleted list of names under header,
// or the none line when the list is empty.
func printGraphNameList(header, none string, names []string) {
	if len(names) == 0 {
		fmt.Println(none)
		return
	}
	fmt.Printf(header, len(names))
	for _, name := range names {
		fmt.Printf("  - %s\n", name)
	}
}

// runWorkspaceGraph reports the whole workspace graph in format.
func runWorkspaceGraph(format string, g *graph.Graph) error {
	switch format {
	case "mermaid":
		fmt.Print(g.ToMermaid())
		return nil
	case "dot":
		fmt.Print(g.ToDOT())
		return nil
	case "json":
		res := WorkspaceGraphReport{
			Nodes:            g.Nodes,
			Edges:            g.Edges,
			TopologicalOrder: g.TopologicalOrder,
			Cycles:           g.Cycles,
			Dependents:       g.Dependents,
		}
		return writeJSON(os.Stdout, res)
	}

	if len(g.Nodes) == 0 {
		fmt.Println("No repositories found in workspace.")
		return nil
	}
	printWorkspaceGraphText(g)
	return nil
}

// printWorkspaceGraphText prints every node's dependencies, then the build
// order and any cycles when present.
func printWorkspaceGraphText(g *graph.Graph) {
	fmt.Printf("Repositories (%d):\n", len(g.Nodes))
	for _, node := range g.Nodes {
		if len(node.Dependencies) > 0 {
			fmt.Printf("  %-24s -> [%s]\n", node.Name, strings.Join(node.Dependencies, ", "))
		} else {
			fmt.Printf("  %-24s (no dependencies)\n", node.Name)
		}
	}

	if len(g.TopologicalOrder) > 0 {
		fmt.Printf("\nTopological Build Order (%d):\n", len(g.TopologicalOrder))
		for i, name := range g.TopologicalOrder {
			fmt.Printf("  %2d. %s\n", i+1, name)
		}
	}

	if len(g.Cycles) > 0 {
		fmt.Printf("\nCycles Detected (%d):\n", len(g.Cycles))
		for i, cycle := range g.Cycles {
			fmt.Printf("  Cycle %d: %s\n", i+1, strings.Join(cycle, " -> "))
		}
	}
}

func init() {
	graphCmd.Flags().StringVar(&graphRepo, "repo", "", "filter graph to a specific repository and its direct dependencies")
	graphCmd.Flags().BoolVarP(&graphInteractive, "interactive", "i", false, "explore dependency graph in an interactive terminal UI")
	graphCmd.Flags().BoolVar(&graphJSON, "json", false, "output graph as JSON")
	graphCmd.Flags().BoolVar(&graphMermaid, "mermaid", false, "output graph as a Mermaid flowchart")
	graphCmd.Flags().BoolVar(&graphDOT, "dot", false, "output graph as Graphviz DOT")
	graphCmd.Flags().StringVar(&graphOutput, "output", "", "output format: text, json, mermaid, or dot")
	rootCmd.AddCommand(graphCmd)
}
