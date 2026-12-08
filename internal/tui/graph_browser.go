// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/graph"
)

var listWorktreesOp = git.ListWorktrees

// GraphBrowserModel manages the interactive dependency graph viewer state.
type GraphBrowserModel struct {
	graph         *graph.Graph
	cursor        int
	quitting      bool
	showWorktrees bool
}

// NewGraphBrowserModel creates a new model for browsing a dependency graph.
func NewGraphBrowserModel(g *graph.Graph) GraphBrowserModel {
	return GraphBrowserModel{
		graph: g,
	}
}

// Init initializes the Bubble Tea application (no-op).
func (m GraphBrowserModel) Init() tea.Cmd {
	return nil
}

// Update handles interactive keyboard input for navigating the dependency graph.
func (m GraphBrowserModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			m.quitting = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.graph != nil && m.cursor < len(m.graph.Nodes)-1 {
				m.cursor++
			}
		case "w":
			m.showWorktrees = !m.showWorktrees
		}
	}
	return m, nil
}

// View renders the terminal view for the interactive dependency graph explorer.
func (m GraphBrowserModel) View() string {
	if m.quitting {
		return ""
	}
	if m.graph == nil || len(m.graph.Nodes) == 0 {
		return "No repositories in graph.\nPress q to exit.\n"
	}

	var b strings.Builder
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0288D1"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
	boxStyle := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).BorderForeground(lipgloss.Color("#0288D1"))

	b.WriteString(titleStyle.Render("corralctl graph explorer") + "  " + dimStyle.Render("(navigate: ↑/↓/j/k, toggle worktrees: w, quit: q)") + "\n\n")

	leftBox := boxStyle.Render(m.renderNodeList(dimStyle))
	rightBox := boxStyle.Render(m.renderDetails(m.graph.Nodes[m.cursor]))

	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftBox, rightBox))
	b.WriteString("\n")
	return b.String()
}

// renderNodeList renders the left panel: every repository with its
// dependency count, the one under the cursor highlighted.
func (m GraphBrowserModel) renderNodeList(dimStyle lipgloss.Style) string {
	selectedStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF8A7A"))
	var left strings.Builder
	for i, n := range m.graph.Nodes {
		line := fmt.Sprintf("%-20s [%d deps]", n.Name, len(n.Dependencies))
		if i == m.cursor {
			left.WriteString(selectedStyle.Render("> "+line) + "\n")
		} else {
			left.WriteString(dimStyle.Render("  ") + line + "\n")
		}
	}
	return left.String()
}

// renderDetails renders the right panel for curr: its identity, then either
// its linked worktrees or its dependencies and dependents.
func (m GraphBrowserModel) renderDetails(curr graph.Node) string {
	var right strings.Builder
	fmt.Fprintf(&right, "Repository:   %s\n", curr.Name)
	fmt.Fprintf(&right, "Path:         %s\n", curr.Path)
	if curr.Language != "" {
		fmt.Fprintf(&right, "Language:     %s\n", curr.Language)
	}
	if curr.PackageName != "" {
		fmt.Fprintf(&right, "Package:      %s\n", curr.PackageName)
	}

	if m.showWorktrees {
		right.WriteString("\nLinked Worktrees:\n")
		writeWorktrees(&right, curr.Path)
	} else {
		right.WriteString("\nDependencies:\n")
		writeBulletList(&right, curr.Dependencies)
		right.WriteString("\nDependents:\n")
		writeBulletList(&right, m.graph.Dependents[curr.Name])
	}
	return right.String()
}

// writeBulletList writes each item as "  - item", or "  none" when empty.
func writeBulletList(w *strings.Builder, items []string) {
	if len(items) == 0 {
		w.WriteString("  none\n")
		return
	}
	for _, item := range items {
		fmt.Fprintf(w, "  - %s\n", item)
	}
}

// writeWorktrees lists the worktrees linked to the repository at path, or
// "  none" when there are none or they cannot be listed.
func writeWorktrees(w *strings.Builder, path string) {
	wts, err := listWorktreesOp(context.Background(), path)
	if err != nil || len(wts) == 0 {
		w.WriteString("  none\n")
		return
	}
	for _, wt := range wts {
		fmt.Fprintf(w, "  - %s [%s]\n", worktreeLabel(wt), wt.Path)
	}
}

// worktreeLabel is the worktree's branch, or (bare) / (detached) when it has
// none.
func worktreeLabel(wt git.WorktreeInfo) string {
	switch {
	case wt.Branch != "":
		return wt.Branch
	case wt.Bare:
		return "(bare)"
	default:
		return "(detached)"
	}
}

var runGraphProgram = func(m tea.Model) error {
	p := tea.NewProgram(m)
	_, err := p.Run()
	return err
}

// RunGraphBrowser launches the interactive dependency graph explorer.
func RunGraphBrowser(g *graph.Graph) error {
	m := NewGraphBrowserModel(g)
	return runGraphProgram(m)
}
