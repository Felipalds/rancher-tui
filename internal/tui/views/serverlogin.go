package views

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/rancher"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// LoginMode selects how the connect modal authenticates.
type LoginMode int

const (
	// LoginModeToken pastes an existing API token (headless, via stdin).
	LoginModeToken LoginMode = iota
	// LoginModePassword logs in with username/password over HTTP and mints an
	// API key (headless; local/LDAP providers). No web UI, no prompt.
	LoginModePassword
)

// serverLoginDoneMsg is the result of a connect attempt.
type serverLoginDoneMsg struct {
	name string
	err  error
}

const (
	loginFieldName = iota
	loginFieldURL
	loginFieldToken
	loginFieldUsername
	loginFieldPassword
)

// toggleInsecureField is a pseudo-field (not a textinput) that the form shows as
// a focusable "insecure TLS" toggle, so it does not depend on ctrl+k.
const toggleInsecureField = -1

// ServerLoginModel is the connect-a-Rancher modal. Token mode pastes an API key;
// password mode logs in with username/password and mints a key headlessly. The
// secret fields are masked, passed via stdin/HTTP body, and never logged.
type ServerLoginModel struct {
	width, height int
	client        *rancher.Client
	clientErr     error
	inputs        []textinput.Model
	mode          LoginMode
	focus         int // index into visibleFields()
	insecure      bool
	status        string
	submitting    bool
}

