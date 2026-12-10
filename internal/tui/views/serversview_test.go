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
	// cursor 0 is the deployer cluster → switch ('s') is a no-op.
	m, _ = m.Update(key("s"))
	assert.Empty(t, m.selection.Server)

	// move to the first Rancher row and switch.
	m, _ = m.Update(key("j")) // -> row 1 (dev)
	m, _ = m.Update(key("s"))
	assert.Equal(t, "dev", m.selection.Server)

	// the switched Rancher is marked current in its row detail.
	assert.Contains(t, m.rows[1].Detail, "current")

	// and it was persisted.
	sel, err := rancher.LoadSelection(rancher.SelectionPath())
	require.NoError(t, err)
	assert.Equal(t, "dev", sel.Server)
}

func TestServersAutoRefreshDropsDeletedDeployerCluster(t *testing.T) {
	m := loadedServersModel(t) // deployer: ["aws-prod"], servers: dev, stage
	require.Contains(t, deployerNames(m.rows), "aws-prod")

	// config.yaml no longer has aws-prod -> the refresh reload drops it.
	m, _ = m.Update(deployerReloadedMsg{deployer: nil})
	assert.NotContains(t, deployerNames(m.rows), "aws-prod")
	// Ranchers are untouched by a deployer-only reload.
	assert.Contains(t, rancherNames(m.rows), "dev")
}

func deployerNames(rows []UnifiedRow) []string {
	var out []string
	for _, r := range rows {
		if r.Section == sectionDeployer {
			out = append(out, r.Name)
		}
	}
	return out
}

func rancherNames(rows []UnifiedRow) []string {
	var out []string
	for _, r := range rows {
		if r.Section == sectionRanchers {
			out = append(out, r.Name)
		}
	}
	return out
}

func TestServersEnterOpensClusterDetailForRancher(t *testing.T) {
	m := loadedServersModel(t)
	// deployer row (cursor 0): enter does not open the detail.
	_, cmd := m.Update(key("enter"))
	if cmd != nil {
		if sc, ok := cmd().(StateChangeMsg); ok {
			assert.NotEqual(t, StateClusterDetails, sc.NewState)
		}
	}
	// Rancher row: enter opens the detail with the server name.
	m, _ = m.Update(key("j"))
	_, cmd = m.Update(key("enter"))
	require.NotNil(t, cmd)
	sc, ok := cmd().(StateChangeMsg)
	require.True(t, ok)
	assert.Equal(t, StateClusterDetails, sc.NewState)
	assert.Equal(t, "dev", sc.Data)
}
