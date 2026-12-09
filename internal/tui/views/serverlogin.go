package views

import (
	"context"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/rancher"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// serverLoginDoneMsg is the result of an add-Rancher (login) attempt.
type serverLoginDoneMsg struct {
	name string
	err  error
}

const (
	loginFieldName = iota
	loginFieldURL
	loginFieldToken
)

// ServerLoginModel is the add-Rancher modal: name, url and a masked token. The
// token is read into a textinput with EchoPassword, piped to the CLI via stdin
// (AddServer), and never placed in argv or logged.
type ServerLoginModel struct {
	width, height int
	client        *rancher.Client
	clientErr     error
	inputs        []textinput.Model
	focus         int
	status        string
	submitting    bool
}

// NewServerLoginModel builds the modal with its three inputs.
func NewServerLoginModel() ServerLoginModel {
	name := textinput.New()
	name.Placeholder = "dev"
	name.Prompt = "name   "
	name.Focus()

	url := textinput.New()
	url.Placeholder = "https://rancher.example.com"
	url.Prompt = "url    "

	token := textinput.New()
	token.Placeholder = "token-xxxxx:secret"
	token.Prompt = "token  "
	token.EchoMode = textinput.EchoPassword
	token.EchoCharacter = '•'

	c, err := rancher.New(rancher.Options{})
	return ServerLoginModel{
		width:     80,
		height:    24,
		client:    c,
		clientErr: err,
		inputs:    []textinput.Model{name, url, token},
	}
}

// Reset clears the inputs and status and focuses the first field. Call it before
// reopening the modal so a token never lingers between sessions.
func (m *ServerLoginModel) Reset() {
	for i := range m.inputs {
		m.inputs[i].Reset()
		m.inputs[i].Blur()
	}
	m.focus = 0
	m.status = ""
	m.submitting = false
	m.inputs[0].Focus()
}

// Init starts the cursor blink.
func (m ServerLoginModel) Init() tea.Cmd { return textinput.Blink }

// SetSize updates dimensions.
func (m *ServerLoginModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Update handles field navigation and submission.
func (m ServerLoginModel) Update(msg tea.Msg) (ServerLoginModel, tea.Cmd) {
	switch msg := msg.(type) {
	case serverLoginDoneMsg:
		m.submitting = false
		if msg.err != nil {
			m.status = "login failed: " + msg.err.Error()
			return m, nil
		}
		// Success: make the new Rancher the active one, clear the token, leave.
		sel, _ := rancher.LoadSelection(rancher.SelectionPath())
		sel.Server = msg.name
		_ = sel.Save(rancher.SelectionPath())
		for i := range m.inputs {
			m.inputs[i].Reset()
		}
		return m, func() tea.Msg { return StateChangeMsg{NewState: StateServersList} }

	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "down":
			m.focus = (m.focus + 1) % len(m.inputs)
			m.refocus()
			return m, nil
		case "shift+tab", "up":
			m.focus = (m.focus - 1 + len(m.inputs)) % len(m.inputs)
			m.refocus()
			return m, nil
		case "enter":
			return m.submit()
		}
	}

	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	return m, cmd
}

func (m *ServerLoginModel) refocus() {
	for i := range m.inputs {
		if i == m.focus {
			m.inputs[i].Focus()
		} else {
			m.inputs[i].Blur()
		}
	}
}

// submit validates the inputs and, if valid, logs in through the CLI (token via
// stdin). The token value is never logged.
func (m ServerLoginModel) submit() (ServerLoginModel, tea.Cmd) {
	name := strings.TrimSpace(m.inputs[loginFieldName].Value())
	url := strings.TrimSpace(m.inputs[loginFieldURL].Value())
	token := m.inputs[loginFieldToken].Value()

	if err := validateLogin(name, url, token); err != nil {
		m.status = err.Error()
		return m, nil
	}
	if m.client == nil {
		m.status = "rancher-cli not available"
		return m, nil
	}
	m.submitting = true
	m.status = "connecting…"
	client := m.client
	return m, func() tea.Msg {
		err := client.AddServer(context.Background(), name, url, strings.NewReader(token))
		return serverLoginDoneMsg{name: name, err: err}
	}
}

// View renders the modal.
func (m ServerLoginModel) View() string {
	title := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Bold(true).Render("Connect a Rancher")

	var fields []string
	for i := range m.inputs {
		fields = append(fields, m.inputs[i].View())
	}
	form := lipgloss.JoinVertical(lipgloss.Left, fields...)

	var b []string
	b = append(b, title, "", form)
	if m.status != "" {
		color := lipgloss.Color("244")
		if strings.HasPrefix(m.status, "login failed") || (m.status != "connecting…" && !m.submitting) {
			color = lipgloss.Color("203")
		}
		b = append(b, "", lipgloss.NewStyle().Foreground(color).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).Render("tab/↑↓ move · enter submit · esc cancel — token is hidden, piped via stdin, never stored by rancher-tui"))

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1, 2).
		Render(lipgloss.JoinVertical(lipgloss.Left, b...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
