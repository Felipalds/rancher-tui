package views

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/rancher"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// wrapNext / wrapPrev move a cursor over a list of length n with wrap-around.
func wrapNext(i, n int) int {
	if n <= 0 {
		return 0
	}
	return (i + 1) % n
}

func wrapPrev(i, n int) int {
	if n <= 0 {
		return 0
	}
	return (i - 1 + n) % n
}

// clusterInfo is the summary shown for the selected (deployer) cluster.
type clusterInfo struct {
	Name            string
	URL             string
	Status          string
	Distro          string
	Nodes           int
	RancherDeployed bool
}

// downstreamRow is one cluster managed by this cluster's Rancher.
type downstreamRow struct {
	Name    string
	Ready   string
	Version string
}

// clusterDetailLoadedMsg carries the loaded info and downstream clusters.
type clusterDetailLoadedMsg struct {
	info       clusterInfo
	downstream []downstreamRow
	note       string
	err        error
}

// ClusterDetailModel is the per-cluster screen reached by pressing Enter on the
// Clusters list. It connects to that cluster's Rancher (headlessly, via the
// bootstrap password) and shows the cluster info plus the downstream clusters
// the Rancher manages.
type ClusterDetailModel struct {
	width, height int
	client        *rancher.Client
	cluster       string
	info          clusterInfo
	downstream    []downstreamRow
	cursor        int
	status        string
	loaded        bool
}

// NewClusterDetailModel builds the model with a rancher-cli client.
func NewClusterDetailModel() ClusterDetailModel {
	c, _ := rancher.New(rancher.Options{})
	return ClusterDetailModel{width: 80, height: 24, client: c}
}

// SetCluster points the screen at a deployer cluster and clears prior state.
func (m *ClusterDetailModel) SetCluster(name string) {
	m.cluster = name
	m.info = clusterInfo{}
	m.downstream = nil
	m.cursor = 0
	m.status = ""
	m.loaded = false
}

