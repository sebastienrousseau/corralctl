// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package tui

import (
	"fmt"
	"os"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/version"
)

// slashCommands are the in-session commands the filter line accepts. Kept in
// one place so tab-completion and execution can never disagree about the set.
var slashCommands = []string{"/exit", "/quit", "/help", "/all", "/none", "/sort"}

// completeSlashCommand returns the unique command the partial filter
// prefixes, and whether one was found. A filter that is not a slash command,
// or is already complete, completes to nothing.
func completeSlashCommand(filter string) (string, bool) {
	if !strings.HasPrefix(filter, "/") {
		return "", false
	}
	for _, cmd := range slashCommands {
		if len(cmd) > len(filter) && strings.HasPrefix(cmd, filter) {
			return cmd, true
		}
	}
	return "", false
}

// tableRows is how many repository rows the custom table always occupies.
const tableRows = 12

func (m *SelectorModel) renderCustomTable() string {
	var sb strings.Builder

	headerCheck := "   "
	headerRepo := fmt.Sprintf("%-35s", "Repository")
	headerLang := fmt.Sprintf("%-15s", "Language")
	headerVis := fmt.Sprintf("%-10s", "Visibility")

	headerRow := fmt.Sprintf("%s  %s  %s  %s", headerCheck, headerRepo, headerLang, headerVis)
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252")).Render(headerRow) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render("─"+strings.Repeat("─", 69)) + "\n")

	cursor := m.table.Cursor()
	start, end := tableWindow(cursor, len(m.filteredRepos))
	for i := start; i < end; i++ {
		sb.WriteString(m.renderTableRow(m.filteredRepos[i], i == cursor))
	}

	visibleRows := end - start
	for i := visibleRows; i < tableRows; i++ {
		sb.WriteString("\n")
	}

	return sb.String()
}

// tableWindow returns the [start, end) range of rows to show so that the
// cursor stays on screen.
func tableWindow(cursor, total int) (int, int) {
	start := 0
	if cursor >= 10 {
		start = cursor - 9
	}
	return start, min(start+tableRows, total)
}

// truncateCell shortens s to width, ending it with "..." when it is cut.
func truncateCell(s string, width int) string {
	if len(s) > width {
		return s[:width-3] + "..."
	}
	return s
}

// renderTableRow renders one repository row, highlighted when it is under
// the cursor.
func (m *SelectorModel) renderTableRow(r github.Repo, atCursor bool) string {
	isSelected := m.selected[repoSelectionKey(r)]
	checkChar := "·"
	if isSelected {
		checkChar = "✔"
	}

	repoStr := fmt.Sprintf("%-35s", truncateCell(repoDisplayName(r), 35))
	langStr := fmt.Sprintf("%-15s", truncateCell(r.Language, 15))
	visStr := fmt.Sprintf("%-10s", truncateCell(strings.ToLower(r.Visibility), 10))

	if atCursor {
		rowContent := fmt.Sprintf("%s    %s  %s  %s", checkChar, repoStr, langStr, visStr)
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("255")).
			Background(lipgloss.Color("#F56B5E")).
			Bold(true).
			Render(rowContent) + "\n"
	}

	checkColor := lipgloss.Color("240")
	if isSelected {
		checkColor = lipgloss.Color("#F56B5E")
	}
	styledCheck := lipgloss.NewStyle().Foreground(checkColor).Render(checkChar)
	repoStr = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Render(repoStr)
	langStr = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(langStr)
	visStr = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(visStr)
	return fmt.Sprintf("%s    %s  %s  %s\n", styledCheck, repoStr, langStr, visStr)
}

