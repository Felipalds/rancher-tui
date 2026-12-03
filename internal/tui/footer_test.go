package tui

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/tui/views"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
)

// TestFooter_SingleContentLine guards that the footer never soft-wraps: it must
// be exactly 2 lines (top border + one content line) at any width, and span the
// full width — so there is no ragged, unpainted padding after the last binding.
func TestFooter_SingleContentLine(t *testing.T) {
	// StateClusterList has the longest binding list — most likely to wrap.
	for _, w := range []int{200, 160, 120, 100, 80, 60, 40} {
		f := NewFooterModel()
		f.SetWidth(w)
		out := f.ViewForState(views.StateClusterList)
		assert.Equalf(t, 2, lipgloss.Height(out), "w=%d: footer must be border + one line", w)
		assert.Equalf(t, w, lipgloss.Width(out), "w=%d: footer must span full width", w)
	}
}

// TestFooter_ErrorLineStaysBounded verifies the optional error line is also kept
// to a single (truncated) line, so an error + bindings is at most border + 2.
func TestFooter_ErrorLineStaysBounded(t *testing.T) {
	f := NewFooterModel()
	f.SetWidth(80)
	longErr := "a very long error message that would otherwise wrap across several lines in the footer area and break the layout"
	out := f.ViewForStateWithError(views.StateClusterList, longErr)
	assert.LessOrEqual(t, lipgloss.Height(out), 3, "border + error line + bindings line")
	assert.Equal(t, 80, lipgloss.Width(out), "footer must span full width")
}
