package tui

import "github.com/charmbracelet/lipgloss"

var ColorText map[string]lipgloss.Style = map[string]lipgloss.Style{
	"yaotose": ColorYaotose(),
	"tsubaki": ColorTsubaki(),
	"oumi":    ColorOumi(),
	"azami":   ColorAzami(),
	"miko":    ColorMiko(),
}

func NewColor(service string) lipgloss.Style {
	return ColorText[service]
}

func ColorYaotose() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#F2D685")).
		Background(lipgloss.Color("#3A2B20")).
		Bold(true)
}

func ColorTsubaki() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#F48C9C")).
		Background(lipgloss.Color("#471A2A")).
		Bold(true)
}

func ColorOumi() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#7EA8D8")).
		Background(lipgloss.Color("#141E33")).
		Bold(true)
}

func ColorAzami() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#8E97C8")).
		Background(lipgloss.Color("#1B1D36")).
		Bold(true)
}

func ColorMiko() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#E07A47")).
		Background(lipgloss.Color("#3B140E")).
		Bold(true)
}
