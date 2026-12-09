package views

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Felipalds/rancher-tui/internal/rancher"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// clusterSummary is the handful of fields the detail header shows, read from
// `get cluster local`.
type clusterSummary struct {
	ID          string
	DisplayName string
	Version     string
	Ready       string
}

// podRow is one row of the cattle-system pods table.
type podRow struct {
	Name  string
	Ready string
	Phase string
}

// clusterDetailLoadedMsg carries the loaded cluster summary and pods.
type clusterDetailLoadedMsg struct {
	summary clusterSummary
	pods    []podRow
	err     error
}

// ClusterDetailModel is the k9s/neovim-style screen for a Rancher's local
// (management) cluster: a summary plus the cattle-system pods. Logs/shell/
// port-forward (keys l/s/f) and the full kind browser are reserved for #43/#44.
type ClusterDetailModel struct {
	width, height int
	client        *rancher.Client
	server        string
	summary       clusterSummary
	pods          []podRow
	cursor        int
	status        string
	loaded        bool
}

// NewClusterDetailModel builds the model with a rancher-cli client.
func NewClusterDetailModel() ClusterDetailModel {
	c, _ := rancher.New(rancher.Options{})
	return ClusterDetailModel{width: 80, height: 24, client: c}
}

// SetServer points the screen at a Rancher and clears prior state.
func (m *ClusterDetailModel) SetServer(server string) {
	m.server = server
	m.summary = clusterSummary{}
	m.pods = nil
	m.cursor = 0
	m.status = ""
	m.loaded = false
}

// SetSize updates dimensions.
func (m *ClusterDetailModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init loads the local cluster summary and cattle-system pods.
func (m ClusterDetailModel) Init() tea.Cmd { return m.loadCmd() }

func (m ClusterDetailModel) loadCmd() tea.Cmd {
	client := m.client
	server := m.server
	return func() tea.Msg {
		if client == nil || server == "" {
			return clusterDetailLoadedMsg{err: fmt.Errorf("no active Rancher")}
		}
		var sum clusterSummary
		env, err := client.Get(context.Background(), rancher.Target{Server: server}, "cluster", "local")
		if err == nil {
			sum = parseClusterSummary(env.Data)
		}
		var pods []podRow
		penv, perr := client.Get(context.Background(),
			rancher.Target{Server: server, Cluster: "local", Namespace: "cattle-system"}, "pods")
		if perr == nil {
			pods = parsePods(penv.Data)
		}
		if err == nil {
			err = perr
		}
		return clusterDetailLoadedMsg{summary: sum, pods: pods, err: err}
	}
}

// Update handles load results, navigation, refresh and the reserved action keys.
func (m ClusterDetailModel) Update(msg tea.Msg) (ClusterDetailModel, tea.Cmd) {
	switch msg := msg.(type) {
	case clusterDetailLoadedMsg:
		m.loaded = true
		m.summary = msg.summary
		m.pods = msg.pods
		if m.cursor >= len(m.pods) {
			m.cursor = 0
		}
		if msg.err != nil {
			m.status = "load: " + msg.err.Error()
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.cursor = wrapNext(m.cursor, len(m.pods))
		case "k", "up":
			m.cursor = wrapPrev(m.cursor, len(m.pods))
		case "r":
			m.status = ""
			return m, m.loadCmd()
		case "l":
			m.status = "pod logs — coming soon (#43)"
		case "s":
			m.status = "shell/exec — coming soon (#44)"
		case "f":
			m.status = "port-forward — coming soon (#44)"
		}
	}
	return m, nil
}

// parseClusterSummary reads the summary from a `get cluster local` payload, which
// may be the object or a single-item list.
func parseClusterSummary(data json.RawMessage) clusterSummary {
	type k8sCluster struct {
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
	toSummary := func(c k8sCluster) clusterSummary {
		s := clusterSummary{ID: c.Metadata.Name, DisplayName: c.Spec.DisplayName, Version: c.Status.Version.GitVersion}
		for _, cond := range c.Status.Conditions {
			if cond.Type == "Ready" {
				s.Ready = cond.Status
			}
		}
		return s
	}
	var obj k8sCluster
	if err := json.Unmarshal(data, &obj); err == nil && obj.Metadata.Name != "" {
		return toSummary(obj)
	}
	var arr []k8sCluster
	if err := json.Unmarshal(data, &arr); err == nil && len(arr) > 0 {
		return toSummary(arr[0])
	}
	return clusterSummary{}
}

// parsePods reads the cattle-system pods list.
func parsePods(data json.RawMessage) []podRow {
	var items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Status struct {
			Phase             string `json:"phase"`
			ContainerStatuses []struct {
				Ready bool `json:"ready"`
			} `json:"containerStatuses"`
		} `json:"status"`
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil
	}
	rows := make([]podRow, 0, len(items))
	for _, p := range items {
		ready := 0
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Ready {
				ready++
			}
		}
		rows = append(rows, podRow{
			Name:  p.Metadata.Name,
			Ready: fmt.Sprintf("%d/%d", ready, len(p.Status.ContainerStatuses)),
			Phase: p.Status.Phase,
		})
	}
	return rows
}

// View renders the cluster detail screen.
func (m ClusterDetailModel) View() string {
	title := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Bold(true).
		Render(fmt.Sprintf("Rancher: %s  ›  cluster: local", m.server))

	var b []string
	b = append(b, title, "")

	if !m.loaded {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("Loading…"))
		return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
	}

	label := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	val := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	summary := lipgloss.JoinVertical(lipgloss.Left,
		label.Render("display name  ")+val.Render(orDash(m.summary.DisplayName)),
		label.Render("k8s version   ")+val.Render(orDash(m.summary.Version)),
		label.Render("ready         ")+val.Render(orDash(m.summary.Ready)),
	)
	b = append(b, summary, "")

	b = append(b, lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true).
		Render(fmt.Sprintf("Pods — cattle-system (%d)", len(m.pods))))

	if len(m.pods) == 0 {
		b = append(b, lipgloss.NewStyle().Faint(true).Render("  (none)"))
	}
	rowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	selStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("236")).Background(lipgloss.Color("86")).Bold(true)
	for i, p := range m.pods {
		line := fmt.Sprintf("%-40s %-6s %s", p.Name, p.Ready, p.Phase)
		if i == m.cursor {
			b = append(b, selStyle.Render("▶ "+line))
		} else {
			b = append(b, rowStyle.Render("  "+line))
		}
	}

	if m.status != "" {
		b = append(b, "", lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).
		Render("j/k move · r refresh · l logs (soon) · s shell (soon) · f port-forward (soon) · esc back"))

	return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(lipgloss.JoinVertical(lipgloss.Left, b...))
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
