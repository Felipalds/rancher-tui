package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/tui/views"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

// FooterModel represents the persistent footer with context-aware keybindings
type FooterModel struct {
	width  int
	height int
}

// keyMap defines keybindings for each state
type keyMap struct {
	Up      key.Binding
	Down    key.Binding
	Enter   key.Binding
	Back    key.Binding
	New     key.Binding
	Delete  key.Binding
	Refresh key.Binding
	Upgrade key.Binding
	Abort   key.Binding
	Help    key.Binding
	Quit    key.Binding
}

var (
	dashboardKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "select"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}

	clusterListKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("t"),
			key.WithHelp("t/<spc>t", "logs"),
		),
		New: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "new cluster"),
		),
		Delete: key.NewBinding(
			key.WithKeys("x", "d"),
			key.WithHelp("x/d", "delete"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Upgrade: key.NewBinding(
			key.WithKeys("u"),
			key.WithHelp("u", "upgrade"),
		),
		Abort: key.NewBinding(
			key.WithKeys("a"),
			key.WithHelp("a", "abort deploy"),
		),
		Back: key.NewBinding(
			key.WithKeys("ctrl+x", "ctrl+p", "ctrl+a"),
			key.WithHelp("ctrl+x/ctrl+p/ctrl+a", "creds/profiles/amis"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}

	credentialsListKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "edit"),
		),
		New: key.NewBinding(
			key.WithKeys("n", "c"),
			key.WithHelp("n", "new credential"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "delete"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	credentialsFormKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "shift+tab"),
			key.WithHelp("↑/shift+tab", "prev"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "tab"),
			key.WithHelp("↓/tab", "next"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "save"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	createFormKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "shift+tab"),
			key.WithHelp("↑/shift+tab", "prev field"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "tab", "left", "right"),
			key.WithHelp("↓/tab/◀/▶", "navigate/select"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter", "ctrl+p", "ctrl+s"),
			key.WithHelp("enter/ctrl+p/ctrl+s", "submit/load/save profile"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "force quit"),
		),
	}

	profilesListKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "edit"),
		),
		New: key.NewBinding(
			key.WithKeys("n", "c"),
			key.WithHelp("n", "new profile"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "delete"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	profilesFormKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "shift+tab"),
			key.WithHelp("↑/shift+tab", "prev"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "tab"),
			key.WithHelp("↓/tab", "next"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "save"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	amisListKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "edit"),
		),
		New: key.NewBinding(
			key.WithKeys("n", "c"),
			key.WithHelp("n", "new entry"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "delete"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	amisFormKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "shift+tab"),
			key.WithHelp("↑/shift+tab", "prev"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "tab"),
			key.WithHelp("↓/tab", "next"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "save"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	upgradeFormKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "shift+tab"),
			key.WithHelp("↑/shift+tab", "prev"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "tab"),
			key.WithHelp("↓/tab", "next"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "upgrade"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	savedClustersListKeys = keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "deploy"),
		),
		New: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "edit"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d", "x"),
			key.WithHelp("d", "delete"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
	}

	deleteModalKeys = keyMap{
		Enter: key.NewBinding(
			key.WithKeys("y", "enter"),
			key.WithHelp("y/enter", "confirm"),
		),
		Back: key.NewBinding(
			key.WithKeys("n", "esc"),
			key.WithHelp("n/esc", "cancel"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "force quit"),
		),
	}
)

// NewFooterModel creates a new footer
func NewFooterModel() FooterModel {
	return FooterModel{width: 80}
}

// SetWidth updates the footer width
func (f *FooterModel) SetWidth(width int) {
	f.width = width
}

// SetHeight updates the total terminal height (used to calculate log panel size)
func (f *FooterModel) SetHeight(height int) {
	f.height = height
}

var (
	serversListKeys = keyMap{
		Up:      key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:    key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Enter:   key.NewBinding(key.WithKeys("enter", "s"), key.WithHelp("enter/s", "switch")),
		New:     key.NewBinding(key.WithKeys("a", "n", "p"), key.WithHelp("a/p", "connect (token/user)")),
		Delete:  key.NewBinding(key.WithKeys("d", "x"), key.WithHelp("d/x", "remove")),
		Refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:    key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
	}

	clusterDetailKeys = keyMap{
		Up:      key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:    key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		New:     key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs (soon)")),
		Delete:  key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "shell (soon)")),
		Upgrade: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "port-fwd (soon)")),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:    key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
	}

	serverLoginKeys = keyMap{
		Up:    key.NewBinding(key.WithKeys("up", "shift+tab"), key.WithHelp("↑/shift+tab", "prev")),
		Down:  key.NewBinding(key.WithKeys("down", "tab"), key.WithHelp("↓/tab", "next")),
		Enter: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "connect")),
		Back:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		Help:  key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:  key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
	}
)

// ViewForState renders the footer with all keybindings for the current state.
func (f FooterModel) ViewForState(state views.AppState) string {
	return f.ViewForStateWithError(state, "")
}

