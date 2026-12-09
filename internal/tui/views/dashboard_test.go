package views

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
)

func TestNewDashboardModel_Defaults(t *testing.T) {
	m := NewDashboardModel()
	assert.Equal(t, 0, m.menu.cursor, "cursor starts at top")
	assert.NotEmpty(t, m.menu.items, "menu must have items")
}

// TestDashboardView_FitsAnyHeight guards the responsive layout: the dashboard
// must never render taller than the area it is given, at any size.
func TestDashboardView_FitsAnyHeight(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{80, 40}, {80, 24}, {80, 18}, {80, 12}, {120, 50}} {
		m := NewDashboardModel()
		m.missingTools = nil
		m.SetSize(sz.w, sz.h)
		out := m.View()
		assert.LessOrEqual(t, lipgloss.Height(out), sz.h,
			"%dx%d: dashboard taller than its area", sz.w, sz.h)
	}
}

// TestDashboardView_DropsBannerWhenTight verifies the decorative banner is shown
// on a tall terminal but omitted when there isn't vertical room for it, so the
// menu and essentials always fit.
func TestDashboardView_DropsBannerWhenTight(t *testing.T) {
	bannerLine := "" // the embedded/fallback banner's first non-empty line
	m := NewDashboardModel()
	for _, l := range m.banner {
		if strings.TrimSpace(l) != "" {
			bannerLine = strings.TrimSpace(l)
			break
		}
	}
	if bannerLine == "" {
		t.Skip("no banner art to assert on")
	}

	m.SetSize(80, 40)
	assert.Contains(t, m.View(), bannerLine, "tall terminal should show the banner")

	m.SetSize(80, 12)
	assert.NotContains(t, m.View(), bannerLine, "short terminal should drop the banner")
}

func TestDashboardMenu_Navigation(t *testing.T) {
	m := NewDashboardModel()
	n := len(m.menu.items)

	tests := []struct {
		name   string
		moves  func(menu *dashMenu)
		cursor int
	}{
		{"down once", func(menu *dashMenu) { menu.moveDown() }, 1},
		{"down twice", func(menu *dashMenu) { menu.moveDown(); menu.moveDown() }, 2},
		{"up wraps to bottom", func(menu *dashMenu) { menu.moveUp() }, n - 1},
		{"down wraps to top", func(menu *dashMenu) {
			for i := 0; i < n; i++ {
				menu.moveDown()
			}
		}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			menu := NewDashboardModel().menu
			tt.moves(&menu)
			assert.Equal(t, tt.cursor, menu.cursor)
		})
	}
}

func TestDashboardMenu_Select(t *testing.T) {
	m := NewDashboardModel()
	// Each menu entry (except quit) should target a reachable AppState.
	for i, it := range m.menu.items {
		t.Run(it.label, func(t *testing.T) {
			menu := m.menu
			menu.cursor = i
			sel := menu.selected()
			assert.Equal(t, it.label, sel.label)
			if !sel.isQuit {
				assert.NotEqual(t, StateDashboard, sel.target, "menu item must leave the dashboard")
			}
		})
	}
}

func TestDashboardModel_EnterEmitsStateChange(t *testing.T) {
	m := NewDashboardModel()
	// Point the cursor at the first non-quit item.
	m.menu.cursor = 0
	target := m.menu.items[0].target

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	assert.NotNil(t, cmd, "enter should emit a command")

	msg := cmd()
	sc, ok := msg.(StateChangeMsg)
	assert.True(t, ok, "enter emits a StateChangeMsg")
	assert.Equal(t, target, sc.NewState)
}

func TestAppState_String(t *testing.T) {
	states := []AppState{
		StateClusterList, StateCreateForm, StateDeleteConfirm, StateClusterDetails,
		StateCredentialsList, StateCredentialsForm, StateProfilesList, StateProfilesForm,
		StateAMIsList, StateAMIsForm, StateUpgradeForm, StateHelp, StateQuitting,
		StateDashboard,
	}
	for _, s := range states {
		assert.NotEqual(t, "Unknown", s.String(), "state %d should have a label", int(s))
	}
}
