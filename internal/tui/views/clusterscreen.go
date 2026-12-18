package views

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	apiv3 "github.com/Felipalds/rancher-tui/internal/apis/v3"
	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/rancher"
	"github.com/Felipalds/rancher-tui/internal/rancher/store"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// maxPodRows caps how many pods the detail screen renders at once.
const maxPodRows = 15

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
	ID      string
	Name    string
	Ready   string
	Version string
}

// podRow is one pod shown in the live pods panel.
type podRow struct {
	Namespace string
	Name      string
	Status    string
	Node      string
}

// clusterDetailLoadedMsg carries the loaded info and downstream clusters.
type clusterDetailLoadedMsg struct {
	info       clusterInfo
	downstream []downstreamRow
	server     string
	note       string
	err        error
}

// podsChangedMsg nudges the screen to re-read the live pods from the store.
type podsChangedMsg struct{}

// ClusterDetailModel is the per-cluster screen reached by pressing Enter on the
// Clusters list. It connects to that cluster's Rancher (headlessly, via the
// bootstrap password) over the direct HTTP APIs, lists the downstream clusters
// the Rancher manages (Norman /v3), and shows a live, watch-backed pods table for
// the local management cluster — or, on Enter over a downstream row, that
// downstream cluster's pods.
type ClusterDetailModel struct {
	width, height int
	mgr           *rancher.Manager
	svc           *rancher.Service

	cluster string // deployer cluster name == connected server name
	server  string // set once connected

	info       clusterInfo
	downstream []downstreamRow
	cursor     int

	podTarget      string // cluster id whose pods are shown: "local" or a downstream id
	podTargetLabel string
	pods           []podRow

	status string
	loaded bool
}

// NewClusterDetailModel builds the model with a direct-API connection manager and
// live service (shared store).
func NewClusterDetailModel() ClusterDetailModel {
	dir := rancher.DataDir()
	mgr, _ := rancher.NewManager(
		rancher.NewFileTokenStore(filepath.Join(dir, "tokens.yaml")),
		filepath.Join(dir, "servers.yaml"),
	)
	var svc *rancher.Service
	if mgr != nil {
		svc = rancher.NewService(mgr, store.New())
	}
	return ClusterDetailModel{
		width: 80, height: 24,
		mgr: mgr, svc: svc,
		podTarget: "local", podTargetLabel: "local",
	}
}

// SetCluster points the screen at a deployer cluster, tearing down any live
// watches from the previous cluster and clearing prior state.
func (m *ClusterDetailModel) SetCluster(name string) {
	if m.svc != nil {
		m.svc.StopAll()
	}
	m.cluster = name
	m.server = ""
	m.info = clusterInfo{}
	m.downstream = nil
	m.cursor = 0
	m.podTarget = "local"
	m.podTargetLabel = "local"
	m.pods = nil
	m.status = ""
	m.loaded = false
}

// SetSize updates dimensions.
func (m *ClusterDetailModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init loads the cluster, connects, and starts the live pods stream.
func (m ClusterDetailModel) Init() tea.Cmd {
	return tea.Batch(m.loadCmd(), m.waitChanges())
}

func (m ClusterDetailModel) loadCmd() tea.Cmd {
	mgr := m.mgr
	svc := m.svc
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
		if mgr == nil || svc == nil {
			return clusterDetailLoadedMsg{info: info, note: "connection manager unavailable"}
		}
		if !cc.Rancher.Deploy || cc.RancherURL == "" {
			return clusterDetailLoadedMsg{info: info, note: "Rancher is not deployed on this cluster"}
		}
		if cc.Rancher.BootstrapPassword == "" {
			return clusterDetailLoadedMsg{info: info, note: "no bootstrap password stored — cannot auto-connect"}
		}

		ctx := context.Background()
		token, err := rancher.HeadlessToken(ctx, rancher.ConnectOptions{
			URL:      cc.RancherURL,
			Username: "admin",
			Password: cc.Rancher.BootstrapPassword,
			Insecure: true,
		})
		if err != nil {
			return clusterDetailLoadedMsg{info: info, err: fmt.Errorf("connect: %w", err)}
		}

		// Prefer verifying TLS with the server's own CA; fall back to insecure.
		meta := rancher.ServerMeta{Name: name, URL: cc.RancherURL}
		if ca, err := rancher.FetchCACert(ctx, cc.RancherURL, true); err == nil && ca != "" {
			meta.CACert = ca
		} else {
			meta.Insecure = true
		}

		conn, err := mgr.Connect(ctx, meta, token)
		if err != nil {
			return clusterDetailLoadedMsg{info: info, err: fmt.Errorf("register: %w", err)}
		}

		// Downstream clusters via the Norman management API.
		col, err := conn.V3.List(ctx, apiv3.TypeCluster, transport.ListOptions{})
		if err != nil {
			note := ""
			if transport.IsUnauthorized(err) {
				note = "not authorized (token may have expired)"
			}
			return clusterDetailLoadedMsg{info: info, server: name, note: note, err: err}
		}

		// Start the live pods stream for the local management cluster.
		_ = svc.Watch(ctx, name, "local", v1.TypePod)

		return clusterDetailLoadedMsg{info: info, server: name, downstream: parseDownstreamV3(col)}
	}
}

