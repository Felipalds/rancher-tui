package views

import (
	"context"
	"sort"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/rancher"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// serversLoadedMsg carries the unified inventory: deployer clusters (from
// config.yaml) and connected Ranchers (from rancher-cli).
type serversLoadedMsg struct {
	deployer []string
	servers  []rancher.Server
	err      error
}

// serverDeletedMsg is the result of removing a Rancher.
type serverDeletedMsg struct{ err error }

// serversRefreshTickMsg drives the auto-refresh of the deployer cluster list so
// a cluster deleted on the Clusters page disappears here without a manual reload.
type serversRefreshTickMsg struct{}

// deployerReloadedMsg carries a fresh deployer cluster list (cheap file read).
type deployerReloadedMsg struct{ deployer []string }

func scheduleServersRefresh() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return serversRefreshTickMsg{} })
}

// reloadDeployerCmd reads the deployer clusters from config.yaml (no CLI call).
func reloadDeployerCmd() tea.Cmd {
	return func() tea.Msg {
		var deployer []string
		if cfg, err := config.LoadClustersConfig("config.yaml"); err == nil {
			for name := range cfg.Clusters {
				deployer = append(deployer, name)
			}
		}
		sort.Strings(deployer)
		return deployerReloadedMsg{deployer: deployer}
	}
}

// ServersListModel is the unified "Ranchers" screen: it lists the deployer's own
// clusters and the connected Rancher servers, and lets the user add, switch and
// remove Ranchers. The active Rancher is persisted in the Selection.
type ServersListModel struct {
	width, height int

	client    *rancher.Client
	clientErr error

	deployer  []string
	servers   []rancher.Server
	rows      []UnifiedRow
	cursor    int
	selection rancher.Selection
	status    string
	loaded    bool
}

// NewServersListModel builds the model, initialising the rancher-cli client and
// loading the persisted selection. A missing/unrunnable binary is not fatal: the
// connect features are disabled and the reason is shown.
func NewServersListModel() ServersListModel {
	c, err := rancher.New(rancher.Options{})
	sel, _ := rancher.LoadSelection(rancher.SelectionPath())
	return ServersListModel{width: 80, height: 24, client: c, clientErr: err, selection: sel}
}

// Init loads the unified inventory and starts the auto-refresh.
func (m ServersListModel) Init() tea.Cmd {
	return tea.Batch(m.loadCmd(), scheduleServersRefresh())
}

// SetSize updates dimensions.
func (m *ServersListModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// loadCmd reads deployer clusters and the Rancher server list off the main loop.
func (m ServersListModel) loadCmd() tea.Cmd {
	client := m.client
	return func() tea.Msg {
		var deployer []string
		if cfg, err := config.LoadClustersConfig("config.yaml"); err == nil {
			for name := range cfg.Clusters {
				deployer = append(deployer, name)
			}
		}
		sort.Strings(deployer)

		var servers []rancher.Server
		var lerr error
		if client != nil {
			servers, lerr = client.ListServers(context.Background())
		}
		return serversLoadedMsg{deployer: deployer, servers: servers, err: lerr}
	}
}

// Update handles navigation and the add/switch/delete actions.
func (m ServersListModel) Update(msg tea.Msg) (ServersListModel, tea.Cmd) {
	switch msg := msg.(type) {
	case serversLoadedMsg:
		m.loaded = true
		m.deployer = msg.deployer
		m.servers = msg.servers
		m.rows = BuildUnifiedRows(m.deployer, m.servers, m.selection.Server)
		if m.cursor >= len(m.rows) {
			m.cursor = 0
		}
		if msg.err != nil {
			m.status = "list servers: " + msg.err.Error()
		}
		return m, nil

	case serverDeletedMsg:
		if msg.err != nil {
			m.status = "delete: " + msg.err.Error()
		} else {
			m.status = "server removed"
		}
		return m, m.loadCmd()

	case serversRefreshTickMsg:
		// Auto-refresh the deployer clusters (cheap file read) and reschedule.
		return m, tea.Batch(reloadDeployerCmd(), scheduleServersRefresh())

	case deployerReloadedMsg:
		m.deployer = msg.deployer
		m.rows = BuildUnifiedRows(m.deployer, m.servers, m.selection.Server)
		if m.cursor >= len(m.rows) {
			m.cursor = 0
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.cursor = wrapNext(m.cursor, len(m.rows))
		case "k", "up":
			m.cursor = wrapPrev(m.cursor, len(m.rows))
		case "a", "n":
			return m, openLoginCmd(LoginModeToken)
		case "p":
			return m, openLoginCmd(LoginModePassword)
		case "r":
			return m, m.loadCmd()
		case "enter":
			return m.openClusterDetail()
		case "s":
			return m.switchSelected()
		case "d", "x":
			return m.deleteSelected()
		}
	}
	return m, nil
}

// openLoginCmd navigates to the connect modal in the given mode.
func openLoginCmd(mode LoginMode) tea.Cmd {
	return func() tea.Msg { return StateChangeMsg{NewState: StateServerLogin, Data: mode} }
}

func (m ServersListModel) currentRow() (UnifiedRow, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return UnifiedRow{}, false
	}
	return m.rows[m.cursor], true
}

