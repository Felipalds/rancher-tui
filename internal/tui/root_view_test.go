package tui

import (
	"fmt"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/tui/views"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
)

// sized returns a RootModel that has received a WindowSizeMsg for w x h.
func sized(w, h int) RootModel {
	m := NewRootModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return updated.(RootModel)
}

// TestView_NeverExceedsTerminal is the regression guard for issue #22: the
// rendered frame must never be taller or wider than the terminal, in any state,
// at any size (including awkward small ones where footer bindings wrap).
func TestView_NeverExceedsTerminal(t *testing.T) {
	states := []views.AppState{
		views.StateDashboard,
		views.StateClusterList,
		views.StateCreateForm,
		views.StateDeleteConfirm,
		views.StateCredentialsList,
		views.StateProfilesList,
		views.StateAMIsList,
		views.StateUpgradeForm,
		views.StateSavedClustersList,
	}
	sizes := []struct{ w, h int }{
		{80, 24},
		{120, 40},
		{200, 60},
		{60, 15}, // narrow: footer key bindings wrap to multiple lines
		{40, 10}, // tiny
		{100, 30},
	}

	for _, st := range states {
		for _, sz := range sizes {
			t.Run(fmt.Sprintf("state%d_%dx%d", st, sz.w, sz.h), func(t *testing.T) {
				m := sized(sz.w, sz.h)
				m.state = st

				out := m.View()
				assert.LessOrEqual(t, lipgloss.Height(out), sz.h,
					"state=%d %dx%d: frame taller than terminal", st, sz.w, sz.h)
				assert.LessOrEqual(t, lipgloss.Width(out), sz.w,
					"state=%d %dx%d: frame wider than terminal", st, sz.w, sz.h)
			})
		}
	}
}

// TestView_WithTreeFitsTerminal guards the docked-explorer layout: content +
// tree side by side must still fit within the terminal bounds.
func TestView_WithTreeFitsTerminal(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 40}, {60, 15}} {
		m := sized(sz.w, sz.h)
		m.state = views.StateClusterList
		m.treeVisible = true

		out := m.View()
		assert.LessOrEqual(t, lipgloss.Height(out), sz.h,
			"tree %dx%d: frame taller than terminal", sz.w, sz.h)
		assert.LessOrEqual(t, lipgloss.Width(out), sz.w,
			"tree %dx%d: frame wider than terminal", sz.w, sz.h)
	}
}

// TestView_LogPanelFitsTerminal guards the cluster-list log pager layout, where
// the footer is replaced by a ~1/3-height log panel.
func TestView_LogPanelFitsTerminal(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 40}, {60, 15}, {40, 10}} {
		m := sized(sz.w, sz.h)
		m.state = views.StateClusterList
		m.clusterList.ShowLogsFor("some-cluster")

		out := m.View()
		assert.LessOrEqual(t, lipgloss.Height(out), sz.h,
			"logs %dx%d: frame taller than terminal", sz.w, sz.h)
		assert.LessOrEqual(t, lipgloss.Width(out), sz.w,
			"logs %dx%d: frame wider than terminal", sz.w, sz.h)
	}
}
