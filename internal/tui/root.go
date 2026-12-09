package tui

import (
	"fmt"

	"github.com/Felipalds/rancher-tui/internal/tui/views"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// focusable panes for the Ctrl+B pane switcher.
const (
	paneContent = iota
	paneTree
)

// RootModel is the main state machine that routes between different views
type RootModel struct {
	state           views.AppState
	width           int
	height          int
	header          HeaderModel
	footer          FooterModel
	help            HelpModel
	dashboard       views.DashboardModel
	clusterList     views.ClusterListModel
	createForm      views.CreateFormModel
	deleteModal     views.DeleteModalModel
	credentialsList views.CredentialsListModel
	credentialsForm views.CredentialsFormModel
	profilesList    views.ProfilesListModel
	profilesForm    views.ProfilesFormModel
	amisList        views.AMIsListModel
	amisForm        views.AMIsFormModel
	upgradeForm     views.UpgradeFormModel
	savedClusters   views.SavedClustersListModel
	serversList     views.ServersListModel
	serverLogin     views.ServerLoginModel
	clusterDetail   views.ClusterDetailModel
	ready           bool

	// Explorer tree + pane focus (nvim-style).
	clusterTree       views.ClusterTreeModel
	treeVisible       bool
	focusPane         int
	leaderPending     bool // space pressed, waiting for the next leader key
	paneSelectPending bool // ctrl+b pressed, waiting for a direction key
}

// NewRootModel creates a new root model with initial state
func NewRootModel() RootModel {
	return RootModel{
		state:           views.StateDashboard,
		width:           80,
		height:          24,
		header:          NewHeaderModel(),
		footer:          NewFooterModel(),
		help:            NewHelpModel(),
		dashboard:       views.NewDashboardModel(),
		clusterList:     views.NewClusterListModel(),
		createForm:      views.NewCreateFormModel(),
		deleteModal:     views.NewDeleteModalModel(),
		credentialsList: views.NewCredentialsListModel(),
		credentialsForm: views.NewCredentialsFormModel(),
		profilesList:    views.NewProfilesListModel(),
		profilesForm:    views.NewProfilesFormModel(),
		amisList:        views.NewAMIsListModel(),
		amisForm:        views.NewAMIsFormModel(),
		upgradeForm:     views.NewUpgradeFormModel(),
		savedClusters:   views.NewSavedClustersListModel(),
		serversList:     views.NewServersListModel(),
		serverLogin:     views.NewServerLoginModel(),
		clusterDetail:   views.NewClusterDetailModel(),
		clusterTree:     views.NewClusterTreeModel(),
		focusPane:       paneContent,
		ready:           false,
	}
}

// NewRootModelForCreate builds the root model opening directly on the create
// form, so the `create` CLI subcommand lands the user on cluster creation in the
// modern TUI instead of the dashboard.
func NewRootModelForCreate() RootModel {
	m := NewRootModel()
	m.state = views.StateCreateForm
	return m
}

// Init initializes the root model
func (m RootModel) Init() tea.Cmd {
	// When launched straight into the create form, seed its data (credentials,
	// profiles, AMIs) via the form's own Init. This is a subset of the
	// dashboard→create transition setup (root.go StateChangeMsg handler): a fresh
	// model is already edit-clear, so ClearEdit is not needed here.
	if m.state == views.StateCreateForm {
		return tea.Batch(
			m.clusterList.Init(),
			m.createForm.Init(),
		)
	}
	return tea.Batch(
		m.dashboard.Init(),
		m.clusterList.Init(),
	)
}

// Update handles all messages and routes them appropriately
func (m RootModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true

		// Only the full-width chrome needs the terminal size here; content panes
		// are sized authoritatively in View() from the measured header/footer, so
		// there are no layout guesses to keep in sync.
		m.header.SetWidth(m.width)
		m.footer.SetWidth(m.width)
		m.footer.SetHeight(m.height)

		return m, nil

	case tea.KeyMsg:
		key := msg.String()

		// ctrl+c always quits.
		if key == "ctrl+c" {
			return m, tea.Quit
		}

		// While the help overlay is open it owns the keyboard.
		if m.help.IsVisible() {
			if key == "?" || key == "esc" {
				m.help.Toggle()
				return m, nil
			}
			m.help, cmd = m.help.Update(msg)
			return m, cmd
		}

		// When the cluster-list log pager is open it owns the keyboard (neovim-style
		// copy mode): route every key to it until it closes, so j/k, gg/G, V and
		// y/Y aren't intercepted by the list/global bindings.
		if m.state == views.StateClusterList {
			if _, showing := m.clusterList.GetSelectedCluster(); showing {
				m.clusterList, cmd = m.clusterList.Update(msg)
				return m, cmd
			}
		}

		// Leader (space) sequence: space then 'e' toggles the explorer tree.
		if m.leaderPending {
			m.leaderPending = false
			if key == "e" {
				cmd = m.toggleTree()
				return m, cmd
			}
			if key == "t" {
				// <leader>t opens the deploy log pager for the selected cluster.
				if m.state == views.StateClusterList {
					m.clusterList.OpenLogsAtCursor()
				}
				return m, nil
			}
			if key == "esc" {
				return m, nil
			}
			// Unknown leader key: ignore and swallow.
			return m, nil
		}

		// Pane-select (ctrl+b) then a direction key moves focus between panes.
		if m.paneSelectPending {
			m.paneSelectPending = false
			switch key {
			case "h", "left", "k", "up":
				if m.treeVisible {
					m.setFocus(paneTree)
				}
			case "l", "right", "j", "down":
				m.setFocus(paneContent)
			}
			return m, nil
		}

		// Enter pane-select mode.
		if key == "ctrl+b" {
			m.paneSelectPending = true
			return m, nil
		}

		// Start a leader sequence (only where space isn't needed for text input).
		if (key == " " || key == "space") && m.canUseLeader() {
			m.leaderPending = true
			return m, nil
		}

		// Global keybindings.
		switch key {
		case "q":
			// Quit from the home screens (dashboard and cluster list), but not
			// when the tree pane has focus (let it be a normal key there).
			if m.focusPane == paneContent &&
				(m.state == views.StateDashboard || m.state == views.StateClusterList) {
				return m, tea.Quit
			}

		case "?":
			m.help.Toggle()
			return m, nil

		case "esc":
			// Close help if open.
			if m.help.IsVisible() {
				m.help.Toggle()
				return m, nil
			}
			// Return focus to the main pane if the tree holds it.
			if m.focusPane == paneTree {
				m.setFocus(paneContent)
				return m, nil
			}
			// Otherwise, navigate back to the dashboard home screen.
			if m.state != views.StateDashboard {
				m.state = views.StateDashboard
				return m, m.dashboard.Init()
			}
		}

		// Route keys to the focused pane.
		if m.treeVisible && m.focusPane == paneTree {
			m.clusterTree, cmd = m.clusterTree.Update(msg)
			return m, cmd
		}
		return m.routeUpdate(msg)

	case views.StateChangeMsg:
		// Handle state changes from child views
		m.state = msg.NewState

		// Initialize the new view
		switch msg.NewState {
		case views.StateDashboard:
			return m, m.dashboard.Init()
		case views.StateCreateForm:
			// A saved-cluster name in Data opens the form prefilled for editing.
			if name, ok := msg.Data.(string); ok && name != "" {
				return m, m.createForm.BeginEditSavedCluster(name)
			}
			m.createForm.ClearEdit()
			return m, m.createForm.Init()
		case views.StateDeleteConfirm:
			m.deleteModal.SetCluster(msg.Data.(string))
			return m, nil
		case views.StateClusterList:
			return m, m.clusterList.Init()
		case views.StateCredentialsList:
			return m, m.credentialsList.Init()
		case views.StateCredentialsForm:
			if msg.Data != nil {
				// Check if it's a signal to return to create form
				if str, ok := msg.Data.(string); ok {
					if str == "return_to_create" {
						m.credentialsForm.SetReturnTo(views.StateCreateForm)
						return m, m.credentialsForm.Init()
					} else if str != "credential_saved" {
						// Edit existing credential
						return m, m.credentialsForm.SetEditMode(str)
					}
				}
			}
			// Create new credential
			return m, m.credentialsForm.Init()
		case views.StateProfilesList:
			return m, m.profilesList.Init()
		case views.StateProfilesForm:
			if msg.Data != nil {
				if profileName, ok := msg.Data.(string); ok {
					// Edit existing profile
					return m, m.profilesForm.SetEditMode(profileName)
				}
			}
			// Create new profile
			return m, m.profilesForm.Init()
		case views.StateAMIsList:
			return m, m.amisList.Init()
		case views.StateAMIsForm:
			if msg.Data != nil {
				if key, ok := msg.Data.(string); ok && key != "" {
					// Edit existing entry
					return m, m.amisForm.SetEditMode(key)
				}
			}
			// Create new entry (View sizes it from the measured content area).
			m.amisForm = views.NewAMIsFormModel()
			return m, m.amisForm.Init()
		case views.StateUpgradeForm:
			if msg.Data != nil {
				if clusterName, ok := msg.Data.(string); ok {
					return m, m.upgradeForm.SetCluster(clusterName)
				}
			}
			return m, nil
		case views.StateSavedClustersList:
			return m, m.savedClusters.Init()
		case views.StateServersList:
			return m, m.serversList.Init()
		case views.StateServerLogin:
			mode := views.LoginModeToken
			if md, ok := msg.Data.(views.LoginMode); ok {
				mode = md
			}
			m.serverLogin.Reset()
			m.serverLogin.SetMode(mode)
			return m, m.serverLogin.Init()
		case views.StateClusterDetails:
			if server, ok := msg.Data.(string); ok {
				m.clusterDetail.SetServer(server)
			}
			return m, m.clusterDetail.Init()
		}
		return m, nil

	case views.ClusterDeletedMsg:
		// Refresh cluster list after deletion
		m.state = views.StateClusterList
		return m, m.clusterList.Init()

	case views.OpenClusterLogsMsg:
		// Open a cluster's logs from the explorer tree.
		m.state = views.StateClusterList
		m.setFocus(paneContent)
		m.clusterList.ShowLogsFor(msg.ClusterName)
		return m, m.clusterList.Init()
	}

	// Non-key messages: keep the explorer tree live (its own refresh tick +
	// cluster reloads) while it is visible, in addition to the active view.
	var treeCmd tea.Cmd
	if m.treeVisible {
		m.clusterTree, treeCmd = m.clusterTree.Update(msg)
	}
	m, cmd = m.routeUpdateModel(msg)
	return m, tea.Batch(cmd, treeCmd)
}

