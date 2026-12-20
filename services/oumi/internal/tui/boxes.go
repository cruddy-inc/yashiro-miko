package tui

import "github.com/charmbracelet/lipgloss"

func YaotoseBox() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#E3B288")).
		Background(lipgloss.Color("#2B1E1A")).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#E3B288")).
		Padding(0, 1).
		Bold(true)
}

func AzamiBox() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#74A8D8")).
		Background(lipgloss.Color("#161E3B")).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#74A8D8")).
		Padding(0, 1).
		Bold(true)
}
