package views

import (
	"fmt"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/credentials"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// SavedClustersListModel lists reusable saved clusters and deploys them in one
// click. Unlike profiles (partial AWS infra config), a saved cluster is a full
// configuration; selecting one deploys a fresh cluster with an auto-unique name.
type SavedClustersListModel struct {
	table  table.Model
	width  int
	height int
	saved  *config.SavedClustersConfig
	names  []string
	status string
}

// NewSavedClustersListModel creates the saved-clusters list view.
func NewSavedClustersListModel() SavedClustersListModel {
	columns := []table.Column{
		{Title: "Name", Width: 18},
		{Title: "Provider", Width: 10},
		{Title: "Distro", Width: 10},
		{Title: "Nodes", Width: 6},
		{Title: "Region", Width: 14},
		{Title: "Credential", Width: 16},
	}

	t := table.New(
		table.WithColumns(columns),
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

	return SavedClustersListModel{table: t, width: 80, height: 20}
}

// Init loads the saved clusters.
func (m SavedClustersListModel) Init() tea.Cmd {
	return m.loadSaved()
}

// SetSize updates the table dimensions.
func (m *SavedClustersListModel) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.table.SetHeight(height - 4)
	m.table.SetWidth(width - 4)
}

// Update handles messages.
func (m SavedClustersListModel) Update(msg tea.Msg) (SavedClustersListModel, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			// Deploy the selected saved cluster with an auto-unique name.
			if name := m.selectedName(); name != "" {
				m.status = fmt.Sprintf("Deploying %q…", name)
				return m, deploySavedClusterCmd(name)
			}

		case "e":
			// Open the create form prefilled with this saved cluster for editing.
			if name := m.selectedName(); name != "" {
				return m, func() tea.Msg {
					return StateChangeMsg{NewState: StateCreateForm, Data: name}
				}
			}

		case "d", "x":
			if name := m.selectedName(); name != "" {
				return m, m.deleteSaved(name)
			}

		case "esc":
			return m, func() tea.Msg { return StateChangeMsg{NewState: StateDashboard} }
		}

	case savedClustersLoadedMsg:
		m.saved = msg.saved
		m.names = msg.names
		m.updateTable()
		return m, nil

	case savedClusterDeletedMsg:
		return m, m.loadSaved()

	case savedClusterDeployedMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Deploy failed: %v", msg.err)
			return m, nil
		}
		// Deployment started — jump to the cluster list to watch it.
		return m, func() tea.Msg { return StateChangeMsg{NewState: StateClusterList} }
	}

	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// selectedName returns the saved cluster under the cursor, or "".
func (m SavedClustersListModel) selectedName() string {
	if len(m.names) == 0 {
		return ""
	}
	row := m.table.Cursor()
	if row < 0 || row >= len(m.names) {
		return ""
	}
	return m.names[row]
}

// View renders the saved clusters list.
func (m SavedClustersListModel) View() string {
	if m.saved == nil || len(m.names) == 0 {
		return m.emptyState()
	}

	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).
		MarginBottom(1).Render("Saved Clusters")

	hint := lipgloss.NewStyle().Faint(true).
		Render("enter: deploy (one click) • e: edit • d: delete • esc: back")

	body := title + "\n" + baseStyle.Render(m.table.View()) + "\n" + hint
	if m.status != "" {
		body += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render(m.status)
	}
	return body
}

// emptyState shows guidance when there are no saved clusters yet.
func (m SavedClustersListModel) emptyState() string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Width(m.width).Height(m.height).
		Align(lipgloss.Center, lipgloss.Center).
		Render("No saved clusters yet.\n\nIn Create Cluster, use \"Apply & Save\" to store a cluster here for one-click deploys.")
}

// updateTable refreshes the rows from the loaded saved clusters.
func (m *SavedClustersListModel) updateTable() {
	rows := []table.Row{}
	for _, name := range m.names {
		sc, err := m.saved.GetSavedCluster(name)
		if err != nil || sc.Config == nil {
			continue
		}
		region := "-"
		if r, ok := sc.Config.Provider.Config["region"].(string); ok && r != "" {
			region = r
		}
		cred := sc.CredentialName
		if cred == "" {
			cred = "-"
		}
		rows = append(rows, table.Row{
			name,
			sc.Config.Provider.Type,
			sc.Config.Kubernetes.Distribution,
			fmt.Sprintf("%d", sc.Config.Cluster.InstanceCount),
			region,
			cred,
		})
	}
	m.table.SetRows(rows)
}