// View renders the selector.
func (m *SelectorModel) View() string {
	out := selectorHeader()

	if m.loading {
		out += fmt.Sprintf("   %s Loading repositories...\n\n", m.spinner.View())
		out += lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render("   [esc] cancel") + "\n"
		return out
	}

	if m.loadingErr != nil {
		out += fmt.Sprintf("   %s\n\n", lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("Error: "+m.loadingErr.Error()))
		out += lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render("   [esc] exit") + "\n"
		return out
	}

	out += m.renderPrompt() + "\n"

	divider := lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render("  " + strings.Repeat("─", 58))
	out += divider + "\n\n"

	if m.cmdErr != "" {
		out += "  " + lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render(m.cmdErr) + "\n\n"
	}

	out += m.renderBody()
	out += renderShortcutBar() + "\n"
	out += "\n" + m.renderFooter()

	return out
}

// selectorHeader is the logo, or a plain title when CORRAL_SHOW_LOGO=0.
func selectorHeader() string {
	if os.Getenv("CORRAL_SHOW_LOGO") != "0" {
		return GetStyledLogo()
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205")).Render("Corral - Select Repositories") + "\n\n"
}

// renderPrompt renders the filter line: a command prompt with the completion
// suggested while a slash command is typed, and the search prompt otherwise.
func (m *SelectorModel) renderPrompt() string {
	if !strings.HasPrefix(m.filter, "/") {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Render(fmt.Sprintf("  Search repositories (%d found): %s_", len(m.filteredRepos), m.filter))
	}
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	cmdStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F56B5E"))
	suggStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	var suggestion string
	if completed, ok := completeSlashCommand(m.filter); ok {
		suggestion = completed[len(m.filter):]
	}
	return labelStyle.Render("  Command: ") + cmdStyle.Render(m.filter) + labelStyle.Render("_") + suggStyle.Render(suggestion)
}

// renderBody renders the help panel or the indented repository table.
func (m *SelectorModel) renderBody() string {
	if m.showHelp {
		return m.renderHelpPanel() + "\n"
	}
	indentedTable := ""
	for _, line := range strings.Split(m.renderCustomTable(), "\n") {
		indentedTable += "  " + line + "\n"
	}
	return indentedTable + "\n"
}

// renderShortcutBar renders the key hints under the table.
func renderShortcutBar() string {
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#F56B5E")).Bold(true)
	descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	sep := lipgloss.NewStyle().Foreground(lipgloss.Color("239")).Render("•")

	return fmt.Sprintf("  %s %s %s  %s %s %s  %s %s %s  %s %s %s  %s %s",
		keyStyle.Render("[space]"), descStyle.Render("toggle"), sep,
		keyStyle.Render("[ctrl+a]"), descStyle.Render("all"), sep,
		keyStyle.Render("[ctrl+n]"), descStyle.Render("none"), sep,
		keyStyle.Render("[/]"), descStyle.Render("command"), sep,
		keyStyle.Render("[enter]"), descStyle.Render("confirm"),
	)
}

func (m *SelectorModel) executeSlashCommand(cmdStr string) tea.Cmd {
	m.cmdErr = ""
	parts := strings.Fields(strings.TrimSpace(cmdStr))
	if len(parts) == 0 {
		return nil
	}
	cmd := parts[0]

	switch cmd {
	case "/exit", "/quit":
		m.quitting = true
		m.confirmed = false
		return tea.Quit

	case "/help":
		m.showHelp = true

	case "/all":
		m.markFiltered(true)

	case "/none":
		m.markFiltered(false)

	case "/sort":
		m.sortCommand(parts)

	default:
		m.cmdErr = fmt.Sprintf("Unknown command: %s. Type /help for help.", cmd)
	}
	return nil
}

// markFiltered sets the selection of every repository passing the filter.
func (m *SelectorModel) markFiltered(selected bool) {
	for _, r := range m.filteredRepos {
		m.selected[repoSelectionKey(r)] = selected
	}
	m.updateTableRows()
}

// sortCommand runs "/sort <field>", where parts[1] is the field.
func (m *SelectorModel) sortCommand(parts []string) {
	if len(parts) < 2 {
		m.cmdErr = "Usage: /sort <name|language|visibility|language_name>"
		return
	}
	m.sortBy(strings.ToLower(parts[1]), parts[1])
	m.updateTableRows()
}

// sortBy reorders the filtered repositories by field (already lowercased),
// or sets cmdErr naming raw when field is neither a column, a visibility nor
// a language present in the listing.
func (m *SelectorModel) sortBy(field, raw string) {
	switch field {
	case "name":
		m.sortByKey(func(r github.Repo) string { return r.Name })
	case "language", "lang":
		m.sortByKey(func(r github.Repo) string { return r.Language })
	case "visibility", "vis":
		m.sortByKey(func(r github.Repo) string { return r.Visibility })
	case "public":
		m.sortMatchingFirst(func(r github.Repo) bool { return r.Visibility == "Public" })
	case "private":
		m.sortMatchingFirst(func(r github.Repo) bool { return r.Visibility == "Private" })
	default:
		if !m.hasLanguage(field) {
			m.cmdErr = fmt.Sprintf("Unknown sort field, visibility or language: %s (choose name, language, visibility, public, private, or a language like python)", raw)
			return
		}
		m.sortMatchingFirst(func(r github.Repo) bool { return strings.ToLower(r.Language) == field })
	}
}

// hasLanguage reports whether any repository's lowercased language is lang.
func (m *SelectorModel) hasLanguage(lang string) bool {
	for _, r := range m.repos {
		if strings.ToLower(r.Language) == lang {
			return true
		}
	}
	return false
}

// sortByKey sorts the filtered repositories by the case-folded key.
func (m *SelectorModel) sortByKey(key func(github.Repo) string) {
	sort.Slice(m.filteredRepos, func(i, j int) bool {
		return strings.ToLower(key(m.filteredRepos[i])) < strings.ToLower(key(m.filteredRepos[j]))
	})
}

// sortMatchingFirst sorts the filtered repositories that match ahead of
// those that do not, each group by case-folded name.
func (m *SelectorModel) sortMatchingFirst(match func(github.Repo) bool) {
	sort.Slice(m.filteredRepos, func(i, j int) bool {
		iMatch := match(m.filteredRepos[i])
		jMatch := match(m.filteredRepos[j])
		if iMatch != jMatch {
			return iMatch
		}
		return strings.ToLower(m.filteredRepos[i].Name) < strings.ToLower(m.filteredRepos[j].Name)
	})
}

func (m *SelectorModel) renderHelpPanel() string {
	var sb strings.Builder
	sb.WriteString("\n")
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F56B5E")).Render("   In-Session Commands") + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render("   "+strings.Repeat("─", 58)) + "\n\n")

	commands := [][]string{
		{"/sort <field>", "Sort list by name, language (lang), or visibility (vis)"},
		{"/all", "Select all filtered repositories"},
		{"/none", "Deselect all filtered repositories"},
		{"/exit, /quit", "Exit the CLI immediately"},
		{"/help", "Show this command help menu"},
	}

	for _, c := range commands {
		cmdStr := fmt.Sprintf("   %-16s", c[0])
		descStr := c[1]
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F56B5E")).Render(cmdStr))
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(descStr) + "\n")
	}

	sb.WriteString("\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("   Press [?] or [esc] to return to the repository list.") + "\n")

	for i := len(commands) + 5; i < 15; i++ {
		sb.WriteString("\n")
	}
	return sb.String()
}

func (m *SelectorModel) renderFooter() string {
	left := " ? for commands"
	right := fmt.Sprintf("Made with ❤️ in London, UK (%s)", version.Display(m.version))

	leftLen := len(left)
	rightRunes := []rune(right)
	rightLenVisual := len(rightRunes)

	totalWidth := 71
	spacesCount := totalWidth - leftLen - rightLenVisual + 1
	if spacesCount < 1 {
		spacesCount = 2
	}

	spaces := strings.Repeat(" ", spacesCount)
	footerText := fmt.Sprintf(" %s%s%s", left, spaces, right)
	return lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render(footerText) + "\n"
}