// waitChanges blocks on the store's change signal and asks the screen to refresh
// its pods; it is re-issued after each change to keep the view live.
func (m ClusterDetailModel) waitChanges() tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		if svc == nil {
			return nil
		}
		<-svc.Changes()
		return podsChangedMsg{}
	}
}

// watchCmd starts (idempotently) a live pods watch for a cluster id.
func (m ClusterDetailModel) watchCmd(clusterID string) tea.Cmd {
	svc := m.svc
	server := m.server
	return func() tea.Msg {
		if svc != nil && server != "" {
			_ = svc.Watch(context.Background(), server, clusterID, v1.TypePod)
		}
		return podsChangedMsg{}
	}
}

// refreshPods reloads the pods table from the store for the current target.
func (m *ClusterDetailModel) refreshPods() {
	if m.svc == nil || m.server == "" {
		return
	}
	snap := m.svc.Snapshot(store.Key{Server: m.server, Cluster: m.podTarget, Type: v1.TypePod})
	rows := make([]podRow, 0, len(snap))
	for _, r := range snap {
		rows = append(rows, podRowFrom(r))
	}
	m.pods = rows
}

// podRowFrom projects a Steve pod resource into a display row.
func podRowFrom(r v1.Resource) podRow {
	status := ""
	if r.Metadata.State != nil {
		status = r.Metadata.State.Name
	}
	var p struct {
		Spec struct {
			NodeName string `json:"nodeName"`
		} `json:"spec"`
	}
	_ = r.Into(&p)
	return podRow{Namespace: r.Metadata.Namespace, Name: r.Metadata.Name, Status: status, Node: p.Spec.NodeName}
}

// Update handles load results, navigation and live refresh.
func (m ClusterDetailModel) Update(msg tea.Msg) (ClusterDetailModel, tea.Cmd) {
	switch msg := msg.(type) {
	case clusterDetailLoadedMsg:
		m.loaded = true
		m.info = msg.info
		m.downstream = msg.downstream
		m.server = msg.server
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
		m.refreshPods()
		return m, nil

	case podsChangedMsg:
		m.refreshPods()
		return m, m.waitChanges()

	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.cursor = wrapNext(m.cursor, len(m.downstream))
		case "k", "up":
			m.cursor = wrapPrev(m.cursor, len(m.downstream))
		case "enter":
			// Show the selected downstream cluster's pods, live.
			if m.server != "" && m.cursor < len(m.downstream) {
				d := m.downstream[m.cursor]
				m.podTarget = d.ID
				m.podTargetLabel = d.Name
				m.refreshPods()
				return m, tea.Batch(m.watchCmd(d.ID), m.waitChanges())
			}
		case "p":
			// Back to the local management cluster's pods; stop the downstream stream.
			if m.server != "" && m.podTarget != "local" {
				m.svc.StopWatch(store.Key{Server: m.server, Cluster: m.podTarget, Type: v1.TypePod})
				m.podTarget = "local"
				m.podTargetLabel = "local"
				m.refreshPods()
			}
		case "r":
			m.status = "refreshing…"
			return m, m.loadCmd()
		}
	}
	return m, nil
}

// parseDownstreamV3 reads the clusters a Rancher manages from Norman /v3/cluster.
func parseDownstreamV3(col *apiv3.Collection) []downstreamRow {
	if col == nil {
		return nil
	}
	rows := make([]downstreamRow, 0, len(col.Data))
	for _, r := range col.Data {
		var c struct {
			State   string `json:"state"`
			Version struct {
				GitVersion string `json:"gitVersion"`
			} `json:"version"`
		}
		_ = r.Into(&c)
		name := r.Name
		if name == "" {
			name = r.ID
		}
		rows = append(rows, downstreamRow{ID: r.ID, Name: name, Ready: orDash(c.State), Version: c.Version.GitVersion})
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

	// Live pods panel for the current target cluster.
	b = append(b, "", lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true).
		Render(fmt.Sprintf("Pods — %s (%d, live)", m.podTargetLabel, len(m.pods))))
	if len(m.pods) == 0 {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("  (none yet)"))
	}
	shown := m.pods
	if len(shown) > maxPodRows {
		shown = shown[:maxPodRows]
	}
	for _, p := range shown {
		b = append(b, rowStyle.Render(fmt.Sprintf("  %-20s %-32s %-10s %s", p.Namespace, p.Name, orDash(p.Status), p.Node)))
	}
	if len(m.pods) > maxPodRows {
		b = append(b, lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf("  … %d more", len(m.pods)-maxPodRows)))
	}

	if m.status != "" {
		b = append(b, "", lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).Render("j/k move · enter: downstream pods · p: local pods · r refresh · esc back"))

	return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
