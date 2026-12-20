package tui

import (
	"charm.land/huh/v2/spinner"
)

func NewSpinner() {
	spinner.New().
		Title("Starting environment...").
		Type(spinner.Moon)
}
