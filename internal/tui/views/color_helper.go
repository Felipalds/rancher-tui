package views

import (
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// statusColor returns the color for a given status
func statusColor(status string) lipgloss.Color {
	switch status {
	case "running":
		return lipgloss.Color("82")
	case "pending":
		return lipgloss.Color("220")
	case "failed":
		return lipgloss.Color("196")
	case "creating":
		return lipgloss.Color("39")
	case "deleting":
		return lipgloss.Color("240")
	case "upgrading":
		return lipgloss.Color("39")
	case "upgrade-failed":
		return lipgloss.Color("196")
	case "delete-failed":
		return lipgloss.Color("196")
	default:
		return lipgloss.Color("240")
	}
}

// formatStatusPlain returns a status string with a leading state icon but NO
// ANSI color. Cell values handed to the bubbles table must be plain text: the
// table truncates with runewidth, which counts escape-sequence bytes toward the
// column width and cuts them mid-sequence, mangling colored cells. Color for
// status lives elsewhere (e.g. the explorer tree's colored dots).
func formatStatusPlain(status string) string {
	switch status {
	case "running":
		return "● running"
	case "pending":
		return "⚠ pending"
	case "failed":
		return "✗ failed"
	case "creating":
		return "⟳ creating"
	case "deleting":
		return "◐ deleting"
	case "upgrading":
		return "⟳ upgrading"
	case "upgrade-failed":
		return "✗ upgrade-failed"
	case "delete-failed":
		return "✗ delete-failed"
	default:
		return "○ " + status
	}
}

// formatAge converts time to human-readable age
func formatAge(t time.Time) string {
	if t.IsZero() {
		return "-"
	}

	duration := time.Since(t)
	hours := int(duration.Hours())

	if hours < 1 {
		minutes := int(duration.Minutes())
		return fmt.Sprintf("%dm", minutes)
	} else if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	} else {
		days := hours / 24
		return fmt.Sprintf("%dd", days)
	}
}