// SetSize updates dimensions.
func (m *ClusterDetailModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init loads the cluster info and its downstream clusters.
func (m ClusterDetailModel) Init() tea.Cmd { return m.loadCmd() }

func (m ClusterDetailModel) loadCmd() tea.Cmd {
	client := m.client
	name := m.cluster
	return func() tea.Msg {
		cfg, _ := config.LoadClustersConfig("config.yaml")
		var cc *config.ClusterConfig
		if cfg != nil {
			cc = cfg.Clusters[name]
		}
		if cc == nil {
			return clusterDetailLoadedMsg{err: fmt.Errorf("cluster %q not found in config", name)}
		}
		info := clusterInfo{
			Name:            name,
			URL:             cc.RancherURL,
			Status:          cc.Status,
			Distro:          cc.Kubernetes.Distribution,
			Nodes:           len(cc.InstanceIPs),
			RancherDeployed: cc.Rancher.Deploy,
		}
		if client == nil {
			return clusterDetailLoadedMsg{info: info, note: "rancher-cli not available"}
		}
		if !cc.Rancher.Deploy || cc.RancherURL == "" {
			return clusterDetailLoadedMsg{info: info, note: "Rancher is not deployed on this cluster"}
		}

		// Ensure we are connected to this cluster's Rancher (headless bootstrap).
		if !serverExists(client, name) {
			if cc.Rancher.BootstrapPassword == "" {
				return clusterDetailLoadedMsg{info: info, note: "no bootstrap password stored — cannot auto-connect"}
			}
			token, err := rancher.HeadlessToken(context.Background(), rancher.ConnectOptions{
				URL:      cc.RancherURL,
				Username: "admin",
				Password: cc.Rancher.BootstrapPassword,
				Insecure: true,
			})
			if err != nil {
				return clusterDetailLoadedMsg{info: info, err: fmt.Errorf("connect: %w", err)}
			}
			if err := client.AddServer(context.Background(), name, cc.RancherURL,
				strings.NewReader(token), tlsAddOptions(cc.RancherURL, true)); err != nil {
				return clusterDetailLoadedMsg{info: info, err: fmt.Errorf("register: %w", err)}
			}
		}

		env, err := client.Get(context.Background(), rancher.Target{Server: name}, "clusters")
		var downstream []downstreamRow
		if err == nil {
			downstream = parseDownstream(env.Data)
		}
		return clusterDetailLoadedMsg{info: info, downstream: downstream, err: err}
	}
}

// serverExists reports whether a Rancher with this name is already configured.
func serverExists(client *rancher.Client, name string) bool {
	servers, err := client.ListServers(context.Background())
	if err != nil {
		return false
	}
	for _, s := range servers {
		if s.Name == name {
			return true
		}
	}
	return false
}

// tlsAddOptions fetches the server CA for a self-signed Rancher so later API
// calls verify TLS; falls back to --no-verify when none is served.
func tlsAddOptions(url string, insecure bool) rancher.AddOptions {
	if !insecure {
		return rancher.AddOptions{}
	}
	if ca, err := rancher.FetchCACert(context.Background(), url, true); err == nil && ca != "" {
		return rancher.AddOptions{CACert: ca}
	}
	return rancher.AddOptions{NoVerify: true}
}

// Update handles load results, navigation and refresh.
func (m ClusterDetailModel) Update(msg tea.Msg) (ClusterDetailModel, tea.Cmd) {
	switch msg := msg.(type) {
	case clusterDetailLoadedMsg:
		m.loaded = true
		m.info = msg.info
		m.downstream = msg.downstream
		if m.cursor >= len(m.downstream) {
			m.cursor = 0
		}
		switch {
		case msg.err != nil:
			m.status = msg.err.Error()
		case msg.note != "":
			m.status = msg.note
		default:
			m.status = ""
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.cursor = wrapNext(m.cursor, len(m.downstream))
		case "k", "up":
			m.cursor = wrapPrev(m.cursor, len(m.downstream))
		case "r":
			m.status = "refreshing…"
			return m, m.loadCmd()
		}
	}
	return m, nil
}

// parseDownstream reads the clusters a Rancher manages from `get clusters`.
func parseDownstream(data json.RawMessage) []downstreamRow {
	var items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			DisplayName string `json:"displayName"`
		} `json:"spec"`
		Status struct {
			Version struct {
				GitVersion string `json:"gitVersion"`
			} `json:"version"`
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
		} `json:"status"`
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil
	}
	rows := make([]downstreamRow, 0, len(items))
	for _, c := range items {
		name := c.Spec.DisplayName
		if name == "" {
			name = c.Metadata.Name
		}
		ready := "-"
		for _, cond := range c.Status.Conditions {
			if cond.Type == "Ready" {
				ready = cond.Status
			}
		}
		rows = append(rows, downstreamRow{Name: name, Ready: ready, Version: c.Status.Version.GitVersion})
	}
	return rows
}

// View renders the cluster detail.
func (m ClusterDetailModel) View() string {
	title := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Bold(true).
		Render("Cluster: " + m.cluster)

	var b []string
	b = append(b, title, "")

	if !m.loaded {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("Loading…"))
		return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
	}

	label := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	val := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	b = append(b,
		label.Render("rancher url   ")+val.Render(orDash(m.info.URL)),
		label.Render("status        ")+val.Render(orDash(m.info.Status)),
		label.Render("distribution  ")+val.Render(orDash(m.info.Distro)),
		label.Render("nodes         ")+val.Render(fmt.Sprintf("%d", m.info.Nodes)),
		"",
	)

	b = append(b, lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true).
		Render(fmt.Sprintf("Downstream clusters (%d)", len(m.downstream))))
	if len(m.downstream) == 0 {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("  (none)"))
	}
	rowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	selStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("236")).Background(lipgloss.Color("86")).Bold(true)
	for i, d := range m.downstream {
		line := fmt.Sprintf("%-32s %-6s %s", d.Name, d.Ready, d.Version)
		if i == m.cursor {
			b = append(b, selStyle.Render("▶ "+line))
		} else {
			b = append(b, rowStyle.Render("  "+line))
		}
	}

	if m.status != "" {
		b = append(b, "", lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).Render("j/k move · r refresh · esc back"))

	return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