// routeUpdateModel is routeUpdate returning the concrete RootModel so the caller
// can keep mutating it (used on the non-key message path).
func (m RootModel) routeUpdateModel(msg tea.Msg) (RootModel, tea.Cmd) {
	model, cmd := m.routeUpdate(msg)
	return model.(RootModel), cmd
}

// canUseLeader reports whether the space key can act as the leader in the current
// state. Disabled in text-input views so space still types normally.
func (m RootModel) canUseLeader() bool {
	switch m.state {
	case views.StateCreateForm, views.StateCredentialsForm, views.StateProfilesForm,
		views.StateAMIsForm, views.StateUpgradeForm, views.StateDeleteConfirm,
		views.StateServerLogin:
		return false
	default:
		return true
	}
}

// toggleTree shows/hides the explorer pane, returning its Init cmd when opened.
func (m *RootModel) toggleTree() tea.Cmd {
	m.treeVisible = !m.treeVisible
	if m.treeVisible {
		m.setFocus(paneTree)
		return m.clusterTree.Init()
	}
	m.setFocus(paneContent)
	return nil
}

// setFocus moves pane focus and updates the tree's focused flag.
func (m *RootModel) setFocus(pane int) {
	m.focusPane = pane
	m.clusterTree.SetFocused(pane == paneTree)
}

