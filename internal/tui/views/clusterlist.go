package views

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/tui/logview"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ansiEscape matches ANSI/VT100 escape sequences (colors, cursor moves, etc.).
var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// sanitizeLogLine strips escape sequences and control characters from a captured
// log line so stray bytes from tofu/ssh/ansible can't corrupt the log panel's
// width calculations or bleed color into the TUI. Tabs become spaces; other
// control characters (including CR) are dropped.
func sanitizeLogLine(s string) string {
	s = ansiEscape.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r == '\x1b' || (r < 0x20 && r != ' ') || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

var baseStyle = lipgloss.NewStyle().
	BorderStyle(lipgloss.NormalBorder()).
	BorderForeground(lipgloss.Color("240"))

// ClusterListModel displays all clusters in a table
type ClusterListModel struct {
	table           table.Model
	width           int
	height          int
	clusters        map[string]*config.ClusterConfig
	clusterNames    []string
	selectedCluster string // Currently selected cluster for log viewing
	showLogs        bool   // Whether to show logs

	// logView is the neovim/copy-mode pager driving the log panel: scrolling,
	// gg/G, j/k, visual-line select (V) + y/Y yank. Populated from the cluster's
	// log file while the panel is open.
	logView   logview.Model
	logHeight int // visible content lines in the log panel (set by the layout)

	// autoShownErrors tracks clusters whose logs were auto-opened because they
	// entered the "failed" state, so we don't force the panel back open every
	// refresh after the user hides it. The flag is cleared when the cluster
	// leaves the failed state, so a later failure re-opens the logs.
	autoShownErrors map[string]bool

	// copyNotice is a transient message shown in the log panel after a copy.
	copyNotice string
}

// logsCopiedMsg is returned after the deployment logs are copied to the clipboard.
type logsCopiedMsg struct {
	notice string
}

// refreshTickMsg is sent periodically to auto-refresh the cluster list
type refreshTickMsg struct{}

// NewClusterListModel creates a new cluster list view
func NewClusterListModel() ClusterListModel {
	m := ClusterListModel{
		width:  80,
		height: 20,
	}

	t := table.New(
		table.WithColumns(m.calculateColumns(80)),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(s)

	m.table = t
	return m
}

// Init initializes the cluster list
func (m ClusterListModel) Init() tea.Cmd {
	return tea.Batch(m.loadClusters(), m.scheduleRefresh())
}

// scheduleRefresh returns a command that sends a refreshTickMsg periodically.
// Uses 1s interval so logs and status updates appear in near real-time.
func (m ClusterListModel) scheduleRefresh() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return refreshTickMsg{}
	})
}

// SetSize updates the table dimensions
func (m *ClusterListModel) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.table.SetHeight(height - 4) // Account for borders and padding
	m.table.SetWidth(width - 4)
	m.table.SetColumns(m.calculateColumns(width - 4))
}

// calculateColumns returns table columns sized proportionally to the given
// width, so they shrink and grow with the terminal instead of staying fixed.
//
// The bubbles table renders each column with the default Cell style's
// Padding(0,1) — one space on each side — so the real on-screen width of a
// column is its Width + 2. We reserve that padding for all columns up front,
// then split the remaining space by proportion; this keeps the whole table
// within totalWidth at any terminal size.
func (m *ClusterListModel) calculateColumns(totalWidth int) []table.Column {
	const numCols = 8
	const cellPadding = 2 // 1 space each side, added by the table's Cell style

	usable := totalWidth - numCols*cellPadding
	if usable < numCols {
		usable = numCols // keep every column at least 1 cell wide
	}

	// Proportional split; the URL column takes whatever remains.
	nameW := usable * 16 / 100
	versionW := usable * 10 / 100
	statusW := usable * 12 / 100
	nodesW := usable * 8 / 100
	providerW := usable * 10 / 100
	regionW := usable * 12 / 100
	ageW := usable * 8 / 100
	urlW := usable - nameW - versionW - statusW - nodesW - providerW - regionW - ageW
	if urlW < 1 {
		urlW = 1
	}

	return []table.Column{
		{Title: "Name", Width: nameW},
		{Title: "Version", Width: versionW},
		{Title: "Status", Width: statusW},
		{Title: "Nodes", Width: nodesW},
		{Title: "Provider", Width: providerW},
		{Title: "Region", Width: regionW},
		{Title: "Rancher URL", Width: urlW},
		{Title: "Age", Width: ageW},
	}
}