// ViewForStateWithError renders the footer with keybindings plus an optional
// red error line above them (used to surface e.g. failed-delete reasons).
func (f FooterModel) ViewForStateWithError(state views.AppState, errMsg string) string {
	footerStyle := footerBase.
		Width(f.width).
		Foreground(lipgloss.Color("250")).
		Padding(0, 1).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("62")).
		BorderTop(true)

	var km keyMap
	switch state {
	case views.StateDashboard:
		km = dashboardKeys
	case views.StateClusterList:
		km = clusterListKeys
	case views.StateCreateForm:
		km = createFormKeys
	case views.StateDeleteConfirm:
		km = deleteModalKeys
	case views.StateCredentialsList:
		km = credentialsListKeys
	case views.StateCredentialsForm:
		km = credentialsFormKeys
	case views.StateProfilesList:
		km = profilesListKeys
	case views.StateProfilesForm:
		km = profilesFormKeys
	case views.StateAMIsList:
		km = amisListKeys
	case views.StateAMIsForm:
		km = amisFormKeys
	case views.StateUpgradeForm:
		km = upgradeFormKeys
	case views.StateSavedClustersList:
		km = savedClustersListKeys
	case views.StateServersList:
		km = serversListKeys
	case views.StateServerLogin:
		km = serverLoginKeys
	case views.StateClusterDetails:
		km = clusterDetailKeys
	default:
		km = clusterListKeys
	}

	// Keep the key bindings to a single line: truncate (ANSI-aware) to the inner
	// width so the footer never soft-wraps into extra lines with ragged,
	// unpainted padding. The full keymap is always available in the help overlay.
	innerWidth := f.width - 2 // account for footerStyle's horizontal padding
	if innerWidth < 1 {
		innerWidth = 1
	}
	body := lipgloss.NewStyle().MaxWidth(innerWidth).Render(renderBindings(km))
	if errMsg != "" {
		errStyle := footerBase.Foreground(lipgloss.Color("196")).Bold(true)
		errLine := lipgloss.NewStyle().MaxWidth(innerWidth).Render(errStyle.Render("✗ " + errMsg))
		body = errLine + "\n" + body
	}
	return footerStyle.Render(body)
}

// footerBg is the footer bar's background. It is the single source of the bar
// colour: every inner style is derived from footerBase so it inherits the
// background. (A foreground-only style would emit an \x1b[0m reset that drops
// back to the terminal's default background, leaving black gaps in the bar.)
const footerBg = lipgloss.Color("235")

// footerBase carries the footer background; all footer text styles extend it so
// the bar can never have an unpainted segment.
var footerBase = lipgloss.NewStyle().Background(footerBg)

// renderBindings formats all non-empty bindings from km as a single line.
func renderBindings(km keyMap) string {
	keyStyle := footerBase.Foreground(lipgloss.Color("86")).Bold(true)
	descStyle := footerBase.Foreground(lipgloss.Color("250"))
	sepStyle := footerBase.Foreground(lipgloss.Color("240"))

	sep := sepStyle.Render(" • ")

	all := []key.Binding{
		km.Up, km.Down, km.Enter, km.New, km.Delete,
		km.Refresh, km.Upgrade, km.Abort, km.Back, km.Help, km.Quit,
	}

	var parts []string
	for _, b := range all {
		h := b.Help()
		if h.Key == "" || h.Desc == "" {
			continue
		}
		parts = append(parts, keyStyle.Render(h.Key)+descStyle.Render(" "+h.Desc))
	}

	return strings.Join(parts, sep)
}

// ViewWithLogs renders the footer with deployment logs using 33% of the screen.
// notice is an optional transient message (e.g. "copied N lines") shown in the
// title bar after a copy action.
func (f FooterModel) ViewWithLogs(clusterName, notice string) string {
	// Calculate log panel height: 33% of terminal, minimum 6 lines
	logPanelHeight := f.height / 3
	if logPanelHeight < 6 {
		logPanelHeight = 6
	}

	// Account for border (1) and title line (1)
	logLines := logPanelHeight - 2
	if logLines < 3 {
		logLines = 3
	}

	logStyle := lipgloss.NewStyle().
		Width(f.width).
		Height(logPanelHeight).
		Background(lipgloss.Color("234")).
		Foreground(lipgloss.Color("250")).
		Padding(0, 1).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("62")).
		BorderTop(true)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("86"))

	// Read logs from file
	logPath := fmt.Sprintf("logs/%s.log", clusterName)
	logs := readLastLines(logPath, logLines)

	title := titleStyle.Render(fmt.Sprintf("Logs: %s", clusterName))
	helpText := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Faint(true).Render(" • y: copy • Enter: hide")
	if notice != "" {
		helpText += lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Bold(true).Render("  ✓ " + notice)
	}

	content := title + helpText + "\n" + logs

	return logStyle.Render(content)
}

// readLastLines reads the last n lines from a file
func readLastLines(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "No logs available yet..."
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	return strings.Join(lines, "\n")
}