// routeUpdate routes messages to the active view
func (m RootModel) routeUpdate(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch m.state {
	case views.StateDashboard:
		m.dashboard, cmd = m.dashboard.Update(msg)
	case views.StateClusterList:
		m.clusterList, cmd = m.clusterList.Update(msg)
	case views.StateCreateForm:
		m.createForm, cmd = m.createForm.Update(msg)
	case views.StateDeleteConfirm:
		m.deleteModal, cmd = m.deleteModal.Update(msg)
	case views.StateCredentialsList:
		m.credentialsList, cmd = m.credentialsList.Update(msg)
	case views.StateCredentialsForm:
		m.credentialsForm, cmd = m.credentialsForm.Update(msg)
	case views.StateProfilesList:
		m.profilesList, cmd = m.profilesList.Update(msg)
	case views.StateProfilesForm:
		m.profilesForm, cmd = m.profilesForm.Update(msg)
	case views.StateAMIsList:
		m.amisList, cmd = m.amisList.Update(msg)
	case views.StateAMIsForm:
		m.amisForm, cmd = m.amisForm.Update(msg)
	case views.StateUpgradeForm:
		m.upgradeForm, cmd = m.upgradeForm.Update(msg)
	case views.StateSavedClustersList:
		m.savedClusters, cmd = m.savedClusters.Update(msg)
	case views.StateServersList:
		m.serversList, cmd = m.serversList.Update(msg)
	case views.StateServerLogin:
		m.serverLogin, cmd = m.serverLogin.Update(msg)
	case views.StateClusterDetails:
		m.clusterDetail, cmd = m.clusterDetail.Update(msg)
	}

	return m, cmd
}