// Update handles messages
func (m ClusterListModel) Update(msg tea.Msg) (ClusterListModel, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// While the log panel is open it owns the keyboard: the neovim-style pager
		// handles scrolling, gg/G, j/k, visual-line select (V) and y/Y yank.
		if m.showLogs {
			out := m.logView.HandleKey(msg.String())
			if out.Close {
				m.showLogs = false
				m.selectedCluster = ""
				m.copyNotice = ""
				return m, nil
			}
			if out.CopyText != "" {
				m.copyNotice = copyNoticeFor(out.CopyText)
				return m, copyTextCmd(out.CopyText)
			}
			return m, nil
		}

		switch msg.String() {
		case "ctrl+x":
			// Navigate to credentials management
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateCredentialsList}
			}

		case "ctrl+p":
			// Navigate to profiles management
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateProfilesList}
			}

		case "ctrl+a":
			// Navigate to AMI catalog management
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateAMIsList}
			}

		case "n", "c":
			// Navigate to create form
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateCreateForm}
			}

		case "x", "d":
			// Delete selected cluster
			if len(m.clusterNames) > 0 {
				selectedRow := m.table.Cursor()
				if selectedRow < len(m.clusterNames) {
					clusterName := m.clusterNames[selectedRow]
					return m, func() tea.Msg {
						return StateChangeMsg{
							NewState: StateDeleteConfirm,
							Data:     clusterName,
						}
					}
				}
			}

		case "u":
			// Upgrade Rancher on selected cluster
			if len(m.clusterNames) > 0 {
				selectedRow := m.table.Cursor()
				if selectedRow < len(m.clusterNames) {
					clusterName := m.clusterNames[selectedRow]
					cluster := m.clusters[clusterName]
					if cluster != nil && cluster.Rancher.Deploy && cluster.Status == "running" {
						return m, func() tea.Msg {
							return StateChangeMsg{
								NewState: StateUpgradeForm,
								Data:     clusterName,
							}
						}
					}
				}
			}

		case "a":
			// Abort an in-flight deploy for the selected cluster.
			if len(m.clusterNames) > 0 {
				selectedRow := m.table.Cursor()
				if selectedRow < len(m.clusterNames) {
					clusterName := m.clusterNames[selectedRow]
					if deployMgr.requestAbort(clusterName) {
						updateClusterStatus(clusterName, "aborting")
					}
					return m, m.loadClusters()
				}
			}

		case "r":
			// Manual refresh
			return m, m.loadClusters()

		case "t":
			// Open the deploy log pager for the selected cluster (closing is handled
			// by the pager itself via esc/q/enter once it owns the keyboard). Moved
			// off Enter so Enter opens the cluster detail; <leader>t does the same
			// from the global handler.
			m.OpenLogsAtCursor()
			return m, nil

		case "enter":
			// Drill into the selected cluster: its info + downstream clusters.
			if name, ok := m.CursorClusterName(); ok {
				return m, func() tea.Msg {
					return StateChangeMsg{NewState: StateClusterDetails, Data: name}
				}
			}
		}

	case logsCopiedMsg:
		m.copyNotice = msg.notice
		return m, nil

	case clustersLoadedMsg:
		m.clusters = msg.clusters
		m.clusterNames = msg.names
		m.updateTable()
		m.autoShowFailedLogs()
		// Keep the open log pager fed with the latest output (tail-follow keeps
		// it pinned to the bottom unless the user has scrolled up).
		m.reloadLogLines()
		return m, nil

	case refreshTickMsg:
		// Auto-refresh: reload clusters and schedule next tick
		return m, tea.Batch(m.loadClusters(), m.scheduleRefresh())
	}

	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// View renders the cluster list
func (m ClusterListModel) View() string {
	if len(m.clusters) == 0 {
		return m.emptyState()
	}

	return baseStyle.Render(m.table.View())
}

// emptyState shows a message when no clusters exist
func (m ClusterListModel) emptyState() string {
	emptyStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center)

	message := "No clusters found.\n\nPress 'n' to create a new cluster."
	return emptyStyle.Render(message)
}