// openClusterDetail opens the cluster-detail screen for the highlighted Rancher's
// local cluster. Deployer clusters are managed in the Clusters screen.
func (m ServersListModel) openClusterDetail() (ServersListModel, tea.Cmd) {
	r, ok := m.currentRow()
	if !ok {
		return m, nil
	}
	if r.Section != sectionRanchers {
		m.status = "deployer clusters are managed in the Clusters screen"
		return m, nil
	}
	server := r.Name
	return m, func() tea.Msg { return StateChangeMsg{NewState: StateClusterDetails, Data: server} }
}

// switchSelected makes the highlighted Rancher the active one and persists it.
func (m ServersListModel) switchSelected() (ServersListModel, tea.Cmd) {
	r, ok := m.currentRow()
	if !ok || r.Section != sectionRanchers {
		return m, nil
	}
	m.selection.Server = r.Name
	if err := m.selection.Save(rancher.SelectionPath()); err != nil {
		m.status = "save selection: " + err.Error()
	} else {
		m.status = "active Rancher: " + r.Name
	}
	m.rows = BuildUnifiedRows(m.deployer, m.servers, m.selection.Server)
	return m, nil
}

// deleteSelected removes the highlighted Rancher.
func (m ServersListModel) deleteSelected() (ServersListModel, tea.Cmd) {
	r, ok := m.currentRow()
	if !ok || r.Section != sectionRanchers {
		return m, nil
	}
	if m.client == nil {
		m.status = "rancher-cli not available"
		return m, nil
	}
	name := r.Name
	if m.selection.Server == name {
		m.selection.Server = ""
		_ = m.selection.Save(rancher.SelectionPath())
	}
	client := m.client
	return m, func() tea.Msg {
		return serverDeletedMsg{err: client.DeleteServer(context.Background(), name)}
	}
}

// View renders the unified listing.
func (m ServersListModel) View() string {
	title := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Bold(true).Render("Ranchers & clusters")

	var b []string
	b = append(b, title, "")

	if m.clientErr != nil {
		warn := lipgloss.NewStyle().Foreground(lipgloss.Color("203")).
			Render("⚠ rancher-cli unavailable: " + m.clientErr.Error() + "\n  Install it to connect to Ranchers (see docs/rancher-cli-integration.md).")
		b = append(b, warn, "")
	}

	if !m.loaded {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("Loading…"))
		return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
	}

	if len(m.rows) == 0 {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("No clusters or Ranchers yet — press 'a' to connect a Rancher."))
	}

	headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true)
	rowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	selStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("236")).Background(lipgloss.Color("86")).Bold(true)
	detailStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	lastSection := ""
	for i, r := range m.rows {
		if r.Section != lastSection {
			b = append(b, "", headerStyle.Render(r.Section))
			lastSection = r.Section
		}
		line := r.Name
		if r.Detail != "" {
			line += "   " + detailStyle.Render(r.Detail)
		}
		if i == m.cursor {
			b = append(b, selStyle.Render("▶ "+r.Name)+"   "+detailStyle.Render(r.Detail))
		} else {
			b = append(b, rowStyle.Render("  "+line))
		}
	}

	if m.status != "" {
		b = append(b, "", lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).Render("a token · p user/pass · enter open · s switch · d remove · r refresh · esc back"))

	return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
}