// View renders the entire application.
//
// Layout is measurement-driven: the header and footer are rendered first and
// measured with lipgloss.Height, the content pane gets exactly the rows and
// columns that remain, and the assembled frame is clamped to the terminal so it
// can never overflow in either dimension. There are no hardcoded height guesses.
func (m RootModel) View() string {
	if !m.ready {
		return "Initializing..."
	}

	// Show help overlay if visible.
	if m.help.IsVisible() {
		return m.help.View()
	}

	header := m.header.View()

	// The content pane spans the full width, or shrinks to sit beside the
	// explorer tree's fixed-width column when it is docked.
	contentWidth := m.width
	if m.treeVisible {
		contentWidth = m.width - views.TreeWidth
		if contentWidth < 20 {
			contentWidth = 20
		}
	}

	// Rows left for the content + footer after the header's measured height.
	bodyHeight := m.height - lipgloss.Height(header)
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	content, footer := m.renderBody(contentWidth, bodyHeight)

	// Dock the explorer tree in a left column, matched to the content height.
	if m.treeVisible {
		m.clusterTree.SetSize(views.TreeWidth, lipgloss.Height(content))
		content = lipgloss.JoinHorizontal(lipgloss.Top, m.clusterTree.View(), content)
	}

	frame := lipgloss.JoinVertical(lipgloss.Left, header, content, footer)

	// Final safety clamp: never exceed the terminal in either dimension.
	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(frame)
}

// renderBody renders the content pane and the footer for the current state,
// fitting them into bodyHeight rows. The footer (or log panel) is rendered and
// measured first so the content pane receives exactly the remaining rows.
func (m RootModel) renderBody(width, bodyHeight int) (content, footer string) {
	// The cluster-list log pager replaces the footer with a log panel sized to a
	// proportion (~1/3) of the terminal height, and shrinks the list above it.
	if m.state == views.StateClusterList {
		if _, showLogs := m.clusterList.GetSelectedCluster(); showLogs {
			logPanelHeight := m.height / 3
			if logPanelHeight < 6 {
				logPanelHeight = 6
			}
			if logPanelHeight > bodyHeight-3 {
				logPanelHeight = bodyHeight - 3
			}
			if logPanelHeight < 3 {
				logPanelHeight = 3
			}
			// Panel content lines = panel height minus border (1) and title (1).
			logLines := logPanelHeight - 2
			if logLines < 3 {
				logLines = 3
			}
			m.clusterList.SetLogHeight(logLines)
			footer = m.clusterList.LogPanelView(m.width, logPanelHeight)

			listHeight := bodyHeight - lipgloss.Height(footer)
			if listHeight < 3 {
				listHeight = 3
			}
			m.clusterList.SetSize(width, listHeight)
			return m.clusterList.View(), footer
		}
	}

	// Standard case: render the footer, measure it, give the rest to the content.
	footer = m.footerForState()
	contentHeight := bodyHeight - lipgloss.Height(footer)
	if contentHeight < 1 {
		contentHeight = 1
	}
	return m.contentForState(width, contentHeight), footer
}

// footerForState renders the full-width footer bar for the current state.
func (m RootModel) footerForState() string {
	if m.state == views.StateClusterList {
		return m.footer.ViewForStateWithError(m.state, m.clusterList.GetCursorClusterError())
	}
	return m.footer.ViewForState(m.state)
}

// contentForState sizes the active view to the given content area and renders it.
func (m RootModel) contentForState(width, height int) string {
	switch m.state {
	case views.StateDashboard:
		m.dashboard.SetSize(width, height)
		return m.dashboard.View()
	case views.StateClusterList:
		m.clusterList.SetSize(width, height)
		return m.clusterList.View()
	case views.StateCreateForm:
		m.createForm.SetSize(width, height)
		return m.createForm.View()
	case views.StateDeleteConfirm:
		// Cluster list in the background with the confirm modal centered over it.
		// The modal must be sized to the real content area or lipgloss.Place
		// centers it within its default 80x20 and it lands in the top-left.
		m.clusterList.SetSize(width, height)
		m.deleteModal.SetSize(width, height)
		return m.deleteModal.ViewOver(m.clusterList.View())
	case views.StateCredentialsList:
		m.credentialsList.SetSize(width, height)
		return m.credentialsList.View()
	case views.StateCredentialsForm:
		m.credentialsForm.SetSize(width, height)
		return m.credentialsForm.View()
	case views.StateProfilesList:
		m.profilesList.SetSize(width, height)
		return m.profilesList.View()
	case views.StateProfilesForm:
		m.profilesForm.SetSize(width, height)
		return m.profilesForm.View()
	case views.StateAMIsList:
		m.amisList.SetSize(width, height)
		return m.amisList.View()
	case views.StateAMIsForm:
		m.amisForm.SetSize(width, height)
		return m.amisForm.View()
	case views.StateUpgradeForm:
		m.upgradeForm.SetSize(width, height)
		return m.upgradeForm.View()
	case views.StateSavedClustersList:
		m.savedClusters.SetSize(width, height)
		return m.savedClusters.View()
	case views.StateServersList:
		m.serversList.SetSize(width, height)
		return m.serversList.View()
	case views.StateServerLogin:
		m.serverLogin.SetSize(width, height)
		return m.serverLogin.View()
	case views.StateClusterDetails:
		m.clusterDetail.SetSize(width, height)
		return m.clusterDetail.View()
	default:
		return fmt.Sprintf("State: %s (not implemented)", m.state)
	}
}