// updateTable refreshes the table rows with current cluster data
func (m *ClusterListModel) updateTable() {
	rows := []table.Row{}

	for _, name := range m.clusterNames {
		cluster := m.clusters[name]

		// Get region
		region := "-"
		if r, ok := cluster.Provider.Config["region"].(string); ok {
			region = r
		}

		// Rancher URL: show public DNS of first node when cluster is running
		rancherURL := ""
		if cluster.Status == "running" {
			if cluster.RancherURL != "" {
				rancherURL = strings.TrimPrefix(cluster.RancherURL, "https://")
			} else if len(cluster.InstanceDNS) > 0 {
				rancherURL = cluster.InstanceDNS[0]
			}
		}

		age := formatAge(cluster.CreatedAt)

		// Rancher version
		version := "-"
		if cluster.Rancher.Deploy && cluster.Rancher.Version != "" {
			version = cluster.Rancher.Version
		}

		// Cells are plain text only — see formatStatusPlain for why colored
		// values corrupt the bubbles table's width truncation.
		rows = append(rows, table.Row{
			name,
			version,
			formatStatusPlain(cluster.Status),
			fmt.Sprintf("%d", cluster.Cluster.InstanceCount),
			cluster.Provider.Type,
			region,
			rancherURL,
			age,
		})
	}

	m.table.SetRows(rows)
}

// loadClusters loads clusters from config
func (m ClusterListModel) loadClusters() tea.Cmd {
	return func() tea.Msg {
		cfg, err := config.LoadClustersConfig("config.yaml")
		if err != nil {
			return clustersLoadedMsg{
				clusters: make(map[string]*config.ClusterConfig),
				names:    []string{},
			}
		}

		names := cfg.ListClusters()
		return clustersLoadedMsg{
			clusters: cfg.Clusters,
			names:    names,
		}
	}
}

// Message types
type clustersLoadedMsg struct {
	clusters map[string]*config.ClusterConfig
	names    []string
}

// GetSelectedCluster returns the currently selected cluster name and whether logs are shown
func (m ClusterListModel) GetSelectedCluster() (string, bool) {
	return m.selectedCluster, m.showLogs
}

// GetCopyNotice returns the transient post-copy message for the log panel.
func (m ClusterListModel) GetCopyNotice() string {
	return m.copyNotice
}

// copyLogsCmd reads a cluster's full deployment log and copies it to the system
// clipboard via OSC52, returning a status notice for the log panel.
func copyLogsCmd(clusterName string) tea.Cmd {
	return func() tea.Msg {
		path := fmt.Sprintf("logs/%s.log", clusterName)
		data, err := os.ReadFile(path)
		if err != nil {
			return logsCopiedMsg{notice: "no logs to copy"}
		}
		copyToClipboard(string(data))
		lines := strings.Count(strings.TrimRight(string(data), "\n"), "\n") + 1
		return logsCopiedMsg{notice: fmt.Sprintf("copied %d lines to clipboard", lines)}
	}
}

// copyNoticeFor builds the transient "copied N lines" message for a yank.
func copyNoticeFor(text string) string {
	if text == "" {
		return "nothing to copy"
	}
	return fmt.Sprintf("copied %d line(s) to clipboard", strings.Count(text, "\n")+1)
}

// copyTextCmd places the given text on the system clipboard (OSC52).
func copyTextCmd(text string) tea.Cmd {
	return func() tea.Msg {
		copyToClipboard(text)
		return logsCopiedMsg{notice: copyNoticeFor(text)}
	}
}

// CursorClusterName returns the name of the cluster under the cursor, if any.
func (m ClusterListModel) CursorClusterName() (string, bool) {
	row := m.table.Cursor()
	if row >= 0 && row < len(m.clusterNames) {
		return m.clusterNames[row], true
	}
	return "", false
}

// OpenLogsAtCursor opens the deploy log pager for the cluster under the cursor.
// Used by the local `t` key and the global `<leader>t`.
func (m *ClusterListModel) OpenLogsAtCursor() {
	if len(m.clusterNames) == 0 {
		return
	}
	row := m.table.Cursor()
	if row >= 0 && row < len(m.clusterNames) {
		m.openLogs(m.clusterNames[row])
	}
}

// ShowLogsFor opens the log panel for the named cluster and moves the table
// cursor to it. Used when a cluster is selected from the tree explorer.
func (m *ClusterListModel) ShowLogsFor(name string) {
	m.openLogs(name)
	for i, n := range m.clusterNames {
		if n == name {
			m.table.SetCursor(i)
			break
		}
	}
}