// NewServerLoginModel builds the modal with all of its inputs.
func NewServerLoginModel() ServerLoginModel {
	mk := func(prompt, placeholder string, mask bool) textinput.Model {
		ti := textinput.New()
		ti.Prompt = prompt
		ti.Placeholder = placeholder
		if mask {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		return ti
	}
	inputs := make([]textinput.Model, 5)
	inputs[loginFieldName] = mk("name      ", "dev", false)
	inputs[loginFieldURL] = mk("url       ", "https://rancher.example.com", false)
	inputs[loginFieldToken] = mk("token     ", "token-xxxxx:secret", true)
	inputs[loginFieldUsername] = mk("username  ", "admin", false)
	inputs[loginFieldPassword] = mk("password  ", "••••••", true)

	c, err := rancher.New(rancher.Options{})
	m := ServerLoginModel{width: 80, height: 24, client: c, clientErr: err, inputs: inputs}
	m.refocus()
	return m
}

// SetMode selects token or password mode and focuses the first visible field.
func (m *ServerLoginModel) SetMode(mode LoginMode) {
	m.mode = mode
	m.focus = 0
	m.refocus()
}

// Reset clears the inputs, status and insecure flag so no secret lingers between
// sessions. It keeps the current mode (set via SetMode).
func (m *ServerLoginModel) Reset() {
	for i := range m.inputs {
		m.inputs[i].Reset()
		m.inputs[i].Blur()
	}
	m.focus = 0
	m.status = ""
	m.submitting = false
	m.insecure = false
	m.refocus()
}

// Init starts the cursor blink.
func (m ServerLoginModel) Init() tea.Cmd { return textinput.Blink }

// SetSize updates dimensions.
func (m *ServerLoginModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// visibleFields returns the input indices shown in the current mode, in order.
func (m ServerLoginModel) visibleFields() []int {
	if m.mode == LoginModePassword {
		return []int{loginFieldName, loginFieldURL, loginFieldUsername, loginFieldPassword, toggleInsecureField}
	}
	return []int{loginFieldName, loginFieldURL, loginFieldToken, toggleInsecureField}
}

func (m *ServerLoginModel) refocus() {
	vis := m.visibleFields()
	if m.focus >= len(vis) {
		m.focus = 0
	}
	for _, i := range []int{loginFieldName, loginFieldURL, loginFieldToken, loginFieldUsername, loginFieldPassword} {
		m.inputs[i].Blur()
	}
	if cur := vis[m.focus]; cur >= 0 {
		m.inputs[cur].Focus()
	}
}

// Update handles navigation, the insecure toggle and submission.
func (m ServerLoginModel) Update(msg tea.Msg) (ServerLoginModel, tea.Cmd) {
	switch msg := msg.(type) {
	case serverLoginDoneMsg:
		m.submitting = false
		if msg.err != nil {
			m.status = "connect failed: " + msg.err.Error()
			return m, nil
		}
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
			m.focus = (m.focus + 1) % len(m.visibleFields())
			m.refocus()
			return m, nil
		case "shift+tab", "up":
			n := len(m.visibleFields())
			m.focus = (m.focus - 1 + n) % n
			m.refocus()
			return m, nil
		case "ctrl+k":
			m.insecure = !m.insecure
			return m, nil
		case "enter":
			return m.submit()
		}
	}

	vis := m.visibleFields()
	cur := vis[m.focus]
	if cur == toggleInsecureField {
		// The insecure toggle row: space/x/←/→ flip it; ignore other typing.
		if k, ok := msg.(tea.KeyMsg); ok {
			switch k.String() {
			case " ", "x", "left", "right":
				m.insecure = !m.insecure
			}
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.inputs[cur], cmd = m.inputs[cur].Update(msg)
	return m, cmd
}

// submit validates the form and issues the connect command for the current mode.
func (m ServerLoginModel) submit() (ServerLoginModel, tea.Cmd) {
	name := strings.TrimSpace(m.inputs[loginFieldName].Value())
	url := strings.TrimSpace(m.inputs[loginFieldURL].Value())

	if m.mode == LoginModePassword {
		username := strings.TrimSpace(m.inputs[loginFieldUsername].Value())
		password := m.inputs[loginFieldPassword].Value()
		if err := validatePasswordLogin(name, url, username, password); err != nil {
			m.status = err.Error()
			return m, nil
		}
		if m.client == nil {
			m.status = "rancher-cli not available"
			return m, nil
		}
		m.submitting = true
		m.status = "connecting…"
		return m, passwordConnectCmd(m.client, name, url, username, password, m.insecure)
	}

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
	return m, tokenConnectCmd(m.client, name, url, token, m.insecure)
}

// tlsAddOptions returns how to register a server over TLS. For an insecure
// (self-signed) server it fetches the Rancher CA from /cacerts so subsequent API
// calls verify correctly; if none is served it falls back to --no-verify (which
// registers without a round-trip). For a trusted server it returns the zero value.
func tlsAddOptions(url string, insecure bool) rancher.AddOptions {
	if !insecure {
		return rancher.AddOptions{}
	}
	if ca, err := rancher.FetchCACert(context.Background(), url, true); err == nil && ca != "" {
		return rancher.AddOptions{CACert: ca}
	}
	return rancher.AddOptions{NoVerify: true}
}

func tokenConnectCmd(client *rancher.Client, name, url, token string, insecure bool) tea.Cmd {
	return func() tea.Msg {
		if client == nil {
			return serverLoginDoneMsg{err: errors.New("rancher-cli not available")}
		}
		err := client.AddServer(context.Background(), name, url, strings.NewReader(token), tlsAddOptions(url, insecure))
		return serverLoginDoneMsg{name: name, err: err}
	}
}

func passwordConnectCmd(client *rancher.Client, name, url, username, password string, insecure bool) tea.Cmd {
	return func() tea.Msg {
		if client == nil {
			return serverLoginDoneMsg{err: errors.New("rancher-cli not available")}
		}
		key, err := rancher.HeadlessToken(context.Background(), rancher.ConnectOptions{
			URL:      url,
			Username: username,
			Password: password,
			Insecure: insecure,
		})
		if err != nil {
			return serverLoginDoneMsg{err: err}
		}
		err = client.AddServer(context.Background(), name, url, strings.NewReader(key), tlsAddOptions(url, insecure))
		return serverLoginDoneMsg{name: name, err: err}
	}
}

// View renders the modal for the current mode.
func (m ServerLoginModel) View() string {
	modeName := "API token"
	if m.mode == LoginModePassword {
		modeName = "Username / password"
	}
	title := lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Bold(true).
		Render("Connect a Rancher — " + modeName)

	vis := m.visibleFields()
	var fields []string
	for pos, i := range vis {
		if i == toggleInsecureField {
			box := "[ ]"
			if m.insecure {
				box = "[x]"
			}
			line := fmt.Sprintf("%s  insecure TLS (self-signed) — space toggles", box)
			if pos == m.focus {
				fields = append(fields, lipgloss.NewStyle().Foreground(lipgloss.Color("236")).
					Background(lipgloss.Color("86")).Bold(true).Render("▶ "+line))
			} else {
				fields = append(fields, "  "+lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Render(line))
			}
			continue
		}
		fields = append(fields, m.inputs[i].View())
	}
	form := lipgloss.JoinVertical(lipgloss.Left, fields...)

	var b []string
	b = append(b, title, "", form)
	if m.status != "" {
		color := lipgloss.Color("244")
		if strings.HasPrefix(m.status, "connect failed") || (!m.submitting && m.status != "connecting…") {
			color = lipgloss.Color("203")
		}
		b = append(b, "", lipgloss.NewStyle().Foreground(color).Render(m.status))
	}
	b = append(b, "", lipgloss.NewStyle().Faint(true).Render("tab/↑↓ move · enter connect · esc cancel — secrets are hidden, sent via stdin/HTTP, never stored by rancher-tui"))

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1, 2).
		Render(lipgloss.JoinVertical(lipgloss.Left, b...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