// loadSaved loads saved-clusters.yaml.
func (m SavedClustersListModel) loadSaved() tea.Cmd {
	return func() tea.Msg {
		saved, err := config.LoadSavedClusters("saved-clusters.yaml")
		if err != nil {
			return savedClustersLoadedMsg{
				saved: &config.SavedClustersConfig{SavedClusters: map[string]*config.SavedCluster{}},
				names: []string{},
			}
		}
		return savedClustersLoadedMsg{saved: saved, names: saved.ListSavedClusters()}
	}
}

// deleteSaved removes a saved cluster and persists the change.
func (m SavedClustersListModel) deleteSaved(name string) tea.Cmd {
	return func() tea.Msg {
		saved, err := config.LoadSavedClusters("saved-clusters.yaml")
		if err != nil {
			return savedClusterDeletedMsg{err: err}
		}
		if err := saved.DeleteSavedCluster(name); err != nil {
			return savedClusterDeletedMsg{err: err}
		}
		if err := saved.Save("saved-clusters.yaml"); err != nil {
			return savedClusterDeletedMsg{err: err}
		}
		return savedClusterDeletedMsg{name: name}
	}
}

// deploySavedClusterCmd resolves a saved cluster's credential, clones its config
// with a fresh unique name, persists it and launches deployment in the background.
func deploySavedClusterCmd(savedName string) tea.Cmd {
	return func() tea.Msg {
		saved, err := config.LoadSavedClusters("saved-clusters.yaml")
		if err != nil {
			return savedClusterDeployedMsg{err: err}
		}
		sc, err := saved.GetSavedCluster(savedName)
		if err != nil {
			return savedClusterDeployedMsg{err: err}
		}
		if sc.Config == nil {
			return savedClusterDeployedMsg{err: fmt.Errorf("saved cluster %q has no config", savedName)}
		}

		// Resolve the referenced credential into live auth at deploy time.
		var auth map[string]interface{}
		if sc.CredentialName != "" {
			creds, err := credentials.LoadCredentials("cloud-credentials.yaml")
			if err != nil {
				return savedClusterDeployedMsg{err: fmt.Errorf("failed to load credentials: %w", err)}
			}
			awsCred, err := creds.GetAWSCredential(sc.CredentialName)
			if err != nil {
				return savedClusterDeployedMsg{err: fmt.Errorf("saved credential %q not found — recreate it in Credentials: %w", sc.CredentialName, err)}
			}
			auth, err = awsCred.ProviderAuth()
			if err != nil {
				return savedClusterDeployedMsg{err: fmt.Errorf("saved credential %q: %w", sc.CredentialName, err)}
			}
		}

		cluster := cloneClusterForDeploy(sc.Config, auth)

		// Allocate the auto-unique name and add the cluster in a single locked
		// transaction, so two concurrent one-click deploys can't pick the same
		// name off the same snapshot and collide.
		var name string
		if err := config.Mutate("config.yaml", func(clusters *config.ClustersConfig) {
			name = config.UniqueClusterName(sc.Name, clusters.ListClusters())
			clusters.AddCluster(name, cluster)
		}); err != nil {
			return savedClusterDeployedMsg{err: err}
		}

		go deployCluster(name, cluster)
		return savedClusterDeployedMsg{name: name}
	}
}

// cloneClusterForDeploy copies a saved (secret-free) ClusterConfig, injecting the
// resolved credential auth and marking it for deployment, without mutating src.
func cloneClusterForDeploy(src *config.ClusterConfig, auth map[string]interface{}) *config.ClusterConfig {
	clone := *src

	providerConfig := make(map[string]interface{}, len(src.Provider.Config)+2)
	for k, v := range src.Provider.Config {
		if k == "access_key" || k == "secret_key" || k == "profile" {
			continue
		}
		providerConfig[k] = v
	}
	for k, v := range auth {
		providerConfig[k] = v
	}
	clone.Provider.Config = providerConfig

	kubeConfig := make(map[string]interface{}, len(src.Kubernetes.Config))
	for k, v := range src.Kubernetes.Config {
		kubeConfig[k] = v
	}
	clone.Kubernetes.Config = kubeConfig

	clone.Status = "creating"
	return &clone
}

// Message types
type savedClustersLoadedMsg struct {
	saved *config.SavedClustersConfig
	names []string
}

type savedClusterDeletedMsg struct {
	name string
	err  error
}

type savedClusterDeployedMsg struct {
	name string
	err  error
}