// openLogs starts a fresh log-pager session for the named cluster.
func (m *ClusterListModel) openLogs(name string) {
	m.selectedCluster = name
	m.showLogs = true
	m.copyNotice = ""
	m.logView = logview.New()
	if m.logHeight > 0 {
		m.logView.SetHeight(m.logHeight)
	}
	m.reloadLogLines()
}

// reloadLogLines refreshes the pager with the cluster's current log file. A no-op
// when the panel is closed. Tail-follow (handled by logview) keeps the view at
// the bottom unless the user has scrolled up.
func (m *ClusterListModel) reloadLogLines() {
	if !m.showLogs || m.selectedCluster == "" {
		return
	}
	data, err := os.ReadFile(fmt.Sprintf("logs/%s.log", m.selectedCluster))
	if err != nil {
		m.logView.SetLines([]string{"No logs available yet..."})
		return
	}
	raw := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	lines := make([]string, len(raw))
	for i, l := range raw {
		lines[i] = sanitizeLogLine(l)
	}
	m.logView.SetLines(lines)
}

// SetLogHeight tells the pager how many content lines the panel shows, so paging
// motions (ctrl-d/u/f/b) and scrolling match the rendered window.
func (m *ClusterListModel) SetLogHeight(n int) {
	m.logHeight = n
	if m.showLogs {
		m.logView.SetHeight(n)
	}
}

// LogPanelView renders the log pager panel (title, help, cursor/selection-styled
// lines) for the log-viewing region.
func (m ClusterListModel) LogPanelView(width, height int) string {
	panelStyle := lipgloss.NewStyle().
		Width(width).
		Height(height).
		Background(lipgloss.Color("234")).
		Foreground(lipgloss.Color("250")).
		Padding(0, 1).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("62")).
		BorderTop(true)

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	faint := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Faint(true)

	help := " • j/k move • gg/G top/bottom • V select • y yank • Y all • esc hide"
	if m.logView.Mode() == logview.ModeVisualLine {
		help = " • VISUAL: j/k extend • y yank selection • esc cancel"
	}
	title := titleStyle.Render(fmt.Sprintf("Logs: %s", m.selectedCluster)) + faint.Render(help)
	if m.copyNotice != "" {
		title += lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Bold(true).Render("  ✓ " + m.copyNotice)
	}

	cursorStyle := lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("231"))
	selStyle := lipgloss.NewStyle().Background(lipgloss.Color("24")).Foreground(lipgloss.Color("231"))

	var b strings.Builder
	b.WriteString(title + "\n")
	for _, ln := range m.logView.VisibleLines() {
		text := ln.Text
		switch {
		case ln.Cursor:
			b.WriteString(cursorStyle.Render("▶ " + text))
		case ln.Selected:
			b.WriteString(selStyle.Render("  " + text))
		default:
			b.WriteString("  " + text)
		}
		b.WriteString("\n")
	}
	return panelStyle.Render(b.String())
}

// autoShowFailedLogs opens the log panel automatically for a cluster that has
// just entered the "failed" state, so deployment errors are surfaced without the
// user needing to press Enter.
func (m *ClusterListModel) autoShowFailedLogs() {
	if m.autoShownErrors == nil {
		m.autoShownErrors = make(map[string]bool)
	}
	for _, name := range m.clusterNames {
		cluster := m.clusters[name]
		if cluster == nil {
			continue
		}
		if cluster.Status == "failed" {
			if !m.autoShownErrors[name] {
				m.autoShownErrors[name] = true
				m.ShowLogsFor(name)
			}
		} else {
			// Reset so a future failure re-opens the logs.
			delete(m.autoShownErrors, name)
		}
	}
}

// GetCursorClusterError returns the LastError of the cluster currently under the
// table cursor, or "" if no cluster is selected or it has no error stored.
func (m ClusterListModel) GetCursorClusterError() string {
	if len(m.clusterNames) == 0 {
		return ""
	}
	row := m.table.Cursor()
	if row < 0 || row >= len(m.clusterNames) {
		return ""
	}
	cluster := m.clusters[m.clusterNames[row]]
	if cluster == nil {
		return ""
	}
	return cluster.LastError
}
