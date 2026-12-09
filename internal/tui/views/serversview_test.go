package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/rancher"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

// loaded builds a ServersListModel populated via serversLoadedMsg (no client,
// no network), as it would be after Init's command resolves.
func loadedServersModel(t *testing.T) ServersListModel {
	t.Helper()
	m := ServersListModel{}
	m, _ = m.Update(serversLoadedMsg{
		deployer: []string{"aws-prod"},
		servers: []rancher.Server{
			{Name: "dev", URL: "https://dev.example.com"},
			{Name: "stage", URL: "https://stage.example.com"},
		},
	})
	return m
}

func TestServersLoadedBuildsRows(t *testing.T) {
	m := loadedServersModel(t)
	assert.True(t, m.loaded)
	require.Len(t, m.rows, 3) // 1 deployer + 2 ranchers
	assert.Equal(t, sectionDeployer, m.rows[0].Section)
	assert.Equal(t, sectionRanchers, m.rows[1].Section)
}

func TestServersNavigationWraps(t *testing.T) {
	m := loadedServersModel(t)
	assert.Equal(t, 0, m.cursor)
	m, _ = m.Update(key("k")) // up from top wraps to bottom
	assert.Equal(t, 2, m.cursor)
	m, _ = m.Update(key("j")) // down wraps to top
	assert.Equal(t, 0, m.cursor)
}

func TestServersAddOpensLoginState(t *testing.T) {
	m := loadedServersModel(t)
	_, cmd := m.Update(key("a"))
	require.NotNil(t, cmd)
	msg := cmd()
	sc, ok := msg.(StateChangeMsg)
	require.True(t, ok)
	assert.Equal(t, StateServerLogin, sc.NewState)
}

func TestServersSwitchOnlyWorksOnRancherRow(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // isolate the persisted selection

	m := loadedServersModel(t)
	// cursor 0 is the deployer cluster → switch is a no-op.
	m, _ = m.Update(key("enter"))
	assert.Empty(t, m.selection.Server)

	// move to the first Rancher row and switch.
	m, _ = m.Update(key("j")) // -> row 1 (dev)
	m, _ = m.Update(key("enter"))
	assert.Equal(t, "dev", m.selection.Server)

	// the switched Rancher is marked current in its row detail.
	assert.Contains(t, m.rows[1].Detail, "current")

	// and it was persisted.
	sel, err := rancher.LoadSelection(rancher.SelectionPath())
	require.NoError(t, err)
	assert.Equal(t, "dev", sel.Server)
}
